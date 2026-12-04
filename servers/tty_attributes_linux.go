//go:build linux

package servers

import (
	"os"
	"syscall"
)

func ttyProcessAttributes(unshare bool) *syscall.SysProcAttr {
	attributes := &syscall.SysProcAttr{Setctty: true, Setsid: true}
	if unshare {
		attributes.Unshareflags = syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS |
			syscall.CLONE_FILES | syscall.CLONE_NEWCGROUP | syscall.CLONE_NEWIPC | syscall.CLONE_NEWUTS
		attributes.Credential = &syscall.Credential{Uid: 0, Gid: 0, NoSetGroups: true}
		attributes.UidMappings = []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}}
		attributes.GidMappings = []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}}
	}
	return attributes
}
