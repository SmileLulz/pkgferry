package bundle

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type zipTestEntry struct {
	name string
	data string
	mode os.FileMode
}

func createTestZIP(t *testing.T, entries []zipTestEntry) string {
	t.Helper()

	archivePath := filepath.Join(t.TempDir(), "test.zip")

	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}

	writer := zip.NewWriter(file)

	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name}
		header.SetMode(entry.mode)

		output, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := output.Write([]byte(entry.data)); err != nil {
			t.Fatal(err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	return archivePath
}

func createTestTARGZ(t *testing.T, entries []struct {
	name     string
	data     string
	typeflag byte
	mode     int64
	linkname string
}) string {
	t.Helper()

	archivePath := filepath.Join(t.TempDir(), "test.tar.gz")

	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}

	gz := gzip.NewWriter(file)
	writer := tar.NewWriter(gz)

	for _, entry := range entries {
		header := &tar.Header{
			Name:     entry.name,
			Size:     int64(len(entry.data)),
			Typeflag: entry.typeflag,
			Mode:     entry.mode,
			Linkname: entry.linkname,
		}

		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}

		if entry.typeflag == tar.TypeReg ||
			entry.typeflag == tar.TypeRegA {
			if _, err := writer.Write([]byte(entry.data)); err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	return archivePath
}

func newStagingDir(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "staging")

	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestDetectArchiveFormat(t *testing.T) {
	tests := []struct {
		name    string
		want    ArchiveFormat
		wantErr bool
	}{
		{"application.zip", ArchiveZIP, false},
		{"application.ZIP", ArchiveZIP, false},
		{"application.tar", ArchiveTAR, false},
		{"application.tar.gz", ArchiveTARGZ, false},
		{"application.tgz", ArchiveTARGZ, false},
		{"application.tar.xz", "", true},
		{"application.tar.zst", "", true},
		{"application.7z", "", true},
		{"application.exe", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DetectArchiveFormat(tt.name)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}

			if err == nil && got != tt.want {
				t.Errorf("format = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestArchiveRelativePathRejectsUnsafePaths(t *testing.T) {
	tests := []string{
		"../outside",
		"app/../../outside",
		"app/../outside",
		"/etc/passwd",
		`C:\Windows\System32`,
		`app\binary`,
		"CON/file",
		"folder/NUL.txt",
		"invalid?.txt",
		"invalid*.txt",
		"trailing./file",
	}

	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := archiveRelativePath(name); err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
		})
	}
}

func TestExtractZIP(t *testing.T) {
	archivePath := createTestZIP(t, []zipTestEntry{
		{
			name: "MyApplication/",
			mode: os.ModeDir | 0o755,
		},
		{
			name: "MyApplication/bin/",
			mode: os.ModeDir | 0o755,
		},
		{
			name: "MyApplication/bin/myapp",
			data: "application executable",
			mode: 0o755,
		},
		{
			name: "MyApplication/README.md",
			data: "Application documentation",
			mode: 0o644,
		},
	})

	destination := newStagingDir(t)

	manifest, err := ExtractArchive(
		context.Background(),
		archivePath,
		destination,
		ArchiveLimits{},
	)
	if err != nil {
		t.Fatalf("ExtractArchive(): %v", err)
	}

	executable := filepath.Join(
		destination,
		"MyApplication",
		"bin",
		"myapp",
	)

	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "application executable" {
		t.Errorf("unexpected extracted contents: %q", data)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(executable)
		if err != nil {
			t.Fatal(err)
		}

		if info.Mode().Perm()&0o111 == 0 {
			t.Error("executable permission was not preserved")
		}
	}

	if len(manifest.Files) != 2 {
		t.Errorf("got %d files, want 2", len(manifest.Files))
	}
}

func TestExtractTARGZ(t *testing.T) {
	archivePath := createTestTARGZ(t, []struct {
		name     string
		data     string
		typeflag byte
		mode     int64
		linkname string
	}{
		{
			name:     "app/",
			typeflag: tar.TypeDir,
			mode:     0o755,
		},
		{
			name:     "app/bin/",
			typeflag: tar.TypeDir,
			mode:     0o755,
		},
		{
			name:     "app/bin/myapp",
			data:     "test executable",
			typeflag: tar.TypeReg,
			mode:     0o755,
		},
	})

	destination := newStagingDir(t)

	manifest, err := ExtractArchive(
		context.Background(),
		archivePath,
		destination,
		ArchiveLimits{},
	)
	if err != nil {
		t.Fatalf("ExtractArchive(): %v", err)
	}

	executable := filepath.Join(destination, "app", "bin", "myapp")

	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "test executable" {
		t.Errorf("unexpected contents: %q", data)
	}

	if len(manifest.Files) != 1 {
		t.Errorf("got %d files, want 1", len(manifest.Files))
	}
}

func TestExtractRejectsTraversal(t *testing.T) {
	archivePath := createTestTARGZ(t, []struct {
		name     string
		data     string
		typeflag byte
		mode     int64
		linkname string
	}{
		{
			name:     "../escape.txt",
			data:     "outside",
			typeflag: tar.TypeReg,
			mode:     0o644,
		},
	})

	root := t.TempDir()
	destination := filepath.Join(root, "staging")

	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := ExtractArchive(
		context.Background(),
		archivePath,
		destination,
		ArchiveLimits{},
	)

	if err == nil {
		t.Fatal("expected archive traversal to be rejected")
	}

	if _, err := os.Stat(filepath.Join(root, "escape.txt")); !os.IsNotExist(err) {
		t.Errorf("archive escaped extraction directory: %v", err)
	}
}

func TestExtractRejectsSymlink(t *testing.T) {
	archivePath := createTestTARGZ(t, []struct {
		name     string
		data     string
		typeflag byte
		mode     int64
		linkname string
	}{
		{
			name:     "app/link",
			typeflag: tar.TypeSymlink,
			mode:     0o777,
			linkname: "../../outside",
		},
	})

	destination := newStagingDir(t)

	_, err := ExtractArchive(
		context.Background(),
		archivePath,
		destination,
		ArchiveLimits{},
	)

	if err == nil {
		t.Fatal("expected symbolic link to be rejected")
	}
}

func TestExtractRejectsHardlink(t *testing.T) {
	archivePath := createTestTARGZ(t, []struct {
		name     string
		data     string
		typeflag byte
		mode     int64
		linkname string
	}{
		{
			name:     "app/link",
			typeflag: tar.TypeLink,
			mode:     0o644,
			linkname: "app/target",
		},
	})

	destination := newStagingDir(t)

	_, err := ExtractArchive(
		context.Background(),
		archivePath,
		destination,
		ArchiveLimits{},
	)

	if err == nil {
		t.Fatal("expected hard link to be rejected")
	}
}

func TestExtractRejectsOversizedArchive(t *testing.T) {
	archivePath := createTestZIP(t, []zipTestEntry{
		{
			name: "large.bin",
			data: strings.Repeat("A", 1024),
			mode: 0o644,
		},
	})

	destination := newStagingDir(t)

	_, err := ExtractArchive(
		context.Background(),
		archivePath,
		destination,
		ArchiveLimits{
			MaxExtractedBytes: 100,
			MaxEntries:        100,
		},
	)

	if err == nil {
		t.Fatal("expected extraction limit to be enforced")
	}
}

func TestExtractRejectsNonEmptyDestination(t *testing.T) {
	archivePath := createTestZIP(t, []zipTestEntry{
		{
			name: "app",
			data: "application",
			mode: 0o644,
		},
	})

	destination := newStagingDir(t)

	if err := os.WriteFile(
		filepath.Join(destination, "existing.txt"),
		[]byte("existing"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	_, err := ExtractArchive(
		context.Background(),
		archivePath,
		destination,
		ArchiveLimits{},
	)

	if err == nil {
		t.Fatal("expected non-empty destination to be rejected")
	}
}
