package servers

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// ResizeVpsDisk expands the existing qcow2 disk to the requested total size.
// The guest filesystem must be expanded separately inside the guest OS.
func (p *Server) ResizeVpsDisk(sizeGiB uint64) (sizeBytes uint64, resultErr error) {
	if p.Type.Type != "hypervm" {
		return 0, errors.New("disk expansion is only available for HyperVM")
	}
	if _, err := vpsDiskTarget(0, sizeGiB); err != nil {
		return 0, err
	}
	if _, err := exec.LookPath("qemu-img"); err != nil {
		return 0, fmt.Errorf("qemu-img is required on the VPS node: %w", err)
	}
	p.maintenanceMu.Lock()
	if p.vpsResizing.Load() || p.backingUp.Load() || p.restoring.Load() || p.runningTasks > 0 || p.RunningEnvironment.IsInstalling() {
		p.maintenanceMu.Unlock()
		return 0, errors.New("another server operation is in progress")
	}
	p.vpsResizing.Store(true)
	p.maintenanceMu.Unlock()

	locked := false
	wasRunning := false
	stopped := false
	safeToRestart := true
	defer func() {
		if locked {
			p.isUnsafeRunning.Unlock()
		}
		if wasRunning && stopped && !safeToRestart {
			resultErr = fmt.Errorf("%v; VPS was left stopped for safety", resultErr)
		} else if wasRunning && stopped {
			if err := p.start(true); err != nil {
				if resultErr != nil {
					resultErr = fmt.Errorf("%v; VPS restart failed: %w", resultErr, err)
				} else {
					resultErr = fmt.Errorf("disk expanded to %d bytes, but VPS restart failed: %w", sizeBytes, err)
				}
			}
		}
		p.vpsResizing.Store(false)
	}()

	var err error
	wasRunning, err = p.IsRunning()
	if err != nil {
		return 0, fmt.Errorf("check VPS status: %w", err)
	}
	if wasRunning {
		p.SkipAutoRestart()
		if err := p.Stop(); err != nil {
			p.skipAutoRestart.Store(false)
			return 0, fmt.Errorf("stop VPS: %w", err)
		}
	}
	deadline := time.Now().Add(2 * time.Minute)
	for {
		running, err := p.IsRunning()
		if err != nil {
			return 0, fmt.Errorf("check VPS status: %w", err)
		}
		if !running && p.isUnsafeRunning.TryLock() {
			locked = true
			stopped = true
			break
		}
		if !wasRunning {
			return 0, errors.New("VPS is starting or another operation is in progress")
		}
		if time.Now().After(deadline) {
			return 0, errors.New("VPS did not shut down within two minutes; disk was not changed")
		}
		time.Sleep(250 * time.Millisecond)
	}

	disk, ok := p.Variables["disk_file"]
	if !ok {
		return 0, errors.New("VPS disk file is not configured")
	}
	name, ok := disk.Value.(string)
	if !ok || name == "" {
		return 0, errors.New("VPS disk file is not configured")
	}
	sizeVariable, ok := p.Variables["disk_size"]
	if !ok || sizeVariable.Type.Type != "integer" {
		return 0, errors.New("VPS disk size setting is not configured")
	}
	file, err := p.GetFileServer().OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return 0, fmt.Errorf("open VPS disk: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return 0, fmt.Errorf("inspect VPS disk: %w", err)
	}
	if !info.Mode().IsRegular() {
		return 0, errors.New("VPS disk must be a regular file")
	}
	if err := validateVpsDiskHeader(file); err != nil {
		return 0, err
	}
	output, err := qemuDiskCommand(file, "info", "--output=json", "-f", "qcow2", "/proc/self/fd/3")
	if err != nil {
		return 0, err
	}
	var image vpsDiskInfo
	if err := json.Unmarshal(output, &image); err != nil || image.VirtualSize == 0 {
		return 0, errors.New("could not read the qcow2 virtual size")
	}
	if image.BackingFilename != "" || image.FormatSpecific.Data.DataFile != "" {
		return 0, errors.New("qcow2 disks with backing files or external data files are not supported")
	}
	sizeBytes, err = vpsDiskTarget(image.VirtualSize, sizeGiB)
	if err != nil {
		return 0, err
	}
	if _, err := qemuDiskCommand(file, "resize", "-f", "qcow2", "/proc/self/fd/3", strconv.FormatUint(sizeBytes, 10)); err != nil {
		safeToRestart = false
		return 0, fmt.Errorf("disk resize failed; the disk may have changed, inspect it before retrying: %w", err)
	}
	p.maintenanceMu.Lock()
	err = p.editData(map[string]interface{}{"disk_size": sizeGiB}, true)
	p.maintenanceMu.Unlock()
	if err != nil {
		return sizeBytes, fmt.Errorf("disk expanded to %d bytes, but saving the new size failed: %w", sizeBytes, err)
	}
	return sizeBytes, nil
}
