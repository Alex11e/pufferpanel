//go:build !linux

package servers

import (
	"strings"
	"testing"
)

func TestTTYUnsupportedPlatform(t *testing.T) {
	for _, disableUnshare := range []bool{false, true} {
		environment := &tty{DisableUnshare: disableUnshare}
		cmd, err := environment.createCmd(t.TempDir(), "", "echo test")
		if cmd != nil || err == nil || !strings.Contains(err.Error(), "requires Linux") {
			t.Fatalf("DisableUnshare=%t: got command %v and error %v", disableUnshare, cmd, err)
		}
	}
}
