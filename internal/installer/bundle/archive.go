package bundle

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type ArchiveFormat string

const (
	ArchiveZIP   ArchiveFormat = "zip"
	ArchiveTAR   ArchiveFormat = "tar"
	ArchiveTARGZ ArchiveFormat = "tar.gz"
)

const (
	defaultMaxExtractedBytes int64 = 8 << 30
	defaultMaxArchiveEntries       = 100000
)

type ArchiveLimits struct {
	MaxExtractedBytes int64
	MaxEntries        int
}

type ArchiveManifest struct {
	Files       []string
	Directories []string
}

type extractionState struct {
	root       string
	limits     ArchiveLimits
	entries    int
	totalBytes int64
	files      map[string]struct{}
	dirs       map[string]struct{}
}

func DetectArchiveFormat(name string) (ArchiveFormat, error) {
	lower := strings.ToLower(name)

	switch {
	case strings.HasSuffix(lower, ".tar.gz"),
		strings.HasSuffix(lower, ".tgz"):
		return ArchiveTARGZ, nil

	case strings.HasSuffix(lower, ".tar"):
		return ArchiveTAR, nil

	case strings.HasSuffix(lower, ".zip"):
		return ArchiveZIP, nil

	default:
		return "", fmt.Errorf(
			"unsupported archive format %q; supported formats are ZIP, TAR and TAR.GZ",
			name,
		)
	}
}

func ExtractArchive(
	ctx context.Context,
	archivePath string,
	destination string,
	limits ArchiveLimits,
) (ArchiveManifest, error) {
	if ctx == nil {
		return ArchiveManifest{}, fmt.Errorf("context must not be nil")
	}

	if archivePath == "" || destination == "" {
		return ArchiveManifest{}, fmt.Errorf(
			"archive and destination paths must not be empty",
		)
	}

	format, err := DetectArchiveFormat(archivePath)
	if err != nil {
		return ArchiveManifest{}, err
	}

	destination, err = filepath.Abs(destination)
	if err != nil {
		return ArchiveManifest{}, fmt.Errorf(
			"resolve extraction directory: %w",
			err,
		)
	}

	info, err := os.Lstat(destination)
	if err != nil {
		return ArchiveManifest{}, fmt.Errorf(
			"inspect extraction directory: %w",
			err,
		)
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ArchiveManifest{}, fmt.Errorf(
			"extraction destination must be a real directory",
		)
	}

	existing, err := os.ReadDir(destination)
	if err != nil {
		return ArchiveManifest{}, err
	}

	if len(existing) != 0 {
		return ArchiveManifest{}, fmt.Errorf(
			"extraction destination must be empty",
		)
	}

	if limits.MaxExtractedBytes <= 0 {
		limits.MaxExtractedBytes = defaultMaxExtractedBytes
	}

	if limits.MaxEntries <= 0 {
		limits.MaxEntries = defaultMaxArchiveEntries
	}

	state := &extractionState{
		root:   destination,
		limits: limits,
		files:  make(map[string]struct{}),
		dirs:   make(map[string]struct{}),
	}

	switch format {
	case ArchiveZIP:
		err = state.extractZIP(ctx, archivePath)

	case ArchiveTAR:
		err = state.extractTARFile(ctx, archivePath)

	case ArchiveTARGZ:
		err = state.extractTARGZ(ctx, archivePath)
	}

	if err != nil {
		return ArchiveManifest{}, err
	}

	manifest := ArchiveManifest{
		Files:       mapKeys(state.files),
		Directories: mapKeys(state.dirs),
	}

	return manifest, nil
}

func mapKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))

	for value := range values {
		result = append(result, value)
	}

	sort.Strings(result)
	return result
}

func (s *extractionState) checkContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return nil
}

func (s *extractionState) recordEntry(ctx context.Context) error {
	if err := s.checkContext(ctx); err != nil {
		return err
	}

	s.entries++

	if s.entries > s.limits.MaxEntries {
		return fmt.Errorf(
			"archive exceeds maximum entry count of %d",
			s.limits.MaxEntries,
		)
	}

	return nil
}

func archiveRelativePath(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, '\x00') {
		return "", fmt.Errorf("archive contains an empty or invalid path")
	}

	if strings.Contains(name, "\\") {
		return "", fmt.Errorf(
			"archive contains a path with backslashes: %q",
			name,
		)
	}

	if strings.HasPrefix(name, "/") {
		return "", fmt.Errorf(
			"archive contains an absolute path: %q",
			name,
		)
	}

	for _, component := range strings.Split(
		strings.TrimSuffix(name, "/"),
		"/",
	) {
		if component == ".." {
			return "", fmt.Errorf(
				"archive contains a parent-directory traversal: %q",
				name,
			)
		}
	}

	clean := path.Clean(strings.TrimSuffix(name, "/"))

	if clean == "." {
		return "", nil
	}

	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf(
			"archive contains an unsafe relative path: %q",
			name,
		)
	}

	for _, component := range strings.Split(clean, "/") {
		if component == "" || component == "." || component == ".." {
			return "", fmt.Errorf(
				"archive contains an unsafe path component: %q",
				name,
			)
		}

		if strings.ContainsAny(component, `<>:"|?*`) {
			return "", fmt.Errorf(
				"archive contains a non-portable filename: %q",
				name,
			)
		}

		if strings.HasSuffix(component, ".") ||
			strings.HasSuffix(component, " ") ||
			isReservedArchiveName(component) {
			return "", fmt.Errorf(
				"archive contains a Windows-invalid filename: %q",
				name,
			)
		}

		for _, character := range component {
			if character < 0x20 || character == 0x7f {
				return "", fmt.Errorf(
					"archive contains a control character in path %q",
					name,
				)
			}
		}
	}

	return clean, nil
}

func isReservedArchiveName(name string) bool {
	base := strings.SplitN(name, ".", 2)[0]
	base = strings.ToUpper(strings.TrimRight(base, " ."))

	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}

	if len(base) == 4 {
		prefix := base[:3]
		digit := base[3]

		if digit >= '1' && digit <= '9' {
			return prefix == "COM" || prefix == "LPT"
		}
	}

	return false
}

func (s *extractionState) destinationPath(relative string) (string, error) {
	if relative == "" {
		return s.root, nil
	}

	target := filepath.Join(
		s.root,
		filepath.FromSlash(relative),
	)

	relativeToRoot, err := filepath.Rel(s.root, target)
	if err != nil {
		return "", err
	}

	if !filepath.IsLocal(relativeToRoot) {
		return "", fmt.Errorf(
			"archive path escapes extraction directory: %q",
			relative,
		)
	}

	return target, nil
}

func (s *extractionState) ensureDirectory(relative string) error {
	if relative == "" {
		return nil
	}

	current := s.root

	for _, component := range strings.Split(relative, "/") {
		current = filepath.Join(current, component)

		info, err := os.Lstat(current)

		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(current, 0o755); err != nil {
				return fmt.Errorf("create extraction directory: %w", err)
			}
		} else if err != nil {
			return fmt.Errorf("inspect extraction directory: %w", err)
		} else if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf(
				"archive path conflicts with an existing non-directory: %q",
				current,
			)
		}

		rel, err := filepath.Rel(s.root, current)
		if err != nil {
			return err
		}

		s.dirs[filepath.ToSlash(rel)] = struct{}{}
	}

	return nil
}

func (s *extractionState) ensureParentDirectories(relative string) error {
	parent := path.Dir(relative)

	if parent == "." {
		return nil
	}

	return s.ensureDirectory(parent)
}

func (s *extractionState) addFile(
	ctx context.Context,
	relative string,
	reader io.Reader,
	size int64,
	mode os.FileMode,
) error {
	if size < 0 {
		return fmt.Errorf("archive contains a negative file size")
	}

	if size > s.limits.MaxExtractedBytes-s.totalBytes {
		return fmt.Errorf(
			"archive exceeds maximum extracted size of %d bytes",
			s.limits.MaxExtractedBytes,
		)
	}

	if _, exists := s.files[relative]; exists {
		return fmt.Errorf("archive contains duplicate file %q", relative)
	}

	if err := s.ensureParentDirectories(relative); err != nil {
		return err
	}

	target, err := s.destinationPath(relative)
	if err != nil {
		return err
	}

	if _, err := os.Lstat(target); err == nil {
		return fmt.Errorf("archive contains a conflicting entry %q", relative)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect archive target: %w", err)
	}

	if mode.Perm() == 0 {
		mode = 0o644
	}

	mode = mode.Perm() & 0o777

	if runtime.GOOS == "windows" {
		mode = 0o644
	}

	file, err := os.OpenFile(
		target,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		mode,
	)
	if err != nil {
		return fmt.Errorf("create extracted file %q: %w", relative, err)
	}

	copied, copyErr := io.CopyN(
		file,
		contextReader{ctx: ctx, reader: reader},
		size,
	)

	closeErr := file.Close()

	if copyErr != nil {
		_ = os.Remove(target)
		return fmt.Errorf("extract file %q: %w", relative, copyErr)
	}

	if copied != size {
		_ = os.Remove(target)
		return fmt.Errorf(
			"extracted file size mismatch for %q",
			relative,
		)
	}

	if closeErr != nil {
		_ = os.Remove(target)
		return fmt.Errorf("close extracted file %q: %w", relative, closeErr)
	}

	s.files[relative] = struct{}{}
	s.totalBytes += copied

	return nil
}

func (s *extractionState) addDirectory(relative string) error {
	return s.ensureDirectory(relative)
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.reader.Read(buffer)
}

func (s *extractionState) extractZIP(
	ctx context.Context,
	archivePath string,
) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open ZIP archive: %w", err)
	}
	defer reader.Close()

	for _, entry := range reader.File {
		if err := s.recordEntry(ctx); err != nil {
			return err
		}

		relative, err := archiveRelativePath(entry.Name)
		if err != nil {
			return err
		}

		mode := entry.Mode()
		isDirectory := entry.FileInfo().IsDir() ||
			strings.HasSuffix(entry.Name, "/")

		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf(
				"ZIP symbolic links are not supported: %q",
				entry.Name,
			)
		}

		if isDirectory {
			if err := s.addDirectory(relative); err != nil {
				return err
			}
			continue
		}

		if !mode.IsRegular() {
			return fmt.Errorf(
				"ZIP contains an unsupported file type: %q",
				entry.Name,
			)
		}

		if entry.UncompressedSize64 > uint64(1<<63-1) {
			return fmt.Errorf("ZIP entry is too large: %q", entry.Name)
		}

		if entry.UncompressedSize64 >
			uint64(s.limits.MaxExtractedBytes-s.totalBytes) {
			return fmt.Errorf("ZIP exceeds extraction size limit")
		}

		input, err := entry.Open()
		if err != nil {
			return fmt.Errorf("open ZIP entry %q: %w", entry.Name, err)
		}

		err = s.addFile(
			ctx,
			relative,
			input,
			int64(entry.UncompressedSize64),
			mode,
		)

		closeErr := input.Close()

		if err != nil {
			return err
		}

		if closeErr != nil {
			return fmt.Errorf("close ZIP entry %q: %w", entry.Name, closeErr)
		}
	}

	return nil
}

func (s *extractionState) extractTAR(
	ctx context.Context,
	reader io.Reader,
) error {
	tarReader := tar.NewReader(reader)

	for {
		if err := s.checkContext(ctx); err != nil {
			return err
		}

		header, err := tarReader.Next()

		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("read TAR header: %w", err)
		}

		if err := s.recordEntry(ctx); err != nil {
			return err
		}

		relative, err := archiveRelativePath(header.Name)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := s.addDirectory(relative); err != nil {
				return err
			}

		case tar.TypeReg, tar.TypeRegA:
			if relative == "" {
				return fmt.Errorf("TAR contains a file with an empty path")
			}

			if err := s.addFile(
				ctx,
				relative,
				tarReader,
				header.Size,
				os.FileMode(header.Mode),
			); err != nil {
				return err
			}

		default:
			return fmt.Errorf(
				"unsupported TAR entry type %d for %q; "+
					"links and special files are not allowed",
				header.Typeflag,
				header.Name,
			)
		}
	}
}

func (s *extractionState) extractTARFile(
	ctx context.Context,
	archivePath string,
) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open TAR archive: %w", err)
	}
	defer file.Close()

	return s.extractTAR(ctx, file)
}

func (s *extractionState) extractTARGZ(
	ctx context.Context,
	archivePath string,
) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open TAR.GZ archive: %w", err)
	}
	defer file.Close()

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("open GZIP stream: %w", err)
	}
	defer gzipReader.Close()

	return s.extractTAR(ctx, gzipReader)
}
