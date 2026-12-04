package servers

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

const maxVpsDiskGiB = 65536

func vpsDiskTarget(currentBytes, sizeGiB uint64) (uint64, error) {
	if sizeGiB == 0 || sizeGiB > maxVpsDiskGiB {
		return 0, fmt.Errorf("disk size must be between 1 and %d GiB", maxVpsDiskGiB)
	}
	sizeBytes := sizeGiB * 1024 * 1024 * 1024
	if sizeBytes <= currentBytes {
		return 0, fmt.Errorf("requested size must exceed the current size of %d bytes", currentBytes)
	}
	return sizeBytes, nil
}

type vpsDiskInfo struct {
	VirtualSize     uint64 `json:"virtual-size"`
	BackingFilename string `json:"backing-filename"`
	FormatSpecific  struct {
		Data struct {
			DataFile string `json:"data-file"`
		} `json:"data"`
	} `json:"format-specific"`
}

func qemuDiskCommand(file *os.File, args ...string) ([]byte, error) {
	command := exec.Command("qemu-img", args...)
	command.ExtraFiles = []*os.File{file}
	output, err := command.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("qemu-img: %w: %s", err, bytes.TrimSpace(output))
	}
	return output, nil
}

func validateVpsDiskHeader(reader io.Reader) error {
	header := make([]byte, 104)
	if _, err := io.ReadFull(reader, header); err != nil || !bytes.Equal(header[:4], []byte{'Q', 'F', 'I', 0xfb}) {
		return errors.New("only existing qcow2 disks can be expanded")
	}
	version := binary.BigEndian.Uint32(header[4:8])
	if (version != 2 && version != 3) || binary.BigEndian.Uint64(header[8:16]) != 0 || binary.BigEndian.Uint32(header[16:20]) != 0 ||
		(version == 3 && binary.BigEndian.Uint64(header[72:80])&4 != 0) {
		return errors.New("unsupported qcow2 version, backing file, or external data file")
	}
	return nil
}
