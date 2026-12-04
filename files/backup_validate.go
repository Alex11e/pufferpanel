package files

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

func ValidateBackupArchive(source io.Reader) error {
	reader, err := gzip.NewReader(source)
	if err != nil {
		return err
	}
	defer reader.Close()
	archive := tar.NewReader(reader)
	entries := 0
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		name := path.Clean(header.Name)
		if header.Name == "" || strings.Contains(header.Name, "\\") || path.IsAbs(header.Name) || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("unsafe backup entry %q", header.Name)
		}
		switch header.Typeflag {
		case tar.TypeReg, tar.TypeRegA, tar.TypeDir:
		default:
			return fmt.Errorf("unsupported backup entry type for %q", header.Name)
		}
		entries++
		if _, err := io.Copy(io.Discard, archive); err != nil {
			return err
		}
	}
	if entries == 0 {
		return errors.New("backup archive contains no entries")
	}
	_, err = io.Copy(io.Discard, reader)
	return err
}
