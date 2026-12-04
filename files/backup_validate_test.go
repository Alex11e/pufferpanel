package files

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func backupArchive(t *testing.T, name string, kind byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	archive := tar.NewWriter(compressed)
	header := &tar.Header{Name: name, Typeflag: kind, Mode: 0600}
	if kind == tar.TypeReg {
		header.Size = 4
	}
	if err := archive.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	if kind == tar.TypeReg {
		if _, err := archive.Write([]byte("data")); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestValidateBackupArchive(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		ok   bool
	}{
		{"regular file", backupArchive(t, "root/disk.qcow2", tar.TypeReg), true},
		{"traversal", backupArchive(t, "../disk.qcow2", tar.TypeReg), false},
		{"absolute path", backupArchive(t, "/disk.qcow2", tar.TypeReg), false},
		{"symlink", backupArchive(t, "root/disk.qcow2", tar.TypeSymlink), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateBackupArchive(bytes.NewReader(tt.data))
			if (err == nil) != tt.ok {
				t.Fatalf("validation error = %v, want valid = %v", err, tt.ok)
			}
		})
	}
	t.Run("truncated", func(t *testing.T) {
		data := backupArchive(t, "root/disk.qcow2", tar.TypeReg)
		if err := ValidateBackupArchive(bytes.NewReader(data[:len(data)-6])); err == nil {
			t.Fatal("truncated archive accepted")
		}
	})
}

func TestCompressedBackupValidates(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	backups := filepath.Join(root, "backups")
	for _, dir := range []string{data, backups} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(data, "disk.qcow2"), []byte("disk content"), 0600); err != nil {
		t.Fatal(err)
	}
	source, err := NewFileServer(data, -1, -1, false)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	destination, err := NewFileServer(backups, -1, -1, false)
	if err != nil {
		t.Fatal(err)
	}
	defer destination.Close()
	if err := Compress(source, destination, "backup.tar.gz", []string{"."}); err != nil {
		t.Fatal(err)
	}
	file, err := destination.Open("backup.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := ValidateBackupArchive(file); err != nil {
		t.Fatalf("created backup failed validation: %v", err)
	}
}
