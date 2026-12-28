package integrity

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	MaxSignatureSize = 256 << 10
	MaxPublicKeySize = 512 << 10
)

var fingerprintPattern = regexp.MustCompile(`(?i)^[0-9a-f]{40}$|^[0-9a-f]{64}$`)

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

func gpgExecutable() (string, error) {
	if binary, err := exec.LookPath("gpg"); err == nil {
		return binary, nil
	}

	if binary, err := exec.LookPath("gpg2"); err == nil {
		return binary, nil
	}

	return "", fmt.Errorf("gpg or gpg2 is required for signature verification")
}

func VerifyGPGFile(
	ctx context.Context,
	signature []byte,
	signedPath string,
	publicKey []byte,
	expectedFingerprint string,
) (string, error) {
	if ctx == nil {
		return "", fmt.Errorf("context must not be nil")
	}

	if len(signature) == 0 {
		return "", fmt.Errorf("signature is empty")
	}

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

	importArgs := append(append([]string{}, baseArgs...), "--import", keyPath)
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

	var stdout, stderr bytes.Buffer

	verifyCommand.Stdout = &stdout
	verifyCommand.Stderr = &stderr

	if err := verifyCommand.Run(); err != nil {
		return "", fmt.Errorf("GPG verification failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	var signer string

	for line := range strings.SplitSeq(stdout.String(), "\n") {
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
