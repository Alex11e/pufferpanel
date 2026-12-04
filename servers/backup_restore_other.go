//go:build !linux

package servers

import (
	"errors"

	"github.com/pufferpanel/pufferpanel/v3/files"
)

func (p *Server) restoreBackupAtomically(files.FileServer, string) error {
	return errors.New("safe backup restore requires Linux")
}
