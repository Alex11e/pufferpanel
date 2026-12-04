package servers

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pufferpanel/pufferpanel/v3"
	"github.com/pufferpanel/pufferpanel/v3/files"
)

func testBackupServer(t *testing.T) *Server {
	t.Helper()
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	backupDir := filepath.Join(root, "backups")
	for _, dir := range []string{dataDir, backupDir} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	backupFS, err := files.NewFileServer(backupDir, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	previous := files.BackupFS
	files.BackupFS = backupFS
	t.Cleanup(func() {
		files.BackupFS = previous
		if err := backupFS.Close(); err != nil {
			t.Error(err)
		}
	})

	server := CreateProgram()
	server.Identifier = "backup-test"
	server.Type.Type = "hypervm"
	server.Execution.StopCommand = "system_powerdown"
	server.Variables["disk_file"] = pufferpanel.Variable{Value: "disk.qcow2"}
	server.RunningEnvironment, err = CreateEnvironment("tty", dataDir, backupDir, server)
	if err != nil {
		t.Fatal(err)
	}
	serverFS, err := files.NewFileServer(dataDir, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	server.SetFileServer(serverFS)
	t.Cleanup(func() {
		if err := server.GetFileServer().Close(); err != nil {
			t.Error(err)
		}
	})
	if err := os.WriteFile(filepath.Join(dataDir, "disk.qcow2"), []byte("original disk"), 0600); err != nil {
		t.Fatal(err)
	}
	return server
}

func waitForBackup(t *testing.T, server *Server, name string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		state, err := server.BackupState(name)
		if err != nil {
			t.Fatal(err)
		}
		if state == "complete" {
			return
		}
		if state != "pending" {
			t.Fatalf("backup finished with state %q", state)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("backup did not finish")
}

func TestBackupStorageLifecycle(t *testing.T) {
	for _, automatic := range []bool{false, true} {
		t.Run(map[bool]string{false: "manual", true: "automatic"}[automatic], func(t *testing.T) {
			server := testBackupServer(t)
			var name string
			var err error
			if automatic {
				name, err = server.StartAutomaticVpsBackup()
			} else {
				name, err = server.StartBackup()
			}
			if err != nil {
				t.Fatal(err)
			}
			waitForBackup(t, server, name)
			if err := server.ValidateBackup(name); err != nil {
				t.Fatalf("validate backup: %v", err)
			}
			backup, err := server.GetBackupFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if err := backup.Contents.Close(); err != nil {
				t.Fatal(err)
			}
			if err := server.DeleteBackup(name); err != nil {
				t.Fatal(err)
			}
			state, err := server.BackupState(name)
			if err != nil || state != "failed" {
				t.Fatalf("deleted backup: state %q, error %v", state, err)
			}
		})
	}
}

func TestBackupStorageUnavailable(t *testing.T) {
	server := testBackupServer(t)
	files.BackupFS = nil
	if _, err := server.StartBackup(); err == nil || !strings.Contains(err.Error(), "not initialized") {
		t.Fatalf("expected backup storage error, got %v", err)
	}
	if _, err := server.StartAutomaticVpsBackup(); err == nil || !strings.Contains(err.Error(), "not initialized") {
		t.Fatalf("expected automatic backup storage error, got %v", err)
	}
	if _, err := server.BackupState("missing.tar.gz"); err == nil {
		t.Fatal("expected backup status to report unavailable storage")
	}
	if err := server.StartRestore("missing.tar.gz"); err == nil {
		t.Fatal("expected restore to report unavailable storage")
	}
}

func TestBackupMaintenanceBlocksTasksAndDeletion(t *testing.T) {
	server := testBackupServer(t)
	previous := allServers
	allServers = append(allServers, server)
	t.Cleanup(func() { allServers = previous })

	server.backingUp.Store(true)
	_executeTask(server.Id(), "task")
	server.backingUp.Store(false)

	server.restoring.Store(true)
	_executeTask(server.Id(), "task")
	if err := server.DeleteBackup("backup.tar.gz"); err == nil {
		t.Fatal("backup deletion should be blocked during restore")
	}
	server.restoring.Store(false)

	server.runningTasks = 1
	if err := server.StartRestore("backup.tar.gz"); err == nil || !strings.Contains(err.Error(), "task") {
		t.Fatalf("restore should be blocked by running task, got %v", err)
	}
	server.runningTasks = 0
}

type runningBackupEnvironment struct {
	pufferpanel.EnvironmentImpl
}

func (runningBackupEnvironment) IsRunningImpl(*pufferpanel.Environment) (bool, error) {
	return true, nil
}

func TestAutomaticBackupWithoutConsole(t *testing.T) {
	server := testBackupServer(t)
	server.RunningEnvironment.Implementation = runningBackupEnvironment{}
	if err := server.Stop(); !errors.Is(err, pufferpanel.ErrConsoleUnavailable) {
		t.Fatalf("expected unavailable console error, got %v", err)
	}
	name, err := server.StartAutomaticVpsBackup()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		state, err := server.BackupState(name)
		if err != nil {
			t.Fatal(err)
		}
		if state == "failed" {
			if server.skipAutoRestart.Load() || server.vpsResizing.Load() {
				t.Fatal("automatic backup did not release its maintenance state")
			}
			if !server.TryFileAccess() {
				t.Fatal("automatic backup did not release file access")
			}
			server.ReleaseFileAccess()
			return
		}
		if state != "pending" {
			t.Fatalf("unexpected backup state %q", state)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("automatic backup did not report failure")
}
