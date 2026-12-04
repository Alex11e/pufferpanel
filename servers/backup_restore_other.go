//go:build !linux

package servers

import "errors"

func (p *Server) restoreBackupAtomically(string) error {
	return errors.New("safe backup restore requires Linux")
}
