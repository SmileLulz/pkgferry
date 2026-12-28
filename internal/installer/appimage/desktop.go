package appimage

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	desktopintegration "github.com/SmileLulz/pkgferry/internal/installer/desktop"
)

const (
	maxFilesystemListing = 16 << 20
	maxDesktopFileSize   = 1 << 20
)

type desktopMetadata struct {
	Comment     string
	GenericName string
	Categories  string
	Icon        string
	Terminal    bool
	FieldCode   string
}

type preparedDesktop struct {
	Metadata desktopMetadata
	Icon     []byte
	IconExt  string
}

type desktopInstallResult = desktopintegration.Result

type limitedBuffer struct {
	bytes.Buffer
	Limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.Limit-b.Len() {
		return 0, fmt.Errorf("command output exceeds size limit")
	}

	return b.Buffer.Write(p)
}

func runLimitedCommand(ctx context.Context, limit int, name string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, name, args...)

	stdout := &limitedBuffer{Limit: limit}
	var stderr limitedBuffer
	stderr.Limit = 64 << 10

	command.Stdout = stdout
	command.Stderr = &stderr

	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("%s failed: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}

	return stdout.Bytes(), nil
}

func appImageFilesystemOffset(imagePath string) (uint64, error) {
	file, err := os.Open(imagePath)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	var header [64]byte

	if _, err := io.ReadFull(file, header[:]); err != nil {
		return 0, fmt.Errorf("read AppImage ELF header: %w", err)
	}

	if string(header[:4]) != "\x7fELF" {
		return 0, fmt.Errorf("invalid ELF header")
	}

	if string(header[8:11]) != "AI\x02" {
		return 0, fmt.Errorf("not a Type 2 AppImage")
	}

	var order binary.ByteOrder

	switch header[5] {
	case 1:
		order = binary.LittleEndian
	case 2:
		order = binary.BigEndian
	default:
		return 0, fmt.Errorf("unsupported ELF byte order")
	}

	var (
		sectionOffset uint64
		sectionSize   uint64
		sectionCount  uint64
	)

	switch header[4] {
	case 1:
		sectionOffset = uint64(order.Uint32(header[32:36]))
		sectionSize = uint64(order.Uint16(header[46:48]))
		sectionCount = uint64(order.Uint16(header[48:50]))
	case 2:
		sectionOffset = order.Uint64(header[40:48])
		sectionSize = uint64(order.Uint16(header[58:60]))
		sectionCount = uint64(order.Uint16(header[60:62]))
	default:
		return 0, fmt.Errorf("unsupported ELF class")
	}

	if sectionOffset == 0 || sectionSize == 0 || sectionCount == 0 {
		return 0, fmt.Errorf("ELF section table is unavailable")
	}

	maxUint := ^uint64(0)

	if sectionCount > (maxUint-sectionOffset)/sectionSize {
		return 0, fmt.Errorf("invalid ELF section table size")
	}

	tableEnd := sectionOffset + sectionCount*sectionSize
	lastOffset := sectionOffset + (sectionCount-1)*sectionSize

	expectedEntrySize := uint64(40)
	if header[4] == 2 {
		expectedEntrySize = 64
	}

	if sectionSize < expectedEntrySize {
		return 0, fmt.Errorf("invalid ELF section header size")
	}

	if _, err := file.Seek(int64(lastOffset), io.SeekStart); err != nil {
		return 0, err
	}

	lastHeader := make([]byte, sectionSize)

	if _, err := io.ReadFull(file, lastHeader); err != nil {
		return 0, fmt.Errorf("read final ELF section: %w", err)
	}

	var (
		finalOffset uint64
		finalSize   uint64
	)

	switch header[4] {
	case 1:
		finalOffset = uint64(order.Uint32(lastHeader[16:20]))
		finalSize = uint64(order.Uint32(lastHeader[20:24]))
	case 2:
		finalOffset = order.Uint64(lastHeader[24:32])
		finalSize = order.Uint64(lastHeader[32:40])
	}

	if finalOffset > maxUint-finalSize {
		return 0, fmt.Errorf("invalid final ELF section")
	}

	finalEnd := finalOffset + finalSize

	if finalEnd > tableEnd {
		tableEnd = finalEnd
	}

	info, err := file.Stat()
	if err != nil {
		return 0, err
	}

	if info.Size() < 0 || tableEnd >= uint64(info.Size()) {
		return 0, fmt.Errorf("AppImage has no appended filesystem")
	}

	return tableEnd, nil
}

func safeImagePath(value string) bool {
	value = path.Clean(strings.TrimPrefix(value, "./"))

	return value != "." &&
		value != ".." &&
		!strings.HasPrefix(value, "../") &&
		!strings.HasPrefix(value, "/") &&
		!strings.ContainsRune(value, '\x00')
}

func listAppImageFiles(ctx context.Context, imagePath string, offset uint64) ([]string, error) {
	unsquashfs, err := exec.LookPath("unsquashfs")
	if err != nil {
		return nil, fmt.Errorf("unsquashfs is not installed")
	}

	output, err := runLimitedCommand(
		ctx,
		maxFilesystemListing,
		unsquashfs,
		"-l",
		"-o",
		strconv.FormatUint(offset, 10),
		imagePath,
	)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var files []string

	for line := range strings.SplitSeq(string(output), "\n") {
		line = strings.TrimSpace(line)

		line = strings.TrimPrefix(line, "squashfs-root/")
		line = strings.TrimPrefix(line, "./")

		if line == "" ||
			line == "squashfs-root" ||
			strings.HasPrefix(line, "Parallel unsquashfs:") {
			continue
		}

		line = path.Clean(line)

		if !safeImagePath(line) || seen[line] {
			continue
		}

		seen[line] = true
		files = append(files, line)
	}

	return files, nil
}

func readAppImageFile(
	ctx context.Context,
	imagePath string,
	offset uint64,
	internalPath string,
	limit int,
) ([]byte, error) {
	if !safeImagePath(internalPath) {
		return nil, fmt.Errorf("invalid embedded path %q", internalPath)
	}

	unsquashfs, err := exec.LookPath("unsquashfs")
	if err != nil {
		return nil, err
	}

	return runLimitedCommand(
		ctx,
		limit,
		unsquashfs,
		"-cat",
		"-o",
		strconv.FormatUint(offset, 10),
		imagePath,
		internalPath,
	)
}

func cleanDesktopValue(value string) string {
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "\x00", "")

	return strings.TrimSpace(value)
}

func desktopUnescape(value string) string {
	return strings.NewReplacer(
		`\s`, " ",
		`\n`, "\n",
		`\t`, "\t",
		`\r`, "\r",
		`\\`, `\`,
	).Replace(value)
}

func parseDesktopMetadata(data []byte) desktopMetadata {
	metadata := desktopMetadata{
		Categories: "Utility;",
	}

	section := ""

	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSuffix(strings.TrimPrefix(line, "["), "]")
			continue
		}

		if section != "Desktop Entry" {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		value = desktopUnescape(strings.TrimSpace(value))

		switch key {
		case "Comment":
			metadata.Comment = cleanDesktopValue(value)
		case "GenericName":
			metadata.GenericName = cleanDesktopValue(value)
		case "Categories":
			metadata.Categories = cleanDesktopValue(value)
		case "Icon":
			metadata.Icon = filepath.Base(cleanDesktopValue(value))
		case "Terminal":
			metadata.Terminal = strings.EqualFold(value, "true")
		case "Exec":
			for _, code := range []string{"%U", "%u", "%F", "%f"} {
				if strings.Contains(value, code) {
					metadata.FieldCode = code
					break
				}
			}
		}
	}

	return metadata
}

func desktopEntryPaths(files []string) []string {
	var result []string

	for _, file := range files {
		if !strings.HasSuffix(strings.ToLower(file), ".desktop") {
			continue
		}

		rootEntry := !strings.Contains(file, "/")

		systemEntry := strings.HasPrefix(file, "usr/share/applications/") ||
			strings.HasPrefix(file, "usr/local/share/applications/")

		if rootEntry || systemEntry {
			result = append(result, file)
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		rootI := !strings.Contains(result[i], "/")
		rootJ := !strings.Contains(result[j], "/")

		if rootI != rootJ {
			return rootI
		}

		return result[i] < result[j]
	})

	return result
}

func iconCandidates(files []string, iconName string) []string {
	iconName = strings.TrimSpace(iconName)
	iconName = strings.TrimSuffix(iconName, filepath.Ext(iconName))

	var matching []string
	var fallback []string

	for _, file := range files {
		lower := strings.ToLower(file)

		if lower == ".diricon" {
			fallback = append(fallback, file)
			continue
		}

		ext := strings.ToLower(filepath.Ext(file))

		if ext != ".png" && ext != ".svg" {
			continue
		}

		base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))

		if iconName != "" && !strings.EqualFold(base, iconName) {
			continue
		}

		if strings.Contains(lower, "usr/share/icons/hicolor/") ||
			strings.HasPrefix(lower, "usr/share/pixmaps/") ||
			(!strings.Contains(file, "/") && iconName != "") {
			matching = append(matching, file)
		}
	}

	sort.SliceStable(matching, func(i, j int) bool {
		rank := func(file string) int {
			lower := strings.ToLower(file)

			switch {
			case strings.Contains(lower, "scalable/apps/") && strings.HasSuffix(lower, ".svg"):
				return 0
			case strings.Contains(lower, "256x256/apps/"):
				return 1
			case strings.Contains(lower, "128x128/apps/"):
				return 2
			case strings.Contains(lower, "64x64/apps/"):
				return 3
			case strings.Contains(lower, "48x48/apps/"):
				return 4
			default:
				return 5
			}
		}

		return rank(matching[i]) < rank(matching[j])
	})

	return append(matching, fallback...)
}

func validateIcon(data []byte) (string, error) {
	return desktopintegration.ValidateIcon(data)
}

func fetchExternalIcon(
	ctx context.Context,
	client *http.Client,
	iconURL string,
) ([]byte, string, error) {
	data, err := desktopintegration.FetchIcon(ctx, client, iconURL)
	if err != nil {
		return nil, "", err
	}

	ext, err := desktopintegration.ValidateIcon(data)
	if err != nil {
		return nil, "", err
	}

	return data, ext, nil
}

func extractDesktopMetadata(ctx context.Context, imagePath string) (*preparedDesktop, error) {
	result := &preparedDesktop{
		Metadata: desktopMetadata{
			Categories: "Utility;",
		},
	}

	offset, err := appImageFilesystemOffset(imagePath)
	if err != nil {
		return result, nil
	}

	files, err := listAppImageFiles(ctx, imagePath, offset)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return result, nil
	}

	var desktopPaths []string

	for _, candidate := range desktopEntryPaths(files) {
		data, err := readAppImageFile(
			ctx,
			imagePath,
			offset,
			candidate,
			maxDesktopFileSize,
		)
		if err != nil {
			continue
		}

		metadata := parseDesktopMetadata(data)

		desktopPaths = append(desktopPaths, candidate)

		if metadata.Icon != "" ||
			metadata.Comment != "" ||
			metadata.GenericName != "" ||
			metadata.Categories != "" {
			result.Metadata = metadata
			break
		}
	}

	iconPaths := iconCandidates(files, result.Metadata.Icon)

	for _, candidate := range iconPaths {
		data, err := readAppImageFile(
			ctx,
			imagePath,
			offset,
			candidate,
			desktopintegration.MaxIconFileSize,
		)
		if err != nil {
			continue
		}

		ext, err := validateIcon(data)
		if err != nil {
			continue
		}

		result.Icon = data
		result.IconExt = ext
		break
	}

	_ = desktopPaths

	return result, nil
}

func prepareDesktopIntegration(
	ctx context.Context,
	request Request,
	imagePath string,
	client *http.Client,
) (*preparedDesktop, error) {
	result, err := extractDesktopMetadata(ctx, imagePath)
	if err != nil {
		return nil, err
	}

	if request.IconURL != "" {
		data, ext, err := fetchExternalIcon(ctx, client, request.IconURL)
		if err != nil {
			return nil, err
		}

		result.Icon = data
		result.IconExt = ext
	}

	return result, nil
}
