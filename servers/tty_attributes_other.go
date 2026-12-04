//go:build !linux

package servers

import "syscall"

func ttyProcessAttributes(_ bool) *syscall.SysProcAttr {
	return nil
}
