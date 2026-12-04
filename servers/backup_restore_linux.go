//go:build linux

package servers

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/pufferpanel/pufferpanel/v3/files"
	"github.com/pufferpanel/pufferpanel/v3/logging"
	"golang.org/x/sys/unix"
)

func (p *Server) restoreBackupAtomically(backupServer files.FileServer, source string) error {
	root := p.GetFileServer().Prefix()
	var original unix.Stat_t
	if err := unix.Lstat(root, &original); err != nil {
		return fmt.Errorf("inspect server directory: %w", err)
	}
	if original.Mode&unix.S_IFMT != unix.S_IFDIR {
		return fmt.Errorf("server directory is not a real directory")
	}
	stage, err := os.MkdirTemp(filepath.Dir(root), ".puffer-restore-")
	if err != nil {
		return fmt.Errorf("create restore staging directory: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			if err := os.RemoveAll(stage); err != nil {
				p.Log(logging.Error, "Failed to remove restore staging directory %s: %s", stage, err)
			}
		}
	}()
	if err := os.Chmod(stage, os.FileMode(original.Mode)&os.ModePerm); err != nil {
		return fmt.Errorf("set restore directory permissions: %w", err)
	}
	if int(original.Uid) != os.Geteuid() || int(original.Gid) != os.Getegid() {
		if err := os.Chown(stage, int(original.Uid), int(original.Gid)); err != nil {
			return fmt.Errorf("set restore directory owner: %w", err)
		}
	}
	stagingFS, err := files.NewFileServer(stage, p.RunningEnvironment.GetUid(), p.RunningEnvironment.GetGid(), false)
	if err != nil {
		return fmt.Errorf("open restore staging directory: %w", err)
	}
	err = files.Extract(backupServer, source, stagingFS, "/", "*", true, nil)
	if err == nil {
		err = p.validateVpsBackupDisk(stagingFS)
	}
	closeErr := stagingFS.Close()
	if err != nil {
		return fmt.Errorf("extract backup into staging directory: %w", err)
	}
	if closeErr != nil {
		return fmt.Errorf("close restore staging directory: %w", closeErr)
	}
	if err := unix.Renameat2(unix.AT_FDCWD, root, unix.AT_FDCWD, stage, unix.RENAME_EXCHANGE); err != nil {
		return fmt.Errorf("atomically replace server directory: %w", err)
	}
	newFS, err := files.NewFileServer(root, p.RunningEnvironment.GetUid(), p.RunningEnvironment.GetGid(), false)
	if err != nil {
		if rollbackErr := unix.Renameat2(unix.AT_FDCWD, root, unix.AT_FDCWD, stage, unix.RENAME_EXCHANGE); rollbackErr != nil {
			cleanup = false
			return fmt.Errorf("open restored directory: %v; rollback failed, original files remain at %s: %w", err, stage, rollbackErr)
		}
		return fmt.Errorf("open restored directory: %w", err)
	}
	oldFS := p.GetFileServer()
	p.SetFileServer(newFS)
	if err := oldFS.Close(); err != nil {
		p.Log(logging.Error, "Error closing previous server directory: %s", err)
	}
	return nil
}
