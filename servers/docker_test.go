package servers

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/strslice"
	"github.com/pufferpanel/pufferpanel/v3"
)

func TestExecutionCommandPreservesImageEntrypoint(t *testing.T) {
	config := container.Config{Entrypoint: strslice.StrSlice{"/usr/local/bin/docker-entrypoint.sh"}}
	command := strslice.StrSlice{"mariadbd", "--console"}

	applyExecutionCommand(&config, command)

	if len(config.Entrypoint) != 1 || config.Entrypoint[0] != "/usr/local/bin/docker-entrypoint.sh" {
		t.Fatalf("image entrypoint was changed: %+v", config.Entrypoint)
	}
	if len(config.Cmd) != 2 || config.Cmd[0] != "mariadbd" || config.Cmd[1] != "--console" {
		t.Fatalf("execution command was not assigned as Cmd: %+v", config.Cmd)
	}
}

func TestVpsLANExecution(t *testing.T) {
	steps := []pufferpanel.ConditionalMetadataType{{
		MetadataType: pufferpanel.MetadataType{Type: "writefile", Metadata: map[string]interface{}{
			"target": "start.sh", "text": "before\n" + vpsNatNetwork + "\nafter",
		}},
	}}
	updated, err := vpsLANExecution(steps)
	if err != nil {
		t.Fatal(err)
	}
	script := updated[0].Metadata["text"].(string)
	if !strings.Contains(script, "-netdev tap,id=n0,fd=3") || strings.Contains(script, "-netdev \"user") {
		t.Fatalf("unexpected LAN script: %s", script)
	}
	if steps[0].Metadata["text"] != "before\n"+vpsNatNetwork+"\nafter" {
		t.Fatal("saved definition was modified")
	}
	steps[0].Metadata["text"] = "custom script"
	if _, err := vpsLANExecution(steps); err == nil {
		t.Fatal("expected an unsupported script to fail")
	}
}

func TestVpsNetworkIdentity(t *testing.T) {
	tap, mac := vpsNetworkIdentity("server-a")
	again, sameMAC := vpsNetworkIdentity("server-a")
	other, otherMAC := vpsNetworkIdentity("server-b")
	if tap != again || mac != sameMAC || tap == other || mac == otherMAC || !strings.HasPrefix(mac, "02:") {
		t.Fatalf("unexpected network identities: %s %s; %s %s", tap, mac, other, otherMAC)
	}
}

func TestVpsSelectsWiredInterface(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("shell unavailable")
	}
	net := t.TempDir()
	addInterface := func(name string, wireless bool) {
		t.Helper()
		base := filepath.Join(net, name)
		if err := os.MkdirAll(filepath.Join(base, "device"), 0755); err != nil {
			t.Fatal(err)
		}
		if wireless {
			if err := os.Mkdir(filepath.Join(base, "wireless"), 0755); err != nil {
				t.Fatal(err)
			}
		}
		for key, value := range map[string]string{"type": "1", "carrier": "1"} {
			if err := os.WriteFile(filepath.Join(base, key), []byte(value), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	addInterface("wlan0", true)
	addInterface("eth0", false)
	prefix, _, ok := strings.Cut(vpsNetworkCreate, "if [ -e \"/sys/class/net/$TAP_NAME\" ]; then")
	if !ok {
		t.Fatal("interface-selection boundary not found")
	}
	prefix = strings.ReplaceAll(prefix, "/sys/class/net", `"$TEST_NET"`)
	script := `if command -v cygpath >/dev/null 2>&1; then TEST_NET="$(cygpath -u "$TEST_NET")"; fi
	ip() { printf 'default via 192.0.2.1 dev %s\n' "$MOCK_DEFAULT"; }
	` + prefix + `printf '%s' "$iface"`
	run := func(explicit, route string) (string, error) {
		cmd := exec.Command(sh, "-c", script)
		cmd.Env = append(os.Environ(), "TEST_NET="+net, "LAN_INTERFACE="+explicit, "MOCK_DEFAULT="+route)
		output, err := cmd.CombinedOutput()
		return string(output), err
	}
	if got, err := run("", "wlan0"); err != nil || got != "eth0" {
		t.Fatalf("Wi-Fi route should select Ethernet: %q, %v", got, err)
	}
	if got, err := run("wlan0", "wlan0"); err == nil {
		t.Fatalf("Wi-Fi must be rejected: %q", got)
	}
	addInterface("eth1", false)
	if got, err := run("", "wlan0"); err == nil || !strings.Contains(got, "Multiple active Ethernet") {
		t.Fatalf("ambiguous Ethernet selection must fail: %q, %v", got, err)
	}
	if got, err := run("", "eth1"); err != nil || got != "eth1" {
		t.Fatalf("wired default route should be preferred: %q, %v", got, err)
	}
}
