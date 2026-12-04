package servers

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/docker/client"
	"github.com/pufferpanel/pufferpanel/v3"
	"github.com/pufferpanel/pufferpanel/v3/config"
)

const vpsNatNetwork = `if on "${USE_VIRTIO_NET:-0}"; then
  args+=(-device virtio-net-pci,netdev=n0 -netdev "user,id=n0${FORWARD_PORTS:+,$FORWARD_PORTS}")
else
  args+=(-net nic -net "user${FORWARD_PORTS:+,$FORWARD_PORTS}")
fi`

const vpsLanNetwork = `exec 3<>/dev/vps-net || fail "Could not open the VPS LAN interface"
[ -n "${VPS_LAN_MAC:-}" ] || fail "VPS LAN MAC address is missing"
if on "${USE_VIRTIO_NET:-0}"; then
  args+=(-device "virtio-net-pci,netdev=n0,mac=$VPS_LAN_MAC")
else
  args+=(-device "e1000,netdev=n0,mac=$VPS_LAN_MAC")
fi
args+=(-netdev tap,id=n0,fd=3)`

// vpsLANExecution updates the saved built-in script without changing the saved definition.
func vpsLANExecution(steps []pufferpanel.ConditionalMetadataType) ([]pufferpanel.ConditionalMetadataType, error) {
	result := append([]pufferpanel.ConditionalMetadataType(nil), steps...)
	found := false
	for i, step := range result {
		if step.Type != "writefile" || step.Metadata["target"] != "start.sh" {
			continue
		}
		text, ok := step.Metadata["text"].(string)
		if !ok || strings.Count(text, vpsNatNetwork) != 1 {
			return nil, fmt.Errorf("unsupported HyperVM start script; cannot safely configure LAN networking")
		}
		metadata := make(map[string]interface{}, len(step.Metadata))
		for key, value := range step.Metadata {
			metadata[key] = value
		}
		metadata["text"] = strings.Replace(text, vpsNatNetwork, vpsLanNetwork, 1)
		result[i].Metadata = metadata
		found = true
	}
	if !found {
		return nil, fmt.Errorf("HyperVM start script not found; cannot configure LAN networking")
	}
	return result, nil
}

func vpsNetworkIdentity(id string) (string, string) {
	sum := sha256.Sum256([]byte(id))
	return fmt.Sprintf("pv%x", sum[:6]), fmt.Sprintf("02:%02x:%02x:%02x:%02x:%02x", sum[6], sum[7], sum[8], sum[9], sum[10])
}

const vpsNetworkCreate = `
set -eu
is_wired_ethernet() {
  path="/sys/class/net/$1"
  [ -d "$path/device" ] &&
    [ ! -e "$path/wireless" ] &&
    [ ! -e "$path/phy80211" ] &&
    [ "$(cat "$path/type" 2>/dev/null)" = "1" ] &&
    [ "$(cat "$path/carrier" 2>/dev/null)" = "1" ]
}
iface="$LAN_INTERFACE"
if [ -z "$iface" ]; then
  default_iface="$(ip -o -4 route show default | awk 'NR == 1 { for (i=1; i<=NF; i++) if ($i == "dev") { print $(i+1); exit } }')"
  if [ -n "$default_iface" ] && is_wired_ethernet "$default_iface"; then
    iface="$default_iface"
  else
    for path in /sys/class/net/*; do
      candidate="${path##*/}"
      if is_wired_ethernet "$candidate"; then
        [ -z "$iface" ] || { echo "Multiple active Ethernet interfaces; set VPS_LAN_INTERFACE" >&2; exit 1; }
        iface="$candidate"
      fi
    done
  fi
fi
[ -n "$iface" ] || { echo "No active wired Ethernet interface found" >&2; exit 1; }
is_wired_ethernet "$iface" || { echo "LAN interface is not an active wired Ethernet interface: $iface" >&2; exit 1; }
if [ -e "/sys/class/net/$TAP_NAME" ]; then
  [ "$(cat "/sys/class/net/$TAP_NAME/ifalias")" = "$TAP_ALIAS" ] || { echo "LAN interface name already in use" >&2; exit 1; }
  ip link delete "$TAP_NAME"
fi
ip link add link "$iface" name "$TAP_NAME" type macvtap mode bridge
trap 'ip link delete "$TAP_NAME" 2>/dev/null || true' EXIT
ip link set dev "$TAP_NAME" alias "$TAP_ALIAS"
ip link set dev "$TAP_NAME" address "$TAP_MAC"
ip link set dev "$TAP_NAME" up
index="$(cat "/sys/class/net/$TAP_NAME/ifindex")"
for i in 1 2 3 4 5; do
  [ -c "/hostdev/tap$index" ] && break
  sleep 1
done
[ -c "/hostdev/tap$index" ] || { echo "Host macvtap device was not created by udev" >&2; exit 1; }
chown "$DEVICE_UID:$DEVICE_GID" "/hostdev/tap$index"
printf '%s\n' "$index"
trap - EXIT
`

const vpsNetworkDelete = `
set -eu
if [ -e "/sys/class/net/$TAP_NAME" ]; then
  [ "$(cat "/sys/class/net/$TAP_NAME/ifalias")" = "$TAP_ALIAS" ] || { echo "LAN interface belongs to another process" >&2; exit 1; }
  ip link delete "$TAP_NAME"
fi
`

func runVpsNetworkHelper(dockerClient *client.Client, script string, env []string) (outputText string, returnErr error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := &container.Config{
		Image: "pufferpanel-custom:latest", Entrypoint: strslice.StrSlice{"/bin/sh", "-c"},
		Cmd: strslice.StrSlice{script}, Env: env, Tty: true, AttachStdout: true, AttachStderr: true,
	}
	host := &container.HostConfig{
		NetworkMode: "host", CapDrop: strslice.StrSlice{"ALL"}, CapAdd: strslice.StrSlice{"NET_ADMIN", "CHOWN"},
		Binds: []string{"/dev:/hostdev"},
	}
	created, err := dockerClient.ContainerCreate(ctx, cfg, host, &network.NetworkingConfig{}, nil, "")
	if err != nil {
		return "", fmt.Errorf("create VPS network helper: %w", err)
	}
	defer func() {
		if err := dockerClient.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: true}); err != nil {
			if returnErr != nil {
				returnErr = fmt.Errorf("%v; remove VPS network helper: %w", returnErr, err)
			} else {
				returnErr = fmt.Errorf("remove VPS network helper: %w", err)
			}
		}
	}()
	attached, err := dockerClient.ContainerAttach(ctx, created.ID, container.AttachOptions{Stdout: true, Stderr: true, Stream: true})
	if err != nil {
		return "", fmt.Errorf("attach VPS network helper: %w", err)
	}
	defer attached.Close()
	if err := dockerClient.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		return "", fmt.Errorf("start VPS network helper: %w", err)
	}
	type readResult struct {
		output []byte
		err    error
	}
	readDone := make(chan readResult, 1)
	go func() {
		output, err := io.ReadAll(io.LimitReader(attached.Reader, 8192))
		readDone <- readResult{output, err}
	}()
	var output []byte
	select {
	case read := <-readDone:
		if read.err != nil {
			return "", fmt.Errorf("read VPS network helper output: %w", read.err)
		}
		output = read.output
	case <-ctx.Done():
		attached.Close()
		return "", fmt.Errorf("VPS network helper timed out: %w", ctx.Err())
	}
	wait, failures := dockerClient.ContainerWait(ctx, created.ID, container.WaitConditionNotRunning)
	select {
	case result := <-wait:
		if result.Error != nil {
			return "", fmt.Errorf("VPS network helper failed: %s (%s)", strings.TrimSpace(string(output)), result.Error.Message)
		}
		if result.StatusCode != 0 {
			return "", fmt.Errorf("VPS network helper failed: %s", strings.TrimSpace(string(output)))
		}
	case err := <-failures:
		if err == nil {
			return "", fmt.Errorf("VPS network helper returned no wait result")
		}
		return "", fmt.Errorf("wait for VPS network helper: %w", err)
	case <-ctx.Done():
		return "", fmt.Errorf("VPS network helper timed out: %w", ctx.Err())
	}
	return strings.TrimSpace(string(output)), nil
}

func createVpsNetwork(dockerClient *client.Client, id string, uid, gid int) (string, string, string, error) {
	tap, mac := vpsNetworkIdentity(id)
	alias := "pufferpanel-vps:" + id
	env := []string{"LAN_INTERFACE=" + config.VpsLanInterface.Value(), "TAP_NAME=" + tap, "TAP_ALIAS=" + alias, "TAP_MAC=" + mac,
		fmt.Sprintf("DEVICE_UID=%d", uid), fmt.Sprintf("DEVICE_GID=%d", gid)}
	index, err := runVpsNetworkHelper(dockerClient, vpsNetworkCreate, env)
	if err != nil {
		return "", "", "", err
	}
	n, err := strconv.Atoi(index)
	if err != nil || n <= 0 {
		cleanupErr := deleteVpsNetwork(dockerClient, id)
		if cleanupErr != nil {
			return "", "", "", fmt.Errorf("invalid macvtap device index %q; cleanup failed: %w", index, cleanupErr)
		}
		return "", "", "", fmt.Errorf("invalid macvtap device index %q", index)
	}
	return tap, mac, fmt.Sprintf("/dev/tap%d", n), nil
}

func deleteVpsNetwork(dockerClient *client.Client, id string) error {
	tap, _ := vpsNetworkIdentity(id)
	_, err := runVpsNetworkHelper(dockerClient, vpsNetworkDelete, []string{"TAP_NAME=" + tap, "TAP_ALIAS=pufferpanel-vps:" + id})
	return err
}
