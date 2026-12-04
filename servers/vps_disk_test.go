package servers

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestValidateVpsDiskHeader(t *testing.T) {
	header := make([]byte, 104)
	copy(header, []byte{'Q', 'F', 'I', 0xfb})
	binary.BigEndian.PutUint32(header[4:8], 3)
	tests := []struct {
		name   string
		mutate func([]byte) []byte
		valid  bool
	}{
		{"qcow2", func(b []byte) []byte { return b }, true},
		{"version 2", func(b []byte) []byte { binary.BigEndian.PutUint32(b[4:8], 2); return b }, true},
		{"short", func(b []byte) []byte { return b[:20] }, false},
		{"raw", func(b []byte) []byte { b[0] = 0; return b }, false},
		{"backing file", func(b []byte) []byte { binary.BigEndian.PutUint64(b[8:16], 104); return b }, false},
		{"external data", func(b []byte) []byte { binary.BigEndian.PutUint64(b[72:80], 4); return b }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := tt.mutate(append([]byte(nil), header...))
			err := validateVpsDiskHeader(bytes.NewReader(data))
			if (err == nil) != tt.valid {
				t.Fatalf("validation error = %v, valid = %v", err, tt.valid)
			}
		})
	}
}

func TestVpsDiskTarget(t *testing.T) {
	const gib = 1024 * 1024 * 1024
	tests := []struct {
		name    string
		current uint64
		size    uint64
		want    uint64
	}{
		{"grow", 20 * gib, 30, 30 * gib},
		{"equal", 20 * gib, 20, 0},
		{"shrink", 20 * gib, 19, 0},
		{"zero", 0, 0, 0},
		{"maximum", 0, maxVpsDiskGiB, maxVpsDiskGiB * gib},
		{"above maximum", 0, maxVpsDiskGiB + 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := vpsDiskTarget(tt.current, tt.size)
			if got != tt.want || (err == nil) != (tt.want != 0) {
				t.Fatalf("target = %d, error = %v; want %d", got, err, tt.want)
			}
		})
	}
}

func TestQemuDiskCommand(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux file descriptor paths")
	}
	if _, err := exec.LookPath("qemu-img"); err != nil {
		t.Skip("qemu-img is not installed")
	}
	path := filepath.Join(t.TempDir(), "disk.qcow2")
	if output, err := exec.Command("qemu-img", "create", "-f", "qcow2", path, "1M").CombinedOutput(); err != nil {
		t.Fatalf("create disk: %s: %v", output, err)
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := validateVpsDiskHeader(file); err != nil {
		t.Fatal(err)
	}
	if _, err := qemuDiskCommand(file, "resize", "-f", "qcow2", "/proc/self/fd/3", "2097152"); err != nil {
		t.Fatal(err)
	}
	output, err := qemuDiskCommand(file, "info", "--output=json", "-f", "qcow2", "/proc/self/fd/3")
	if err != nil {
		t.Fatal(err)
	}
	var info vpsDiskInfo
	if err := json.Unmarshal(output, &info); err != nil {
		t.Fatal(err)
	}
	if info.VirtualSize != 2097152 {
		t.Fatalf("disk size = %d, want 2097152", info.VirtualSize)
	}
}
