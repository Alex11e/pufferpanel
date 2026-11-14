package servers

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/pufferpanel/pufferpanel/v3"
	"github.com/pufferpanel/pufferpanel/v3/config"
	"github.com/pufferpanel/pufferpanel/v3/logging"
	"github.com/pufferpanel/pufferpanel/v3/utils"
	"github.com/shirou/gopsutil/process"
	"github.com/spf13/cast"
)

type tty struct {
	mainProcess  *exec.Cmd
	processLock  sync.RWMutex
	tempDir      string
	statLocker   sync.Mutex
	lastStats    *pufferpanel.ServerStats
	lastStatTime time.Time
	//disableStdin        bool
	disableSpecialStats bool

	DisableUnshare bool     `json:"disableUnshare"`
	Mounts         []string `json:"mounts"`
}

func CreateTTYEnvironment() pufferpanel.EnvironmentImpl {
	return &tty{}
}

func (t *tty) ExecuteAsyncImpl(environment *pufferpanel.Environment, steps pufferpanel.ExecutionData) (err error) {
	server := environment.Server
	command, err := ttyCommand(steps.Command)
	if err != nil {
		return err
	}
	pr, err := t.createCmd(server.GetFileServer().Prefix(), steps.WorkingDirectory, command)
	if err != nil {
		return err
	}

	var envVars = make(map[string]string)

	for _, v := range os.Environ() {
		key, value, valid := strings.Cut(v, "=")
		if !valid {
			continue
		}
		if strings.HasPrefix(key, "PUFFER_") {
			continue
		}
		envVars[key] = value
	}
	envVars["HOME"] = server.GetFileServer().Prefix()
	envVars["TERM"] = "xterm-256color"
	for k, v := range steps.Environment {
		envVars[k] = v
	}
	envVars["PUFFERPANEL_SERVER_COMMAND"] = command

	for k, v := range envVars {
		pr.Env = append(pr.Env, fmt.Sprintf("%s=%s", k, v))
	}

	environment.DisplayToConsole(true, "Starting process: %s", steps.Command)
	environment.Log(logging.Info, "Starting process in directory [%s]: %s", pr.Dir, strings.Replace(strings.Join(pr.Args, " "), "${PUFFERPANEL_SERVER_COMMAND}", steps.Command, 1))

	processTty, err := pty.Start(pr)
	if err != nil {
		t.cleanupTempDir()
		return err
	}
	t.statLocker.Lock()
	t.disableSpecialStats = steps.DisableStats
	t.lastStats = nil
	t.lastStatTime = time.Time{}
	t.processLock.Lock()
	t.mainProcess = pr
	t.processLock.Unlock()
	t.statLocker.Unlock()

	_ = environment.StatusTracker.WriteMessage(pufferpanel.Transmission{
		Message: pufferpanel.ServerRunning{
			Running:    true,
			Installing: environment.IsInstalling(),
		},
		Type: pufferpanel.MessageTypeStatus,
	})

	//if !t.disableStdin {
	//	environment.CreateConsoleStdinProxy(steps.StdInConfig, processTty)
	//}
	environment.CreateConsoleStdinProxy(steps.StdInConfig, processTty)

	environment.Console.Start()

	outputDone := make(chan struct{})
	go func(proxy io.Writer) {
		defer close(outputDone)
		if _, copyErr := io.Copy(proxy, processTty); copyErr != nil && !errors.Is(copyErr, syscall.EIO) && !errors.Is(copyErr, os.ErrClosed) {
			environment.Log(logging.Error, "Error reading process output: %s", copyErr)
		}
	}(environment.Wrapper)

	go t.handleClose(environment, pr, processTty, outputDone, steps.Callback)
	return
}

func (t *tty) KillImpl(*pufferpanel.Environment) error {
	pr := t.getMainProcess()
	if pr == nil || pr.Process == nil {
		return nil
	}
	err := pr.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func (t *tty) GetStatsImpl(environment *pufferpanel.Environment) (*pufferpanel.ServerStats, error) {
	running, err := environment.IsRunning()
	if err != nil {
		return nil, err
	}
	if !running {
		stats := &pufferpanel.ServerStats{
			Cpu:    0,
			Memory: 0,
		}

		if environment.Server.Get().Stats.Type == "jcmd" {
			stats.Jvm = &utils.JvmStats{}
		}

		return stats, nil
	}

	t.statLocker.Lock()
	defer t.statLocker.Unlock()

	//only fetch stats once every 5 seconds, to avoid excessive spam
	if t.lastStatTime.Add(5 * time.Second).After(time.Now()) {
		return t.lastStats, nil
	}

	command := t.getMainProcess()
	if command == nil {
		return nil, errors.New("process exited while collecting statistics")
	}
	pr, err := process.NewProcess(int32(command.Process.Pid))
	if err != nil {
		return nil, err
	}

	memMap, err := pr.MemoryInfo()
	if err != nil {
		return nil, err
	}
	cpu, err := pr.Percent(time.Second * 1)
	if err != nil {
		return nil, err
	}

	stats := &pufferpanel.ServerStats{
		Cpu:    cpu,
		Memory: cast.ToFloat64(memMap.RSS),
	}

	if !t.disableSpecialStats && environment.Server.Get().Stats.Type == "jcmd" {
		var socket *net.UnixConn
		socket, err = t.initiateJCMD(command.Process)
		if err != nil {
			environment.Log(logging.Error, "Could not connect to Java attach API: %s", err)
		} else if socket != nil {
			defer utils.Close(socket)
			if err = socket.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
				logging.Error.Printf("unable to set Java attach timeout: %v", err)
			}
			for _, s := range jcmdCommand {
				if err != nil {
					break
				}
				_, err = socket.Write([]byte(s))
				if err != nil {
					logging.Error.Printf("unable to send command to Java process: %v", err)
					break
				}
			}
			//only continue parsing if no errors sending command
			if err == nil {
				var jcmdData []byte
				jcmdData, err = io.ReadAll(socket)
				if err != nil {
					logging.Error.Printf("Could not get result of JCMD: %s", err.Error())
				}

				if err == nil {
					stats.Jvm = utils.ParseJCMDResponse(jcmdData)
				}
			}
		}
		if stats.Jvm == nil {
			stats.Jvm = &utils.JvmStats{}
		}
	}

	t.lastStats = stats
	t.lastStatTime = time.Now()

	return stats, nil
}

func (t *tty) SendCodeImpl(_ *pufferpanel.Environment, code int) error {
	pr := t.getMainProcess()
	if pr == nil || pr.Process == nil {
		return nil
	}
	err := pr.Process.Signal(syscall.Signal(code))
	if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func (t *tty) GetUidImpl(*pufferpanel.Environment) int {
	return -1
}

func (t *tty) GetGidImpl(*pufferpanel.Environment) int {
	return -1
}

func (t *tty) getMainProcess() *exec.Cmd {
	t.processLock.RLock()
	defer t.processLock.RUnlock()
	return t.mainProcess
}

func (t *tty) IsRunningImpl(*pufferpanel.Environment) (bool, error) {
	pr := t.getMainProcess()
	return pr != nil && pr.Process != nil, nil
}

func (t *tty) handleClose(environment *pufferpanel.Environment, pr *exec.Cmd, processTty *os.File, outputDone <-chan struct{}, callback func(exitCode int)) {
	defer utils.Close(processTty)
	err := pr.Wait()

	select {
	case <-outputDone:
	case <-time.After(2 * time.Second):
		environment.Log(logging.Error, "Timed out waiting for process output to finish")
		_ = processTty.Close()
	}

	_ = environment.Console.Close()

	var exitCode int
	if pr.ProcessState == nil || err != nil {
		var psErr *exec.ExitError
		if errors.As(err, &psErr) {
			exitCode = psErr.ExitCode()
		} else {
			exitCode = 1
		}
	} else {
		exitCode = pr.ProcessState.ExitCode()
	}
	environment.LastExitCode = exitCode

	if err != nil {
		environment.Log(logging.Error, "Error waiting on process: %s\n", err)
	}

	if pr.ProcessState != nil {
		environment.Log(logging.Debug, "%s\n", pr.ProcessState.String())
	}

	if pr.Process != nil {
		_ = pr.Process.Release()
	}

	t.statLocker.Lock()
	t.lastStats = nil
	t.lastStatTime = time.Time{}
	t.disableSpecialStats = false
	t.statLocker.Unlock()

	t.cleanupTempDir()

	t.processLock.Lock()
	if t.mainProcess == pr {
		t.mainProcess = nil
	}
	t.processLock.Unlock()

	_ = environment.StatusTracker.WriteMessage(pufferpanel.Transmission{
		Message: pufferpanel.ServerRunning{
			Running:    false,
			Installing: environment.IsInstalling(),
		},
		Type: pufferpanel.MessageTypeStatus,
	})

	//t.disableStdin = false
	environment.Wait.Unlock()

	if callback != nil {
		callback(exitCode)
	}
}

func (t *tty) cleanupTempDir() {
	if t.tempDir == "" {
		return
	}
	if err := os.RemoveAll(t.tempDir); err != nil {
		logging.Error.Printf("Failed to delete temporary workspace %s: %s", t.tempDir, err)
	}
	t.tempDir = ""
}

func activateAttachAPI(proc *os.Process) error {
	pid := proc.Pid
	// It's not, lets do a quick ceremony of touching a file and
	// sending SIGQUIT to activate this feature
	attachpath := attachPath(pid)
	marker, err := os.OpenFile(attachpath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0660)
	if err != nil {
		return fmt.Errorf("could not touch file to activate attach api: %w", err)
	}
	defer func() {
		if err := os.Remove(attachpath); err != nil && !os.IsNotExist(err) {
			logging.Error.Printf("Could not remove Java attach marker %s: %v", attachpath, err)
		}
	}()
	if err := marker.Close(); err != nil {
		return fmt.Errorf("could not close Java attach marker: %w", err)
	}

	if err := proc.Signal(syscall.SIGQUIT); err != nil {
		return fmt.Errorf("could not send signal 3 to activate attach API: %w", err)
	}

	// Check if the UNIX socket is active
	sock := socketPath(pid)
	for i := 1; i < 10; i++ {
		if _, err = os.Stat(sock); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}

		// exponential backoff
		time.Sleep(time.Duration(1<<uint(i)) * time.Millisecond)
	}

	//if we got here, then the file wasn't available or otherwise not good anymore
	return fmt.Errorf("Java attach socket did not appear: %w", err)
}

func attachPath(pid int) string {
	return fmt.Sprintf("/proc/%v/cwd/.attach_pid%v", pid, pid)
}

func socketPath(pid int) string {
	return fmt.Sprintf("/proc/%v/root/tmp/.java_pid%v", pid, pid)
}

func (t *tty) initiateJCMD(proc *os.Process) (*net.UnixConn, error) {
	sock := socketPath(proc.Pid)

	// Check if the UNIX socket is active
	if _, err := os.Stat(sock); err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		if err = activateAttachAPI(proc); err != nil {
			return nil, err
		}
	}

	addr, err := net.ResolveUnixAddr("unix", sock)
	if err != nil {
		return nil, err // can't happen (on linux)
	}

	return net.DialUnix("unix", nil, addr)
}

var cmdList = []string{
	"mount --make-rprivate --make-rslave --bind . .",
	"mkdir -p dev bin usr lib etc tmp proc",
	"mount -t tmpfs -o size=50m tmpfs tmp",
	"mount --bind /bin bin",
	"mount --bind /lib lib",
	"mount --rbind /usr usr",
	"mount --rbind /etc etc",
	"mount --rbind /dev dev",
	"mount --rbind /proc proc",
}

const Shell = "bash"

func (t *tty) createCmd(rootDir, workDir, command string) (pr *exec.Cmd, err error) {
	if workDir == "" {
		workDir = rootDir
	} else {
		workDir = filepath.Join(rootDir, workDir)
	}

	if t.DisableUnshare || config.SecurityDisableUnshare.Value() {
		pr = exec.Command(Shell, "-c", command)
		pr.SysProcAttr = &syscall.SysProcAttr{Setctty: true, Setsid: true}
		pr.Dir = workDir
		return
	}

	rootDirMount := removeRoot(rootDir)
	binaryFolderMount := removeRoot(config.BinariesFolder.Value())
	cacheFolderMount := removeRoot(config.CacheFolder.Value())

	mountFolders := []string{rootDirMount, binaryFolderMount, cacheFolderMount}
	for _, v := range t.Mounts {
		mountFolders = append(mountFolders, removeRoot(v))
	}
	for i := range mountFolders {
		mountFolders[i] = quoteShellArgument(mountFolders[i])
	}

	unshareArgs := make([]string, len(cmdList))
	copy(unshareArgs, cmdList)

	if runtime.GOARCH == "amd64" {
		unshareArgs = append(unshareArgs,
			"mkdir -p lib64",
			"mount --bind /lib64 lib64",
		)
	}

	var lstat os.FileInfo
	lstat, err = os.Lstat("/etc/resolv.conf")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
	if err == nil && lstat.Mode()&os.ModeSymlink != 0 {
		var absPath string
		absPath, err = filepath.EvalSymlinks("/etc/resolv.conf")
		if err != nil {
			return
		}
		localPath := removeRoot(absPath)
		dir := removeRoot(filepath.Dir(absPath))
		unshareArgs = append(unshareArgs,
			fmt.Sprintf("mkdir -p -- %s", quoteShellArgument(dir)),
			fmt.Sprintf("touch -- %s", quoteShellArgument(localPath)),
			fmt.Sprintf("mount --rbind -- %s %s", quoteShellArgument(absPath), quoteShellArgument(localPath)),
		)
	}

	unshareArgs = append(unshareArgs,
		fmt.Sprintf("mkdir -p -- %s", strings.Join(mountFolders, " ")),
		fmt.Sprintf("mount --bind -- %s %s", quoteShellArgument(rootDir), quoteShellArgument(rootDirMount)),
		fmt.Sprintf("mount --bind -o ro -- %s %s", quoteShellArgument(config.BinariesFolder.Value()), quoteShellArgument(binaryFolderMount)),
		//fmt.Sprintf("mount --bind -o ro %s %s", config.CacheFolder.Value(), cacheFolderMount),
	)

	for _, v := range t.Mounts {
		unshareArgs = append(unshareArgs, fmt.Sprintf("mount --bind -- %s %s", quoteShellArgument(v), quoteShellArgument(removeRoot(v))))
	}

	unshareArgs = append(unshareArgs,
		//move cwd to bind mounted instace of .
		"cd .",
		"mkdir -p old-root",
		//make . the root for everything in the current namespace
		"pivot_root . old-root",
		//make the old root unaccessible by unmounting it
		//needs to be lazy because the old root is considered busy as it's still the root outside the namespace
		"umount -l /old-root",
		"rm -r /old-root",
		fmt.Sprintf("unshare -U -w %s --map-user=%d --map-group=%d %s -c \"$PUFFERPANEL_SERVER_COMMAND\"", quoteShellArgument(workDir), os.Getuid(), os.Getgid(), Shell))

	pr = exec.Command(Shell, "-c", strings.Join(unshareArgs, " && "))
	pr.Dir, err = os.MkdirTemp("", "unshare-pp-")
	if err != nil {
		return
	}
	t.tempDir = pr.Dir
	pr.SysProcAttr = &syscall.SysProcAttr{
		Setctty: true,
		Setsid:  true,
		Unshareflags: syscall.CLONE_NEWUSER |
			syscall.CLONE_NEWNS |
			syscall.CLONE_FILES |
			syscall.CLONE_NEWCGROUP |
			syscall.CLONE_NEWIPC |
			syscall.CLONE_NEWUTS,
		Credential: &syscall.Credential{Uid: 0, Gid: 0, NoSetGroups: true},
		UidMappings: []syscall.SysProcIDMap{
			{
				ContainerID: 0,
				HostID:      os.Getuid(),
				Size:        1,
			},
		},
		GidMappings: []syscall.SysProcIDMap{
			{
				ContainerID: 0,
				HostID:      os.Getgid(),
				Size:        1,
			},
		},
	}
	return
}

func removeRoot(path string) string {
	return strings.TrimPrefix(path, "/")
}

func quoteShellArgument(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func ttyCommand(command string) (string, error) {
	executable, args := utils.SplitArguments(command)
	if executable == "" {
		return "", errors.New("process command is empty")
	}
	quoted := make([]string, 0, len(args)+1)
	quoted = append(quoted, quoteShellArgument(executable))
	for _, arg := range args {
		quoted = append(quoted, quoteShellArgument(arg))
	}
	return strings.Join(quoted, " "), nil
}

var jcmdCommand = []string{"1", "\x00", "jcmd", "\x00", "GC.heap_info", "\x00", "\x00", "\x00"}
