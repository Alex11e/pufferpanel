//go:build linux

package servers

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupRestoreLifecycle(t *testing.T) {
	server := testBackupServer(t)
	name, err := server.StartBackup()
	if err != nil {
		t.Fatal(err)
	}
	waitForBackup(t, server, name)
	disk := filepath.Join(server.GetFileServer().Prefix(), "disk.qcow2")
	if err := os.WriteFile(disk, []byte("modified disk"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := server.StartRestore(name); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		status, message := server.RestoreStatus()
		if status == "failed" {
			t.Fatalf("restore failed: %s", message)
		}
		if status == "complete" {
			data, err := os.ReadFile(disk)
			if err != nil || string(data) != "original disk" {
				t.Fatalf("restored disk = %q, error %v", data, err)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("restore did not finish")
}
