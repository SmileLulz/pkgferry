package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SmileLulz/pkgferry/internal/installer/integrity"
)

const MaxIconFileSize = 8 << 20

var appIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

type Metadata struct {
	Comment          string
	GenericName      string
	Categories       string
	Terminal         bool
	FieldCode        string
	AppImage         bool
	WorkingDirectory string
}

type Options struct {
	ID                 string
	Name               string
	Executable         string
	LauncherExecutable string
	Metadata           Metadata
	Icon               []byte
}

type Result struct {
	DesktopPath string
	IconPath    string
}

func FetchIcon(ctx context.Context, client *http.Client, iconURL string) ([]byte, error) {
	data, err := integrity.FetchResource(ctx, client, iconURL, MaxIconFileSize)
	if err != nil {
		return nil, fmt.Errorf("download application icon: %w", err)
	}

	if _, err := ValidateIcon(data); err != nil {
		return nil, err
	}

	return data, nil
}

func ValidateIcon(data []byte) (string, error) {
	if len(data) == 0 || len(data) > MaxIconFileSize {
		return "", fmt.Errorf("invalid icon size")
	}

	pngMagic := []byte{
		0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A,
	}

	if bytes.HasPrefix(data, pngMagic) {
		return ".png", nil
	}

	if len(data) >= 6 &&
		binary.LittleEndian.Uint16(data[0:2]) == 0 &&
		binary.LittleEndian.Uint16(data[2:4]) == 1 {

		count := binary.LittleEndian.Uint16(data[4:6])
		required := 6 + int(count)*16

		if count == 0 || required > len(data) {
			return "", fmt.Errorf("invalid ICO image")
		}

		for i := 0; i < int(count); i++ {
			offset := 6 + i*16
			size := binary.LittleEndian.Uint32(data[offset+8 : offset+12])
			position := binary.LittleEndian.Uint32(data[offset+12 : offset+16])

			if size == 0 ||
				uint64(position)+uint64(size) > uint64(len(data)) {
				return "", fmt.Errorf("invalid ICO image data")
			}
		}

		return ".ico", nil
	}

	if len(data) >= 8 && string(data[:4]) == "icns" {
		size := binary.BigEndian.Uint32(data[4:8])

		if size != uint32(len(data)) || size < 8 {
			return "", fmt.Errorf("invalid ICNS image")
		}

		return ".icns", nil
	}

	decoder := xml.NewDecoder(bytes.NewReader(data))

	foundRoot := false
	closedRoot := false
	depth := 0

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", fmt.Errorf("invalid SVG: %w", err)
		}

		switch token := token.(type) {
		case xml.Directive:
			return "", fmt.Errorf("SVG directives are not allowed")

		case xml.StartElement:
			if closedRoot {
				return "", fmt.Errorf("invalid SVG structure")
			}

			if depth == 0 {
				if !strings.EqualFold(token.Name.Local, "svg") {
					return "", fmt.Errorf("icon is not an SVG")
				}

				foundRoot = true
			}

			depth++

			switch strings.ToLower(token.Name.Local) {
			case "script", "foreignobject":
				return "", fmt.Errorf("active SVG elements are not allowed")
			case "style":
				return "", fmt.Errorf("SVG style elements are not allowed")
			}

			for _, attr := range token.Attr {
				name := strings.ToLower(attr.Name.Local)
				value := strings.ToLower(strings.TrimSpace(attr.Value))

				if strings.HasPrefix(name, "on") {
					return "", fmt.Errorf("SVG event handlers are not allowed")
				}

				if (name == "href" || name == "src") &&
					value != "" &&
					!strings.HasPrefix(value, "#") {
					return "", fmt.Errorf("external SVG references are not allowed")
				}

				if strings.Contains(value, "url(") ||
					strings.Contains(value, "javascript:") ||
					strings.Contains(value, "@import") {
					return "", fmt.Errorf("external SVG resources are not allowed")
				}
			}

		case xml.CharData:
			value := strings.ToLower(string(token))

			if strings.Contains(value, "url(") ||
				strings.Contains(value, "javascript:") ||
				strings.Contains(value, "@import") {
				return "", fmt.Errorf("external SVG resources are not allowed")
			}

		case xml.EndElement:
			depth--

			if depth < 0 {
				return "", fmt.Errorf("invalid SVG structure")
			}

			if depth == 0 {
				closedRoot = true
			}
		}
	}

	if !foundRoot || !closedRoot || depth != 0 {
		return "", fmt.Errorf("icon is not a valid SVG")
	}

	return ".svg", nil
}

func installLinux(options Options) (*Result, error) {
	if !appIDPattern.MatchString(options.ID) {
		return nil, fmt.Errorf("invalid application ID for desktop integration")
	}

	name := cleanDesktopValue(options.Name)

	if name == "" {
		return nil, fmt.Errorf("application name must not be empty")
	}

	executable := strings.TrimSpace(options.Executable)

	if executable == "" {
		return nil, fmt.Errorf("desktop executable must not be empty")
	}

	executable, err := filepath.Abs(executable)
	if err != nil {
		return nil, fmt.Errorf("resolve desktop executable: %w", err)
	}

	info, err := os.Lstat(executable)
	if err != nil {
		return nil, fmt.Errorf("inspect desktop executable: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("desktop executable is not a regular file")
	}

	dataHome, err := userDataHome()
	if err != nil {
		return nil, err
	}

	desktopPath := filepath.Join(dataHome, "applications", options.ID+".desktop")

	iconName := "application-x-executable"
	iconPath := ""

	if len(options.Icon) > 0 {
		ext, err := ValidateIcon(options.Icon)
		if err != nil {
			return nil, err
		}

		if ext != ".png" && ext != ".svg" {
			return nil, fmt.Errorf(
				"Linux desktop icons must use PNG or SVG format",
			)
		}

		iconName = options.ID

		directory := "scalable"

		if ext == ".png" {
			directory = "256x256"
		}

		iconPath = filepath.Join(
			dataHome,
			"icons",
			"hicolor",
			directory,
			"apps",
			options.ID+ext,
		)

		if err := writeAtomicFile(iconPath, options.Icon, 0o644); err != nil {
			return nil, fmt.Errorf("install application icon: %w", err)
		}
	}

	content := desktopFileContents(name, executable, iconName, options.Metadata)

	if err := writeAtomicFile(desktopPath, content, 0o644); err != nil {
		return nil, fmt.Errorf("install desktop entry: %w", err)
	}

	return &Result{
		DesktopPath: desktopPath,
		IconPath:    iconPath,
	}, nil
}

func removeLinux(id, desktopPath, iconPath string) error {
	if !appIDPattern.MatchString(id) {
		return fmt.Errorf("invalid application ID for desktop cleanup")
	}

	if desktopPath == "" && iconPath == "" {
		return nil
	}

	dataHome, err := userDataHome()
	if err != nil {
		return err
	}

	if desktopPath != "" {
		expected := filepath.Join(dataHome, "applications", id+".desktop")

		if err := removeExpectedFile(desktopPath, expected); err != nil {
			return fmt.Errorf("remove desktop entry: %w", err)
		}
	}

	if iconPath != "" {
		if err := removeManagedIcon(dataHome, id, iconPath); err != nil {
			return fmt.Errorf("remove application icon: %w", err)
		}
	}

	return nil
}

func removeOldLinuxIcon(id, previous, current string) error {
	if previous == "" || previous == current {
		return nil
	}

	if !appIDPattern.MatchString(id) {
		return fmt.Errorf("invalid application ID for icon cleanup")
	}

	dataHome, err := userDataHome()
	if err != nil {
		return err
	}

	return removeManagedIcon(dataHome, id, previous)
}

func removeManagedIcon(dataHome, id, iconPath string) error {
	root := filepath.Join(dataHome, "icons", "hicolor")

	expectedPNG := filepath.Join(root, "256x256", "apps", id+".png")
	expectedSVG := filepath.Join(root, "scalable", "apps", id+".svg")

	if err := removeExpectedFile(iconPath, expectedPNG); err == nil {
		return nil
	} else if !errors.Is(err, errPathMismatch) {
		return err
	}

	if err := removeExpectedFile(iconPath, expectedSVG); err == nil {
		return nil
	} else if !errors.Is(err, errPathMismatch) {
		return err
	}

	return fmt.Errorf("refusing to remove an unmanaged icon path")
}

var errPathMismatch = errors.New("managed path mismatch")

func removeExpectedFile(actual, expected string) error {
	actualAbs, err := filepath.Abs(actual)
	if err != nil {
		return err
	}

	expectedAbs, err := filepath.Abs(expected)
	if err != nil {
		return err
	}

	if filepath.Clean(actualAbs) != filepath.Clean(expectedAbs) {
		return errPathMismatch
	}

	info, err := os.Lstat(actualAbs)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to remove a non-regular file")
	}

	return os.Remove(actualAbs)
}

func desktopFileContents(
	name string,
	executable string,
	iconName string,
	metadata Metadata,
) []byte {
	if iconName == "" {
		iconName = "application-x-executable"
	}

	terminal := "false"

	if metadata.Terminal {
		terminal = "true"
	}

	execLine := desktopExecArgument(executable)

	switch metadata.FieldCode {
	case "%U", "%u", "%F", "%f":
		execLine += " " + metadata.FieldCode
	}

	var content strings.Builder

	content.WriteString("[Desktop Entry]\n")
	content.WriteString("Version=1.0\n")
	content.WriteString("Type=Application\n")

	writeDesktopLine(&content, "Name=", escapeDesktopValue(name))
	writeDesktopLine(&content, "Exec=", execLine)

	if metadata.WorkingDirectory != "" {
		writeDesktopLine(
			&content,
			"Path=",
			escapeDesktopValue(metadata.WorkingDirectory),
		)
	}

	writeDesktopLine(&content, "Icon=", escapeDesktopValue(iconName))
	writeDesktopLine(&content, "Terminal=", terminal)
	writeDesktopLine(&content, "Categories=", normalizeCategories(metadata.Categories))

	content.WriteString("StartupNotify=true\n")
	content.WriteString("X-Pkgferry-Managed=true\n")

	if metadata.AppImage {
		content.WriteString("X-AppImage=true\n")
	}

	if metadata.Comment != "" {
		writeDesktopLine(&content, "Comment=", escapeDesktopValue(metadata.Comment))
	}

	if metadata.GenericName != "" {
		writeDesktopLine(&content, "GenericName=", escapeDesktopValue(metadata.GenericName))
	}

	return []byte(content.String())
}

func escapeDesktopValue(value string) string {
	value = cleanDesktopValue(value)

	return strings.NewReplacer(
		`\`, `\\`,
		"\t", `\t`,
	).Replace(value)
}

func desktopExecArgument(value string) string {
	return `"` + strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"`", "\\`",
		"$", `\$`,
		"%", "%%",
	).Replace(value) + `"`
}

func normalizeCategories(value string) string {
	if strings.TrimSpace(value) == "" {
		return "Utility;"
	}

	var categories []string

	for item := range strings.SplitSeq(value, ";") {
		item = strings.TrimSpace(item)

		if item == "" {
			continue
		}

		var valid strings.Builder

		for _, char := range item {
			if (char >= 'a' && char <= 'z') ||
				(char >= 'A' && char <= 'Z') ||
				(char >= '0' && char <= '9') ||
				char == '-' {
				valid.WriteRune(char)
			}
		}

		if valid.Len() > 0 {
			categories = append(categories, valid.String())
		}
	}

	if len(categories) == 0 {
		return "Utility;"
	}

	return strings.Join(categories, ";") + ";"
}

func cleanDesktopValue(value string) string {
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "\x00", "")

	return strings.TrimSpace(value)
}

func writeDesktopLine(builder *strings.Builder, key, value string) {
	builder.WriteString(key)
	builder.WriteString(value)
	builder.WriteByte('\n')
}

func userDataHome() (string, error) {
	if value := os.Getenv("XDG_DATA_HOME"); value != "" {
		if !filepath.IsAbs(value) {
			return "", fmt.Errorf("XDG_DATA_HOME must be absolute")
		}

		return filepath.Clean(value), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".local", "share"), nil
}

func writeAtomicFile(
	destination string,
	data []byte,
	mode os.FileMode,
) error {
	dir := filepath.Dir(destination)

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	file, err := os.CreateTemp(dir, ".pkgferry-*.tmp")
	if err != nil {
		return err
	}

	temporary := file.Name()
	defer os.Remove(temporary)

	if err := file.Chmod(mode); err != nil {
		_ = file.Close()
		return err
	}

	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}

	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}

	if err := file.Close(); err != nil {
		return err
	}

	existing, err := os.Lstat(destination)

	if errors.Is(err, os.ErrNotExist) {
		return os.Rename(temporary, destination)
	}

	if err != nil {
		return err
	}

	if !existing.Mode().IsRegular() ||
		existing.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf(
			"refusing to replace a non-regular destination: %s",
			destination,
		)
	}

	backup := temporary + ".backup"

	if err := os.Rename(destination, backup); err != nil {
		return fmt.Errorf("backup existing file: %w", err)
	}

	if err := os.Rename(temporary, destination); err != nil {
		if restoreErr := os.Rename(backup, destination); restoreErr != nil {
			return fmt.Errorf(
				"replace file: %w; restore previous file: %v",
				err,
				restoreErr,
			)
		}

		return err
	}

	_ = os.Remove(backup)

	return nil
}
