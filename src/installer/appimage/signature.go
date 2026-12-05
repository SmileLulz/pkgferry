package appimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	maxEmbeddedSignatureSize = 256 << 10
	maxEmbeddedKeySize       = 512 << 10
)

var fingerprintPattern = regexp.MustCompile(`(?i)^[0-9a-f]{40}$|^[0-9a-f]{64}$`)

var errEmbeddedDigestOnly = errors.New(
	"embedded section contains only a SHA-256 digest, not a GPG signature",
)

type embeddedSignatureData struct {
	Signature []byte
	PublicKey []byte
}

type fileRange struct {
	Start uint64
	End   uint64
}

// embeddedSignature reads signature sections from a Type 2 AppImage.
// It never executes the downloaded application.
func embeddedSignature(imagePath string) (*embeddedSignatureData, error) {
	f, err := elf.Open(imagePath)
	if err != nil {
		return nil, fmt.Errorf("open AppImage ELF: %w", err)
	}
	defer f.Close()

	section := f.Section(".sha256_sig")
	if section == nil {
		return nil, nil
	}

	signature, err := section.Data()
	if err != nil {
		return nil, fmt.Errorf("read embedded signature: %w", err)
	}

	signature = bytes.TrimRight(signature, "\x00\r\n ")

	if len(signature) == 0 {
		return nil, nil
	}

	if len(signature) > maxEmbeddedSignatureSize {
		return nil, fmt.Errorf("embedded signature exceeds size limit")
	}

	var publicKey []byte

	if keySection := f.Section(".sig_key"); keySection != nil {
		publicKey, err = keySection.Data()
		if err != nil {
			return nil, fmt.Errorf("read embedded public key: %w", err)
		}

		publicKey = bytes.TrimRight(publicKey, "\x00\r\n ")

		if len(publicKey) > maxEmbeddedKeySize {
			return nil, fmt.Errorf("embedded public key exceeds size limit")
		}
	}

	return &embeddedSignatureData{
		Signature: signature,
		PublicKey: publicKey,
	}, nil
}

func sha256WithZeroedSections(imagePath string, ranges []fileRange) (string, error) {
	file, err := os.Open(imagePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return "", err
	}

	fileSize := uint64(info.Size())

	sort.Slice(ranges, func(i, j int) bool {
		return ranges[i].Start < ranges[j].Start
	})

	for _, current := range ranges {
		if current.Start > current.End || current.End > fileSize {
			return "", fmt.Errorf("invalid ELF signature section range")
		}
	}

	h := sha256.New()
	buffer := make([]byte, 128*1024)
	zeroes := make([]byte, 32*1024)

	position := uint64(0)

	writeRange := func(start, end uint64) error {
		if start > end {
			return fmt.Errorf("invalid hash range")
		}

		if _, err := file.Seek(int64(start), io.SeekStart); err != nil {
			return err
		}

		remaining := end - start

		for remaining > 0 {
			size := uint64(len(buffer))
			if size > remaining {
				size = remaining
			}

			n, err := io.ReadFull(file, buffer[:int(size)])
			if err != nil {
				return err
			}

			if _, err := h.Write(buffer[:n]); err != nil {
				return err
			}

			remaining -= uint64(n)
		}

		return nil
	}

	for _, section := range ranges {
		if section.Start < position {
			return "", fmt.Errorf("overlapping ELF signature sections")
		}

		if err := writeRange(position, section.Start); err != nil {
			return "", err
		}

		remaining := section.End - section.Start

		for remaining > 0 {
			size := uint64(len(zeroes))
			if size > remaining {
				size = remaining
			}

			if _, err := h.Write(zeroes[:int(size)]); err != nil {
				return "", err
			}

			remaining -= size
		}

		position = section.End
	}

	if err := writeRange(position, fileSize); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// appImageDigestVariants supports the signature-section conventions used
// by different generations of AppImage tooling.
//
// The standard signature section is zeroed. When .sig_key is present,
// we also try the variant where the key section is zeroed.
func appImageDigestVariants(imagePath string) ([]string, error) {
	f, err := elf.Open(imagePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	signatureSection := f.Section(".sha256_sig")
	if signatureSection == nil {
		return nil, fmt.Errorf("AppImage has no .sha256_sig section")
	}

	signatureRange := fileRange{
		Start: signatureSection.Offset,
		End:   signatureSection.Offset + signatureSection.Size,
	}

	digest, err := sha256WithZeroedSections(imagePath, []fileRange{signatureRange})
	if err != nil {
		return nil, err
	}

	result := []string{digest}

	if keySection := f.Section(".sig_key"); keySection != nil {
		keyRange := fileRange{
			Start: keySection.Offset,
			End:   keySection.Offset + keySection.Size,
		}

		digest, err = sha256WithZeroedSections(imagePath, []fileRange{signatureRange, keyRange})
		if err != nil {
			return nil, err
		}

		if digest != result[0] {
			result = append(result, digest)
		}
	}

	return result, nil
}

func gpgExecutable() (string, error) {
	if path, err := exec.LookPath("gpg"); err == nil {
		return path, nil
	}

	if path, err := exec.LookPath("gpg2"); err == nil {
		return path, nil
	}

	return "", fmt.Errorf("gpg or gpg2 is required for signature verification")
}

func normalizeFingerprint(value string) (string, error) {
	value = strings.ToUpper(
		strings.ReplaceAll(
			strings.ReplaceAll(strings.TrimSpace(value), " ", ""),
			":",
			"",
		),
	)

	if value == "" {
		return "", nil
	}

	if !fingerprintPattern.MatchString(value) {
		return "", fmt.Errorf("invalid GPG fingerprint")
	}

	return value, nil
}

func verifyGPGFile(
	ctx context.Context,
	signature []byte,
	signedPath string,
	publicKey []byte,
	expectedFingerprint string,
) (string, error) {
	if len(publicKey) == 0 {
		return "", fmt.Errorf("no publisher public key is available")
	}

	expectedFingerprint, err := normalizeFingerprint(expectedFingerprint)
	if err != nil {
		return "", err
	}

	gpg, err := gpgExecutable()
	if err != nil {
		return "", err
	}

	home, err := os.MkdirTemp("", "pkgferry-gnupg-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(home)

	if err := os.Chmod(home, 0o700); err != nil {
		return "", err
	}

	keyPath := filepath.Join(home, "publisher-key.asc")
	signaturePath := filepath.Join(home, "signature.asc")
	keyring := filepath.Join(home, "keyring")

	if err := os.Mkdir(keyring, 0o700); err != nil {
		return "", err
	}

	if err := os.WriteFile(keyPath, publicKey, 0o600); err != nil {
		return "", err
	}

	if err := os.WriteFile(signaturePath, signature, 0o600); err != nil {
		return "", err
	}

	baseArgs := []string{
		"--batch",
		"--no-tty",
		"--homedir",
		keyring,
	}

	importArgs := append(
		append([]string{}, baseArgs...),
		"--import",
		keyPath,
	)

	importCommand := exec.CommandContext(ctx, gpg, importArgs...)
	importOutput, err := importCommand.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("import publisher key: %w: %s", err, strings.TrimSpace(string(importOutput)))
	}

	verifyArgs := append(
		append([]string{}, baseArgs...),
		"--status-fd=1",
		"--verify",
		signaturePath,
		signedPath,
	)

	verifyCommand := exec.CommandContext(ctx, gpg, verifyArgs...)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	verifyCommand.Stdout = &stdout
	verifyCommand.Stderr = &stderr

	if err := verifyCommand.Run(); err != nil {
		return "", fmt.Errorf("GPG verification failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	var signer string

	for _, line := range strings.Split(stdout.String(), "\n") {
		fields := strings.Fields(line)

		if len(fields) < 3 || fields[0] != "[GNUPG:]" || fields[1] != "VALIDSIG" {
			continue
		}

		signer = strings.ToUpper(fields[2])

		if len(fields) >= 12 {
			signer = strings.ToUpper(fields[11])
		}

		break
	}

	if signer == "" {
		return "", fmt.Errorf("GPG did not report a validated fingerprint")
	}

	if expectedFingerprint != "" && signer != expectedFingerprint {
		return "", fmt.Errorf(
			"publisher fingerprint mismatch: expected %s, got %s",
			expectedFingerprint,
			signer,
		)
	}

	return signer, nil
}

func writeDigestFile(digest string) (string, func(), error) {
	file, err := os.CreateTemp("", "pkgferry-digest-*.txt")
	if err != nil {
		return "", nil, err
	}

	name := file.Name()

	if _, err := io.WriteString(file, digest); err != nil {
		_ = file.Close()
		_ = os.Remove(name)
		return "", nil, err
	}

	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(name)
		return "", nil, err
	}

	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return "", nil, err
	}

	return name, func() {
		_ = os.Remove(name)
	}, nil
}

func verifyEmbeddedSignature(
	ctx context.Context,
	imagePath string,
	embedded *embeddedSignatureData,
	expectedFingerprint string,
) (string, error) {
	digests, err := appImageDigestVariants(imagePath)
	if err != nil {
		return "", err
	}

	signatureText := strings.TrimSpace(string(embedded.Signature))

	if strings.HasPrefix(strings.ToLower(signatureText), "sha256:") {
		signatureText = strings.TrimSpace(signatureText[len("sha256:"):])
	}

	if plainSHA256.MatchString(signatureText) {
		for _, digest := range digests {
			if strings.EqualFold(signatureText, digest) {
				return "", errEmbeddedDigestOnly
			}
		}

		return "", fmt.Errorf("embedded SHA-256 digest does not match")
	}

	if len(embedded.PublicKey) == 0 {
		return "", fmt.Errorf("embedded signature has no embedded public key")
	}

	var lastErr error

	for _, digest := range digests {
		digestPath, cleanup, err := writeDigestFile(digest)
		if err != nil {
			return "", err
		}

		fingerprint, verifyErr := verifyGPGFile(
			ctx,
			embedded.Signature,
			digestPath,
			embedded.PublicKey,
			expectedFingerprint,
		)

		cleanup()

		if verifyErr == nil {
			return fingerprint, nil
		}

		lastErr = verifyErr
	}

	return "", fmt.Errorf("embedded AppImage signature: %w", lastErr)
}
