package bundle

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

type ArchiveFormat string

const (
	ArchiveZIP    ArchiveFormat = "zip"
	ArchiveTAR    ArchiveFormat = "tar"
	ArchiveTARGZ  ArchiveFormat = "tar.gz"
	ArchiveTARBZ2 ArchiveFormat = "tar.bz2"
	ArchiveTARXZ  ArchiveFormat = "tar.xz"
	ArchiveTARZST ArchiveFormat = "tar.zst"
	Archive7Z     ArchiveFormat = "7z"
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

	case strings.HasSuffix(lower, ".tar.bz2"),
		strings.HasSuffix(lower, ".tbz2"),
		strings.HasSuffix(lower, ".tbz"),
		strings.HasSuffix(lower, ".tar.bz"):
		return ArchiveTARBZ2, nil

	case strings.HasSuffix(lower, ".tar.xz"),
		strings.HasSuffix(lower, ".txz"):
		return ArchiveTARXZ, nil

	case strings.HasSuffix(lower, ".tar.zst"),
		strings.HasSuffix(lower, ".tzst"):
		return ArchiveTARZST, nil

	case strings.HasSuffix(lower, ".tar"):
		return ArchiveTAR, nil

	case strings.HasSuffix(lower, ".7z"):
		return Archive7Z, nil

	case strings.HasSuffix(lower, ".zip"):
		return ArchiveZIP, nil

	default:
		return "", fmt.Errorf(
			"unsupported archive format %q; supported formats are "+
				"ZIP, TAR, TAR.GZ, TAR.BZ2, TAR.XZ, TAR.ZST and 7Z",
			name,
		)
	}
}

func archiveFileSuffix(format ArchiveFormat) string {
	switch format {
	case ArchiveZIP:
		return ".zip"
	case ArchiveTAR:
		return ".tar"
	case ArchiveTARGZ:
		return ".tar.gz"
	case ArchiveTARBZ2:
		return ".tar.bz2"
	case ArchiveTARXZ:
		return ".tar.xz"
	case ArchiveTARZST:
		return ".tar.zst"
	case Archive7Z:
		return ".7z"
	default:
		return ""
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

	case ArchiveTARBZ2:
		err = state.extractTARBZ2(ctx, archivePath)

	case ArchiveTARXZ:
		err = state.extractTARXZ(ctx, archivePath)

	case ArchiveTARZST:
		err = state.extractTARZST(ctx, archivePath)

	case Archive7Z:
		err = state.extract7Z(ctx, archivePath)

	default:
		err = fmt.Errorf("unsupported archive format %q", format)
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

		case tar.TypeReg:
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

func (s *extractionState) extractTARBZ2(
	ctx context.Context,
	archivePath string,
) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open TAR.BZ2 archive: %w", err)
	}
	defer file.Close()

	reader := bzip2.NewReader(
		contextReader{
			ctx:    ctx,
			reader: file,
		},
	)

	return s.extractTAR(ctx, reader)
}

func (s *extractionState) extractTARXZ(
	ctx context.Context,
	archivePath string,
) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open TAR.XZ archive: %w", err)
	}
	defer file.Close()

	reader, err := (xz.ReaderConfig{
		// Prevent excessive memory allocation from hostile XZ headers.
		DictCap: 128 << 20,
	}).NewReader(
		contextReader{
			ctx:    ctx,
			reader: file,
		},
	)
	if err != nil {
		return fmt.Errorf("open XZ stream: %w", err)
	}

	return s.extractTAR(ctx, reader)
}

func (s *extractionState) extractTARZST(
	ctx context.Context,
	archivePath string,
) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open TAR.ZST archive: %w", err)
	}
	defer file.Close()

	decoder, err := zstd.NewReader(
		contextReader{
			ctx:    ctx,
			reader: file,
		},
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderMaxWindow(128<<20),
		zstd.WithDecoderMaxMemory(256<<20),
	)
	if err != nil {
		return fmt.Errorf("open Zstandard stream: %w", err)
	}
	defer decoder.Close()

	return s.extractTAR(ctx, decoder)
}

func sevenZipRelativePath(name string) (string, error) {
	// 7-Zip archives may store Windows-style path separators.
	// Normalize first, then run the same security validation as TAR/ZIP.
	name = strings.ReplaceAll(name, `\`, "/")

	return archiveRelativePath(name)
}

func (s *extractionState) extract7Z(
	ctx context.Context,
	archivePath string,
) error {
	reader, err := sevenzip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open 7-Zip archive: %w", err)
	}
	defer reader.Close()

	for _, entry := range reader.File {
		if err := s.recordEntry(ctx); err != nil {
			return err
		}

		relative, err := sevenZipRelativePath(entry.Name)
		if err != nil {
			return err
		}

		info := entry.FileInfo()
		mode := entry.Mode()

		// Reject links before attempting to access their contents.
		if mode&fs.ModeSymlink != 0 {
			return fmt.Errorf(
				"7-Zip symbolic links are not supported: %q",
				entry.Name,
			)
		}

		if info.IsDir() || mode.IsDir() {
			if relative == "" {
				continue
			}

			if err := s.addDirectory(relative); err != nil {
				return err
			}

			continue
		}

		if relative == "" {
			return fmt.Errorf(
				"7-Zip contains a file with an empty path",
			)
		}

		if !mode.IsRegular() {
			return fmt.Errorf(
				"7-Zip contains an unsupported file type: %q",
				entry.Name,
			)
		}

		// Check the declared uncompressed size BEFORE opening the entry.
		// For highly compressed archives.
		size := entry.UncompressedSize

		if size > uint64(1<<63-1) {
			return fmt.Errorf(
				"7-Zip entry is too large: %q",
				entry.Name,
			)
		}

		remaining := s.limits.MaxExtractedBytes - s.totalBytes

		if remaining < 0 || size > uint64(remaining) {
			return fmt.Errorf(
				"7-Zip archive exceeds maximum extracted size",
			)
		}

		input, err := entry.Open()
		if err != nil {
			return fmt.Errorf(
				"open 7-Zip entry %q: %w",
				entry.Name,
				err,
			)
		}

		err = s.addFile(
			ctx,
			relative,
			input,
			int64(size),
			os.FileMode(mode),
		)

		// Consume EOF to trigger the 7z reader's final CRC validation.
		// The entry must not contain more data than its declared size.
		if err == nil {
			var extra [1]byte

			n, probeErr := io.ReadFull(input, extra[:])

			if n > 0 {
				err = fmt.Errorf(
					"7-Zip entry %q exceeds its declared size",
					entry.Name,
				)
			} else if probeErr != io.EOF {
				err = fmt.Errorf(
					"verify 7-Zip entry %q: %w",
					entry.Name,
					probeErr,
				)
			}
		}

		closeErr := input.Close()

		if err != nil {
			return err
		}

		if closeErr != nil {
			return fmt.Errorf(
				"close 7-Zip entry %q: %w",
				entry.Name,
				closeErr,
			)
		}
	}

	return nil
}
