package servers

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/pufferpanel/pufferpanel/v3"
	"github.com/pufferpanel/pufferpanel/v3/config"
	"github.com/pufferpanel/pufferpanel/v3/files"
	"github.com/pufferpanel/pufferpanel/v3/logging"
)

var (
	allServers = make([]*Server, 0)
)

func LoadFromFolder() {
	programFiles, err := files.ServerFS.ReadDir("")
	if err != nil {
		logging.Error.Fatalf("Error reading from server data folder: %s", err)
	}
	var program *Server
	for _, element := range programFiles {
		if element.IsDir() || !strings.HasSuffix(element.Name(), ".json") {
			continue
		}
		logging.Info.Printf("Attempting to load %s\n", element.Name())
		id := strings.TrimSuffix(element.Name(), filepath.Ext(element.Name()))
		program, err = Load(id)
		if err != nil {
			logging.Error.Printf("Error loading server details from json (%s): %s", element.Name(), err)
			continue
		}

		logging.Info.Printf("Loaded server %s", program.Id())
		allServers = append(allServers, program)
	}
}

func GetAll() []*Server {
	return allServers
}

func Load(id string) (program *Server, err error) {
	var data []byte
	data, err = files.ServerFS.ReadFile(id + ".json")
	if len(data) == 0 || err != nil {
		return
	}
	program, err = LoadFromData(id, data)
	return
}

func LoadFromData(id string, source []byte) (*Server, error) {
	data := CreateProgram()

	//HACK: Because golang thinks environment and Environment in the json are the same, we have to manually clean the
	//invalid record up....
	rawMap := make(map[string]interface{})
	err := json.Unmarshal(source, &rawMap)
	if err != nil {
		return nil, err
	}

	delete(rawMap, "Environment")
	source, err = json.Marshal(rawMap)
	if err != nil {
		return nil, err
	}

	err = json.Unmarshal(source, &data)
	if err != nil {
		return nil, err
	}

	data.Identifier = id
	if err = migrateLegacyServerDirectory(data); err != nil {
		return nil, err
	}

	environmentType := data.Environment.Type

	if environmentType == "standard" || environmentType == "tty" {
		data.Environment.Type = "host"

		err = data.Save()
		if err != nil {
			return nil, err
		}
	}

	data.RunningEnvironment, err = CreateEnvironment(environmentType, config.ServersFolder.Value(), config.BackupsFolder.Value(), data)
	if err != nil {
		return nil, err
	}

	data.Scheduler, _ = LoadScheduler(data.Id())
	if data.Scheduler == nil {
		data.Scheduler = NewDefaultScheduler(data.Id())
		err = data.Scheduler.Init()
		if err != nil {
			return nil, err
		}
	}

	fs, err := files.NewFileServer(data.GetRootDirectory(), data.RunningEnvironment.GetUid(), data.RunningEnvironment.GetGid(), false)
	if err != nil {
		return nil, err
	}
	data.SetFileServer(fs)

	data.Scheduler.Start()

	return data, nil
}

func Create(program *Server) (server *Server, err error) {
	if GetFromCache(program.Id()) != nil {
		return nil, pufferpanel.ErrServerAlreadyExists
	}

	defer func() {
		if err != nil {
			//revert since we have an error
			_ = os.RemoveAll(program.GetRootDirectory())
			_ = os.Remove(filepath.Join(config.ServersFolder.Value(), program.Id()+".json"))
			if program.RunningEnvironment != nil {
				_ = program.RunningEnvironment.Delete()
			}
			server = nil
		}
	}()

	root := program.GetRootDirectory()
	err = os.MkdirAll(filepath.Dir(root), 0755)
	if err != nil {
		return
	}
	err = os.Mkdir(root, 0755)
	if err != nil {
		logging.Error.Printf("Error writing server: %s", err)
		return
	}

	err = program.Save()
	if err != nil {
		logging.Error.Printf("Error writing server: %s", err)
		return
	}

	server, err = Load(program.Id())
	if err != nil {
		return
	}

	err = server.GetEnvironment().Create()
	if err != nil {
		return
	}

	allServers = append(allServers, server)
	return
}

func serverTypeDirectory(serverType string) string {
	if serverType == "" || serverType == "." || serverType == ".." || strings.ContainsAny(serverType, `/\\`) {
		return "generic"
	}
	return serverType
}

func serverDataDirectory(root, serverType, serverID string) string {
	return filepath.Join(root, serverTypeDirectory(serverType), serverID)
}

func migrateLegacyServerDirectory(server *Server) error {
	legacyPath := filepath.Join(files.ServerFS.Prefix(), server.Id())
	return migrateServerDirectory(legacyPath, server.GetRootDirectory())
}

func migrateServerDirectory(legacyPath, typeDirectoryPath string) error {
	if legacyPath == typeDirectoryPath {
		return nil
	}
	if _, err := os.Stat(typeDirectoryPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := os.Stat(legacyPath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(typeDirectoryPath), 0755); err != nil {
		return err
	}
	return os.Rename(legacyPath, typeDirectoryPath)
}

func Delete(id string) (err error) {
	var index int
	var program *Server
	for i, element := range allServers {
		if element.Id() == id {
			program = element
			index = i
			break
		}
	}
	if program == nil {
		return
	}
	running, err := program.IsRunning()

	if err != nil {
		return
	}

	if running {
		err = program.Kill()
		if err != nil {
			return
		}

		err = program.RunningEnvironment.WaitForMainProcess()
		if err != nil {
			return
		}
	}

	program.Scheduler.Stop()
	_ = program.GetFileServer().Close()

	err = program.Destroy()
	if err != nil {
		return
	}
	err = os.Remove(filepath.Join(config.ServersFolder.Value(), program.Id()+".json"))
	if err != nil {
		logging.Error.Printf("Error removing server: %s", err)
	}
	allServers = append(allServers[:index], allServers[index+1:]...)
	return
}

func GetFromCache(id string) *Server {
	for _, element := range allServers {
		if element != nil && element.Id() == id {
			return element
		}
	}
	return nil
}

func Save(id string) (err error) {
	program := GetFromCache(id)
	if program == nil {
		err = errors.New("no server with given id")
		return
	}
	err = program.Save()
	return
}

func Reload(id string) (err error) {
	program := GetFromCache(id)
	if program == nil {
		err = errors.New("server does not exist")
		return
	}
	program.maintenanceMu.Lock()
	defer program.maintenanceMu.Unlock()
	if program.vpsResizing.Load() {
		return errors.New("cannot reload while VPS disk expansion is in progress")
	}
	if program.backingUp.Load() || program.restoring.Load() {
		return errors.New("cannot reload while a backup or restore is in progress")
	}

	logging.Info.Printf("Reloading server %s", program.Id())
	newVersion, err := Load(id)
	if err != nil {
		logging.Error.Printf("Error reloading server: %s", err)
		return
	}

	program.RunningEnvironment = newVersion.RunningEnvironment
	program.Server = newVersion.Server

	program.Scheduler.Stop()
	logging.Debug.Println("Rebuilding scheduler")

	program.Scheduler, err = LoadScheduler(program.Id())
	if err != nil {
		return err
	}
	if program.Scheduler == nil {
		program.Scheduler = NewDefaultScheduler(program.Id())
		_ = program.Scheduler.Init()
	}

	logging.Debug.Println("Starting scheduler")
	program.Scheduler.Start()

	return
}
