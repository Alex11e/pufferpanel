package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid/v5"
	"github.com/pufferpanel/pufferpanel/v3"
	"github.com/pufferpanel/pufferpanel/v3/config"
	"github.com/pufferpanel/pufferpanel/v3/database"
	"github.com/pufferpanel/pufferpanel/v3/logging"
	"github.com/pufferpanel/pufferpanel/v3/middleware"
	"github.com/pufferpanel/pufferpanel/v3/models"
	"github.com/pufferpanel/pufferpanel/v3/response"
	"github.com/pufferpanel/pufferpanel/v3/scopes"
	"github.com/pufferpanel/pufferpanel/v3/services"
	"github.com/pufferpanel/pufferpanel/v3/utils"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

func registerServers(g *gin.RouterGroup) {
	g.Handle("GET", "", searchServers)
	g.Handle("OPTIONS", "", response.CreateOptions("GET"))

	g.Handle("GET", "/:serverId", middleware.RequiresPermission(scopes.ScopeServerView), middleware.ResolveServerPanel, getServer)
	g.Handle("GET", "/:serverId/activity", middleware.RequiresPermission(scopes.ScopeServerView), middleware.ResolveServerPanel, getServerActivity)
	g.Handle("PUT", "/:serverId", middleware.RequiresPermission(scopes.ScopeServerCreate), middleware.HasTransaction, createServer)
	g.Handle("DELETE", "/:serverId", middleware.RequiresPermission(scopes.ScopeServerDelete), middleware.ResolveServerPanel, middleware.HasTransaction, deleteServer)
	g.Handle("OPTIONS", "/:serverId", response.CreateOptions("PUT", "GET", "POST", "DELETE"))
	g.GET("/:serverId/allocations", middleware.RequiresPermission(scopes.ScopeServerView), middleware.ResolveServerPanel, getServerAllocations)
	g.POST("/:serverId/allocations", middleware.RequiresPermission(scopes.ScopeNodesEdit), middleware.ResolveServerPanel, middleware.HasTransaction, allocateServerPort)
	g.DELETE("/:serverId/allocations/:allocationId", middleware.RequiresPermission(scopes.ScopeNodesEdit), middleware.ResolveServerPanel, middleware.HasTransaction, releaseServerPort)
	g.PUT("/:serverId/allocations/primary", middleware.RequiresPermission(scopes.ScopeNodesEdit), middleware.ResolveServerPanel, middleware.HasTransaction, updateServerPrimaryPort)
	g.OPTIONS("/:serverId/allocations", response.CreateOptions("GET", "POST"))
	g.OPTIONS("/:serverId/allocations/:allocationId", response.CreateOptions("DELETE"))
	g.OPTIONS("/:serverId/allocations/primary", response.CreateOptions("PUT"))

	g.Handle("PUT", "/:serverId/name/:name", middleware.RequiresPermission(scopes.ScopeServerEditName), middleware.ResolveServerPanel, middleware.HasTransaction, renameServer)
	g.Handle("OPTIONS", "/:serverId/name", response.CreateOptions("PUT"))
	g.Handle("OPTIONS", "/:serverId/name/:name", response.CreateOptions("PUT"))
	g.Handle("PUT", "/:serverId/metadata", middleware.RequiresPermission(scopes.ScopeServerEditName), middleware.ResolveServerPanel, middleware.HasTransaction, updateServerMetadata)
	g.Handle("OPTIONS", "/:serverId/metadata", response.CreateOptions("PUT"))

	g.Handle("GET", "/:serverId/definition", middleware.RequiresPermission(scopes.ScopeServerViewDefinition), middleware.ResolveServerPanel, proxyServerRequest)
	g.Handle("PUT", "/:serverId/definition", middleware.RequiresPermission(scopes.ScopeServerEditDefinition), middleware.ResolveServerPanel, middleware.HasTransaction, editServer)
	g.Handle("OPTIONS", "/:serverId/definition", response.CreateOptions("PUT", "GET"))
	g.GET("/:serverId/database", middleware.RequiresPermission(scopes.ScopeServerAdmin), middleware.ResolveServerPanel, getServerDatabase)
	g.PUT("/:serverId/database", middleware.RequiresPermission(scopes.ScopeServerAdmin), middleware.ResolveServerPanel, saveServerDatabase)
	g.DELETE("/:serverId/database", middleware.RequiresPermission(scopes.ScopeServerAdmin), middleware.ResolveServerPanel, deleteServerDatabase)
	g.OPTIONS("/:serverId/database", response.CreateOptions("GET", "PUT", "DELETE"))

	g.Handle("GET", "/:serverId/user", middleware.RequiresPermission(scopes.ScopeServerUserView), middleware.ResolveServerPanel, getServerUsers)
	g.Handle("OPTIONS", "/:serverId/user", response.CreateOptions("GET"))

	g.Handle("GET", "/:serverId/user/:email", middleware.RequiresPermission(scopes.ScopeServerUserView), middleware.ResolveServerPanel, getServerUsers)
	g.Handle("PUT", "/:serverId/user/:email", middleware.RequiresPermission(scopes.ScopeServerUserEdit), middleware.ResolveServerPanel, middleware.HasTransaction, editServerUser)
	g.Handle("DELETE", "/:serverId/user/:email", middleware.RequiresPermission(scopes.ScopeServerUserDelete), middleware.ResolveServerPanel, middleware.HasTransaction, removeServerUser)
	g.Handle("OPTIONS", "/:serverId/user/:email", response.CreateOptions("GET", "PUT", "DELETE"))

	g.GET("/:serverId/data", middleware.RequiresPermission(scopes.ScopeServerViewData), middleware.ResolveServerPanel, proxyServerRequest)
	g.POST("/:serverId/data", middleware.RequiresPermission(scopes.ScopeServerEditData), middleware.ResolveServerPanel, editServerData)
	g.PUT("/:serverId/data", middleware.RequiresPermission(scopes.ScopeServerEditDataAdmin), middleware.ResolveServerPanel, editServerDataAdmin)
	g.OPTIONS("/:serverId/data", response.CreateOptions("GET", "POST", "PUT"))

	g.GET("/:serverId/flags", middleware.RequiresPermission(scopes.ScopeServerViewFlags), middleware.ResolveServerPanel, proxyServerRequest)
	g.POST("/:serverId/flags", middleware.RequiresPermission(scopes.ScopeServerEditFlags), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/flags", response.CreateOptions("GET", "POST"))

	g.GET("/:serverId/tasks", middleware.RequiresPermission(scopes.ScopeServerTaskView), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/tasks", response.CreateOptions("GET"))

	g.GET("/:serverId/tasks/:taskId", middleware.RequiresPermission(scopes.ScopeServerTaskRun), middleware.ResolveServerPanel, proxyServerRequest)
	g.PUT("/:serverId/tasks/:taskId", middleware.RequiresPermission(scopes.ScopeServerTaskEdit), middleware.ResolveServerPanel, proxyServerRequest)
	g.DELETE("/:serverId/tasks/:taskId", middleware.RequiresPermission(scopes.ScopeServerTaskDelete), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/tasks/:taskId", response.CreateOptions("GET", "PUT", "DELETE"))

	g.POST("/:serverId/tasks/:taskId/run", middleware.RequiresPermission(scopes.ScopeServerTaskRun), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/tasks/:taskId/run", response.CreateOptions("POST"))

	g.POST("/:serverId/reload", middleware.RequiresPermission(scopes.ScopeServerReload), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/reload", response.CreateOptions("POST"))

	g.POST("/:serverId/start", middleware.RequiresPermission(scopes.ScopeServerStart), middleware.ResolveServerPanel, blockExpiredServer, proxyServerRequest)
	g.OPTIONS("/:serverId/start", response.CreateOptions("POST"))

	g.POST("/:serverId/restart", middleware.RequiresPermission(scopes.ScopeServerStart), middleware.RequiresPermission(scopes.ScopeServerStop), middleware.ResolveServerPanel, blockExpiredServer, proxyServerRequest)
	g.OPTIONS("/:serverId/restart", response.CreateOptions("POST"))

	g.POST("/:serverId/stop", middleware.RequiresPermission(scopes.ScopeServerStop), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/stop", response.CreateOptions("POST"))

	g.POST("/:serverId/kill", middleware.RequiresPermission(scopes.ScopeServerKill), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/kill", response.CreateOptions("POST"))

	g.POST("/:serverId/install", middleware.RequiresPermission(scopes.ScopeServerInstall), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/install", response.CreateOptions("POST"))

	g.POST("/:serverId/vps/disk", middleware.RequiresPermission(scopes.ScopeServerEditData), middleware.RequiresPermission(scopes.ScopeServerStart), middleware.RequiresPermission(scopes.ScopeServerStop), middleware.ResolveServerPanel, blockExpiredServer, proxyServerRequest)
	g.OPTIONS("/:serverId/vps/disk", response.CreateOptions("POST"))

	g.GET("/:serverId/file/*filename", middleware.RequiresPermission(scopes.ScopeServerFileView), middleware.ResolveServerPanel, proxyServerRequest)
	g.PUT("/:serverId/file/*filename", middleware.RequiresPermission(scopes.ScopeServerFileEdit), middleware.ResolveServerPanel, proxyServerRequest)
	g.DELETE("/:serverId/file/*filename", middleware.RequiresPermission(scopes.ScopeServerFileEdit), middleware.ResolveServerPanel, proxyServerRequest)
	g.POST("/:serverId/file/*filename", middleware.RequiresPermission(scopes.ScopeServerFileEdit), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/file/*filename", response.CreateOptions("GET", "PUT", "DELETE", "POST"))
	g.PUT("/:serverId/file-create/*filename", middleware.RequiresPermission(scopes.ScopeServerFileEdit), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/file-create/*filename", response.CreateOptions("PUT"))
	g.POST("/:serverId/plugins/download", middleware.RequiresPermission(scopes.ScopeServerFileEdit), middleware.ResolveServerPanel, downloadPlugin)
	g.OPTIONS("/:serverId/plugins/download", response.CreateOptions("POST"))
	g.GET("/:serverId/plugins/search", middleware.RequiresPermission(scopes.ScopeServerFileView), searchModrinthPlugins)
	g.GET("/:serverId/plugins/modrinth/:projectId/version", middleware.RequiresPermission(scopes.ScopeServerFileView), getModrinthPluginVersion)

	g.GET("/:serverId/console", middleware.RequiresPermission(scopes.ScopeServerConsole), middleware.ResolveServerPanel, proxyServerRequest)
	g.POST("/:serverId/console", middleware.RequiresPermission(scopes.ScopeServerSendCommand), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/console", response.CreateOptions("GET", "POST"))

	g.GET("/:serverId/stats", middleware.RequiresPermission(scopes.ScopeServerStats), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/stats", response.CreateOptions("GET"))

	g.HEAD("/:serverId/query", middleware.RequiresPermission(scopes.ScopeServerStats), middleware.ResolveServerPanel, proxyServerRequest)
	g.GET("/:serverId/query", middleware.RequiresPermission(scopes.ScopeServerStats), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/query", response.CreateOptions("POST"))

	g.GET("/:serverId/status", middleware.RequiresPermission(scopes.ScopeServerStatus), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/status", response.CreateOptions("GET"))

	g.HEAD("/:serverId/archive/*filename", middleware.RequiresPermission(scopes.ScopeServerFileEdit), middleware.ResolveServerPanel, proxyServerRequest)
	g.POST("/:serverId/archive/*filename", middleware.RequiresPermission(scopes.ScopeServerFileEdit), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/archive/*filename", response.CreateOptions("HEAD", "POST"))

	g.POST("/:serverId/extract/*filename", middleware.RequiresPermission(scopes.ScopeServerFileEdit), middleware.ResolveServerPanel, proxyServerRequest)
	g.OPTIONS("/:serverId/extract/*filename", response.CreateOptions("POST"))

	g.GET("/:serverId/backup", middleware.RequiresPermission(scopes.ScopeServerBackupView), middleware.ResolveServerPanel, getBackups)
	g.OPTIONS("/:serverId/backup", response.CreateOptions("GET"))
	g.GET("/:serverId/backup/:backupId", middleware.RequiresPermission(scopes.ScopeServerBackupView), middleware.ResolveServerPanel, getBackup)
	g.DELETE("/:serverId/backup/:backupId", middleware.RequiresPermission(scopes.ScopeServerBackupDelete), middleware.ResolveServerPanel, deleteBackup)
	g.OPTIONS("/:serverId/backup/:backupId", response.CreateOptions("GET", "DELETE"))
	g.POST("/:serverId/backup/create", middleware.RequiresPermission(scopes.ScopeServerBackupCreate), middleware.ResolveServerPanel, createBackup)
	g.OPTIONS("/:serverId/backup/create", response.CreateOptions("POST"))
	g.PUT("/:serverId/backup/automatic", middleware.RequiresPermission(scopes.ScopeServerBackupCreate), middleware.ResolveServerPanel, middleware.HasTransaction, updateAutomaticBackup)
	g.OPTIONS("/:serverId/backup/automatic", response.CreateOptions("PUT"))
	g.POST("/:serverId/backup/restore/:backupId", middleware.RequiresPermission(scopes.ScopeServerBackupRestore), middleware.ResolveServerPanel, restoreBackup)
	g.OPTIONS("/:serverId/backup/restore/:backupId", response.CreateOptions("POST"))
	g.GET("/:serverId/backup/restore-status", middleware.RequiresPermission(scopes.ScopeServerBackupRestore), middleware.ResolveServerPanel, proxyServerRequest)
	g.GET("/:serverId/backup/download/:backupId", middleware.RequiresPermission(scopes.ScopeServerBackupView), middleware.ResolveServerPanel, downloadBackup)
	g.OPTIONS("/:serverId/backup/download/:backupId", response.CreateOptions("GET"))

	p := g.Group("/:serverId/socket")
	{
		p.GET("", middleware.RequiresPermission(scopes.ScopeServerView), cors.New(cors.Config{
			AllowAllOrigins:  true,
			AllowCredentials: true,
		}), middleware.ResolveServerPanel, proxyServerRequest)
		p.Handle("CONNECT", "", middleware.RequiresPermission(scopes.ScopeServerView), func(c *gin.Context) {
			c.Header("Access-Control-Allow-Origin", "*")
			c.Header("Access-Control-Allow-Credentials", "false")
		})
		p.OPTIONS("", response.CreateOptions("GET"))
	}
}

// @Summary Search servers
// @Description Gets servers, and allowing for filtering of servers. * is a wildcard that can be used for text inputs
// @Success 200 {object} models.ServerSearchResponse
// @Param username query string false "Username to filter on, default is current user if NOT admin"
// @Param node query uint false "Node ID to filter on"
// @Param name query string false "Name of server to filter on"
// @Param limit query uint false "Max number of results to return"
// @Param page query uint false "What page to get back for many results"
// @Router /api/servers [get]
// @Security OAuth2Application[server.view]
func searchServers(c *gin.Context) {
	var err error
	db := middleware.GetDatabase(c)
	ss := &services.Server{DB: db}
	ps := &services.Permission{DB: db}

	username := c.DefaultQuery("username", "")
	nodeQuery := c.DefaultQuery("node", "0")
	nameFilter := c.DefaultQuery("name", "*")
	typeFilter := c.DefaultQuery("type", "")
	pageSizeQuery := c.DefaultQuery("limit", strconv.Itoa(DefaultPageSize))
	pageQuery := c.DefaultQuery("page", strconv.Itoa(1))

	pageSize, err := strconv.Atoi(pageSizeQuery)
	if response.HandleError(c, err, http.StatusBadRequest) || pageSize <= 0 {
		response.HandleError(c, pufferpanel.ErrFieldTooSmall("pageSize", 0), http.StatusBadRequest)
		return
	}

	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}

	page, err := strconv.Atoi(pageQuery)
	if response.HandleError(c, err, http.StatusBadRequest) || page <= 0 {
		response.HandleError(c, pufferpanel.ErrFieldTooSmall("page", 0), http.StatusBadRequest)
		return
	}

	node, err := strconv.Atoi(nodeQuery)
	if response.HandleError(c, err, http.StatusBadRequest) || node < 0 {
		response.HandleError(c, pufferpanel.ErrFieldTooSmall("nodeId", 0), http.StatusBadRequest)
		return
	}

	user := c.MustGet("user").(*models.User)

	perms, err := ps.GetForUser(user.ID)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	isAdmin := false
	for _, p := range perms {
		if scopes.ContainsScope(p.Scopes, scopes.ScopeAdmin) {
			isAdmin = true
		}
	}

	if !isAdmin && username != "" && user.Username != username {
		c.JSON(http.StatusOK, &models.ServerSearchResponse{
			Servers: []*models.ServerView{},
			Metadata: &pufferpanel.Metadata{Paging: &pufferpanel.Paging{
				Page:    1,
				Size:    0,
				MaxSize: MaxPageSize,
				Total:   0,
			}},
		})
		return
	} else if !isAdmin {
		username = user.Username
	}

	searchCriteria := services.ServerSearch{
		Username: username,
		NodeId:   uint(node),
		Name:     nameFilter,
		Type:     typeFilter,
		PageSize: uint(pageSize),
		Page:     uint(page),
	}

	results, total, err := ss.Search(searchCriteria)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	data := models.RemoveServerPrivateInfoFromAll(models.FromServers(results))

	for _, v := range data {
		if isAdmin {
			v.CanGetStatus = true
			continue
		}

		serverPerms, _ := ps.GetForUserAndServer(user.ID, v.Identifier)
		for _, p := range append(perms, serverPerms) {
			if p == nil {
				continue
			}
			if scopes.ContainsScope(p.Scopes, scopes.ScopeServerStatus) {
				v.CanGetStatus = true
				break
			}
		}
	}

	c.JSON(http.StatusOK, &models.ServerSearchResponse{
		Servers: data,
		Metadata: &pufferpanel.Metadata{Paging: &pufferpanel.Paging{
			Page:    uint(page),
			Size:    uint(pageSize),
			MaxSize: MaxPageSize,
			Total:   total,
		}},
	})
}

// @Summary Get a server
// @Description Gets a particular server
// @Success 200 {object} models.GetServerResponse
// @Param id path string true "Server ID"
// @Router /api/servers/{id} [get]
// @Security OAuth2Application[server.view]
func getServer(c *gin.Context) {
	server := getServerFromGin(c)

	_, includePerms := c.GetQuery("perms")
	var perms *models.PermissionView
	if includePerms {
		db, err := database.GetConnection()
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}

		u := c.MustGet("user").(*models.User)

		ps := &services.Permission{DB: db}

		p, err := ps.GetForUserAndServer(u.ID, server.Identifier)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
		perms = models.FromPermission(p)
	}

	d := &models.GetServerResponse{
		Server: models.RemoveServerPrivateInfo(models.FromServer(server)),
		Perms:  perms,
	}

	c.JSON(http.StatusOK, d)
}

func getServerAllocations(c *gin.Context) {
	server := getServerFromGin(c)
	var allocations []models.Allocation
	err := middleware.GetDatabase(c).
		Where("node_id = ? AND server_identifier = ?", server.Node.ID, server.Identifier).
		Order("port").Find(&allocations).Error
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	c.JSON(http.StatusOK, allocations)
}

func allocateServerPort(c *gin.Context) {
	server := getServerFromGin(c)
	db := middleware.GetDatabase(c)
	request := struct {
		Port       uint16 `json:"port"`
		TargetPort uint16 `json:"targetPort"`
		Protocols  string `json:"protocols"`
	}{}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&request); response.HandleError(c, err, http.StatusBadRequest) {
			return
		}
	}
	allocationService := &services.Allocation{DB: db}
	var allocation *models.Allocation
	var err error
	if server.Type == vpsType {
		response.HandleError(c, errors.New("VPS services use the guest LAN address; port forwarding is unavailable"), http.StatusBadRequest)
		return
	} else if request.TargetPort != 0 {
		response.HandleError(c, errors.New("guest port forwarding is only supported for VPS servers"), http.StatusBadRequest)
		return
	} else if request.Port != 0 {
		if request.Port < server.Node.PortRangeStart || request.Port > server.Node.PortRangeEnd {
			response.HandleError(c, errors.New("port must be within the node allocation range"), http.StatusBadRequest)
			return
		}
		allocation, err = allocationService.AllocateRange(&server.Node, server.Identifier, request.Port, request.Port)
	} else {
		allocation, err = allocationService.AllocateNext(&server.Node, server.Identifier)
	}
	if errors.Is(err, services.ErrNoPortAvailable) {
		c.JSON(http.StatusConflict, gin.H{"error": "no free port in node range"})
		return
	}
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	c.JSON(http.StatusCreated, allocation)
}

func releaseServerPort(c *gin.Context) {
	server := getServerFromGin(c)
	allocationID, err := strconv.ParseUint(c.Param("allocationId"), 10, 32)
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}
	db := middleware.GetDatabase(c)
	var allocation models.Allocation
	err = db.Where("id = ? AND node_id = ? AND server_identifier = ?", allocationID, server.Node.ID, server.Identifier).
		First(&allocation).Error
	if response.HandleError(c, err, http.StatusNotFound) {
		return
	}
	if allocation.Port == server.Port {
		c.JSON(http.StatusConflict, gin.H{"error": "the primary server port cannot be released"})
		return
	}
	if server.Type == vpsType && allocation.Purpose == "vnc" {
		c.JSON(http.StatusConflict, gin.H{"error": "the VNC port is managed by the VPS"})
		return
	}
	if err = (&services.Allocation{DB: db}).Delete(server.Node.ID, uint(allocationID)); response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	c.Status(http.StatusNoContent)
}

func updateServerPrimaryPort(c *gin.Context) {
	server := getServerFromGin(c)
	request := struct {
		Port uint16 `json:"port"`
	}{}
	if err := c.ShouldBindJSON(&request); response.HandleError(c, err, http.StatusBadRequest) {
		return
	}
	if server.Port == 0 {
		response.HandleError(c, errors.New("this server does not have a configurable primary port"), http.StatusBadRequest)
		return
	}
	if request.Port == 0 || request.Port < server.Node.PortRangeStart || request.Port > server.Node.PortRangeEnd {
		response.HandleError(c, errors.New("port must be within the node allocation range"), http.StatusBadRequest)
		return
	}
	if request.Port == server.Port {
		c.Status(http.StatusNoContent)
		return
	}
	db := middleware.GetDatabase(c)
	oldPort := server.Port
	allocation, err := (&services.Allocation{DB: db}).AllocateRange(&server.Node, server.Identifier, request.Port, request.Port)
	if errors.Is(err, services.ErrNoPortAvailable) {
		c.JSON(http.StatusConflict, gin.H{"error": "requested port is already in use"})
		return
	}
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	server.Port = request.Port
	if err = (&services.Server{DB: db}).Update(server); response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	if !updateServerRuntimeData(c, server, db, map[string]interface{}{"port": int(request.Port)}) {
		return
	}
	var previous models.Allocation
	err = db.Where("node_id = ? AND server_identifier = ? AND port = ?", server.Node.ID, server.Identifier, oldPort).First(&previous).Error
	if err == nil {
		if err = (&services.Allocation{DB: db}).Delete(server.Node.ID, previous.ID); response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) && response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"port": allocation.Port})
}

func updateServerRuntimeData(c *gin.Context, server *models.Server, db *gorm.DB, values map[string]interface{}) bool {
	body, err := json.Marshal(values)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return false
	}
	headers := http.Header{"Content-Type": []string{"application/json"}}
	remoteResponse, err := (&services.Node{DB: db}).CallNode(&server.Node, http.MethodPut, "/daemon/server/"+server.Identifier+"/data", io.NopCloser(bytes.NewReader(body)), headers)
	defer utils.CloseResponse(remoteResponse)
	if remoteResponse == nil || remoteResponse.StatusCode == 0 {
		if err == nil {
			err = errors.New("node returned no response while updating VPS port forwards")
		}
		response.HandleError(c, err, http.StatusBadGateway)
		return false
	}
	if response.HandleError(c, err, http.StatusBadGateway) {
		return false
	}
	if remoteResponse.StatusCode < http.StatusOK || remoteResponse.StatusCode >= http.StatusMultipleChoices {
		response.HandleError(c, errors.New("could not update VPS port forwards on the node"), http.StatusBadGateway)
		return false
	}
	return true
}

// @Summary Create server
// @Description Creates a server
// @Success 200 {object} models.CreateServerResponse
// @Param id path string true "Server ID"
// @Param server body models.ServerCreation true "Creation information"
// @Router /api/servers/{id} [put]
// @Security OAuth2Application[server.create]
func createServer(c *gin.Context) {
	var err error
	db := middleware.GetDatabase(c)
	ss := &services.Server{DB: db}
	ns := &services.Node{DB: db}
	us := &services.User{DB: db}
	ps := &services.Permission{DB: db}

	serverId := c.Param("serverId")

	if serverId == "" {
		gen, err := uuid.NewV4()
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
		serverId = gen.String()[:8]
	}

	postBody := &models.ServerCreation{}
	err = c.ShouldBindJSON(&postBody)
	postBody.Identifier = serverId
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}
	var billingPurchase *models.BillingPurchase
	userValue, hasUser := c.Get("user")
	var requestUser *models.User
	if hasUser {
		requestUser = userValue.(*models.User)
	}
	admin := false
	if requestUser != nil {
		admin, err = (&services.Permission{DB: middleware.GetDatabase(c)}).HasPermission(requestUser.ID, "", scopes.ScopeAdmin)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
	}
	if config.BillingEnabled.Value() && !admin && postBody.BillingPurchaseID == 0 {
		c.JSON(http.StatusPaymentRequired, gin.H{"error": gin.H{"msg": "a paid billing package is required to create a server"}})
		return
	}
	if (postBody.Type.Type == sambaType || postBody.Type.Type == proxyType) && !admin {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	if postBody.BillingPurchaseID > 0 {
		if requestUser == nil {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		var purchaseErr error
		billingPurchase, purchaseErr = validateBillingPurchaseForServer(middleware.GetDatabase(c), postBody.BillingPurchaseID, requestUser.ID, postBody.NodeId, postBody)
		if response.HandleError(c, purchaseErr, http.StatusConflict) {
			return
		}
		postBody.Users = []string{requestUser.Username}
	}
	if postBody.Type.Type == vpsType {
		if len(postBody.PortForwards) > 0 {
			response.HandleError(c, errors.New("VPS services use the guest LAN address; port forwarding is unavailable"), http.StatusBadRequest)
			return
		}
	} else if len(postBody.PortForwards) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"msg": "portForwards is only supported for VPS servers"}})
		return
	}

	node, err := ns.Get(postBody.NodeId)

	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.HandleError(c, pufferpanel.ErrNodeInvalid, http.StatusBadRequest)
		return
	} else if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	if postBody.Type.Type == sambaType {
		privateHost := strings.TrimSpace(node.PrivateHost)
		if privateHost == "" || privateHost == "127.0.0.1" || privateHost == "::1" || privateHost == "0.0.0.0" || privateHost == "::" {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"msg": "SMB storage requires a node private host reachable by LAN clients"}})
			return
		}
		if postBody.Variables == nil {
			postBody.Variables = make(map[string]pufferpanel.Variable)
		}
		privateIP := postBody.Variables["ip"]
		privateIP.Type = pufferpanel.Type{Type: "string"}
		privateIP.Value = privateHost
		postBody.Variables["ip"] = privateIP
	}
	if postBody.Type.Type == sambaType && (node.PortRangeStart > 445 || node.PortRangeEnd < 445) {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"msg": "node port range must include TCP 445 for SMB storage"}})
		return
	}

	port, err := getFromDataOrDefault(postBody.Variables, "port", uint16(0))
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	ip, err := getFromDataOrDefault(postBody.Variables, "ip", "0.0.0.0")
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}
	launcher := cast.ToString(postBody.Variables["modlauncher"].Value)
	if shouldInstallPlayitPlugin(postBody.Type.Type, launcher) {
		pluginURL, filename, pluginErr := getPlayitPluginAsset(cast.ToString(postBody.Variables["version"].Value))
		if response.HandleError(c, pluginErr, http.StatusBadGateway) {
			return
		}
		postBody.Installation = append(postBody.Installation, playitPluginInstallOperations(pluginURL, filename)...)
	}

	if postBody.Name == "" {
		postBody.Name = postBody.Identifier
	}

	server := &models.Server{
		Name:              postBody.Name,
		Identifier:        postBody.Identifier,
		NodeID:            node.ID,
		IP:                cast.ToString(ip),
		Port:              cast.ToUint16(port),
		AutoBackupEnabled: node.AutoBackupEnabled || postBody.Type.Type == vpsType,
		Type:              postBody.Type.Type,
		Icon:              postBody.Icon,
	}
	if node.SubdomainBase != "" {
		subdomain := server.Identifier + "." + node.SubdomainBase
		server.Subdomain = &subdomain
	}

	users := make([]*models.User, len(postBody.Users))

	for k, v := range postBody.Users {
		user, err := us.Get(v)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}

		users[k] = user
	}

	err = ss.Create(server)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	// When a template exposes the conventional port variable, allocate it from
	// the node range instead of trusting a user supplied port.
	if _, usesPort := postBody.Variables["port"]; usesPort {
		allocationService := &services.Allocation{DB: db}
		var allocation *models.Allocation
		var allocationErr error
		if postBody.Type.Type == sambaType {
			allocation, allocationErr = allocationService.AllocateRange(node, server.Identifier, 445, 445)
		} else {
			allocation, allocationErr = allocationService.AllocateNext(node, server.Identifier)
		}
		if allocationErr == services.ErrNoPortAvailable {
			message := "no free port in node range"
			if postBody.Type.Type == sambaType {
				message = "SMB port 445 is already allocated on this node"
			}
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"msg": message}})
			return
		}
		if response.HandleError(c, allocationErr, http.StatusInternalServerError) {
			return
		}
		server.Port = allocation.Port
		postBody.Variables["port"] = pufferpanel.Variable{Type: pufferpanel.Type{Type: "integer"}, Value: int(allocation.Port)}
		if err = ss.Update(server); response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
	}

	if postBody.Type.Type == vpsType {
		allocation, allocationErr := (&services.Allocation{DB: db}).AllocateRangeWithPurpose(node, server.Identifier, 5902, 65535, "vnc")
		if allocationErr == services.ErrNoPortAvailable {
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"msg": "no free VNC port is available on this node"}})
			return
		}
		if response.HandleError(c, allocationErr, http.StatusInternalServerError) {
			return
		}
		if postBody.Variables == nil {
			postBody.Variables = make(map[string]pufferpanel.Variable)
		}
		vncDisplay := postBody.Variables["vnc_display"]
		vncDisplay.Type = pufferpanel.Type{Type: "integer"}
		vncDisplay.Value = int(allocation.Port) - 5900
		postBody.Variables["vnc_display"] = vncDisplay

		forwardPorts := postBody.Variables["forward_ports"]
		forwardPorts.Type = pufferpanel.Type{Type: "string"}
		forwardPorts.Value = ""
		postBody.Variables["forward_ports"] = forwardPorts
	}

	for _, v := range users {
		perm, err := ps.GetForUserAndServer(v.ID, server.Identifier)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}

		perm.Scopes = []*scopes.Scope{
			scopes.ScopeServerView,
			scopes.ScopeServerViewData,
			scopes.ScopeServerEditData,
			scopes.ScopeServerEditFlags,
			scopes.ScopeServerEditName,
			scopes.ScopeServerViewData,
			scopes.ScopeServerClientView,
			scopes.ScopeServerClientEdit,
			scopes.ScopeServerClientCreate,
			scopes.ScopeServerClientDelete,
			scopes.ScopeServerUserView,
			scopes.ScopeServerUserCreate,
			scopes.ScopeServerUserEdit,
			scopes.ScopeServerUserDelete,
			scopes.ScopeServerTaskView,
			scopes.ScopeServerTaskRun,
			scopes.ScopeServerTaskCreate,
			scopes.ScopeServerTaskDelete,
			scopes.ScopeServerReload,
			scopes.ScopeServerStart,
			scopes.ScopeServerStop,
			scopes.ScopeServerKill,
			scopes.ScopeServerInstall,
			scopes.ScopeServerFileView,
			scopes.ScopeServerFileEdit,
			scopes.ScopeServerSftp,
			scopes.ScopeServerConsole,
			scopes.ScopeServerSendCommand,
			scopes.ScopeServerStats,
			scopes.ScopeServerStatus,
		}
		if postBody.Type.Type == vpsType {
			perm.Scopes = append(perm.Scopes, scopes.ScopeServerBackupView, scopes.ScopeServerBackupCreate, scopes.ScopeServerBackupDelete, scopes.ScopeServerBackupRestore)
		}
		if postBody.Type.Type == gibbonType {
			perm.Scopes = append(perm.Scopes, scopes.ScopeServerAdmin)
		}

		err = ps.UpdatePermissions(perm)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
	}

	reader := &bytes.Buffer{}
	err = json.NewEncoder(reader).Encode(&postBody.Server)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	nodeResponse, err := ns.CallNode(node, "PUT", "/daemon/server/"+server.Identifier, io.NopCloser(reader), c.Request.Header)
	defer utils.CloseResponse(nodeResponse)

	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	if nodeResponse.StatusCode != http.StatusOK {
		resData, err := io.ReadAll(nodeResponse.Body)
		if err != nil {
			logging.Error.Printf("Failed to parse response from daemon\n%s", err.Error())
		}
		logging.Error.Printf("Unexpected response from daemon: %+v\n%s", nodeResponse.StatusCode, string(resData))
		//assume daemon gives us a valid response, directly forward to client
		c.Header("Content-Type", "application/json")
		c.Status(nodeResponse.StatusCode)
		_, _ = c.Writer.Write(resData)
		c.Abort()
		return
	}
	if billingPurchase != nil {
		serverIdentifier := server.Identifier
		billingPurchase.ServerIdentifier = &serverIdentifier
		billingPurchase.ProvisionPayload = nil
		if err = db.Save(billingPurchase).Error; response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
	}

	es := services.GetEmailService()
	for _, user := range users {
		err = es.SendEmail(user.Email, "addedToServer", map[string]interface{}{
			"Server":        server,
			"RegisterToken": "",
		}, true)
		if err != nil {
			//since we don't want to tell the user it failed, we'll log and move on
			logging.Error.Printf("Error sending email: %s", err)
		}
	}

	c.JSON(http.StatusOK, &models.CreateServerResponse{Id: serverId})
}

// @Summary Update server definition
// @Description Updates a server definition
// @Success 204 {object} nil
// @Param id path string true "Server ID"
// @Param server body models.ServerWithName true "Server definition"
// @Router /api/servers/{id}/definition [put]
// @Security OAuth2Application[server.definition.edit]
func editServer(c *gin.Context) {
	var err error
	db := middleware.GetDatabase(c)
	ss := &services.Server{DB: db}
	ns := &services.Node{DB: db}

	server := getServerFromGin(c)

	postBody := &models.ServerWithName{}
	err = c.BindJSON(postBody)
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	postBody.Identifier = server.Identifier

	port, err := getFromDataOrDefault(postBody.Variables, "port", uint16(0))
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}
	server.Port = cast.ToUint16(port)

	ip, err := getFromDataOrDefault(postBody.Variables, "ip", "0.0.0.0")
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}
	server.IP = cast.ToString(ip)

	if postBody.Name != "" {
		server.Name = postBody.Name
	}

	if postBody.Type.Type != "" {
		server.Type = postBody.Type.Type
	}

	if postBody.Icon != "" {
		server.Icon = postBody.Icon
	}

	err = ss.Update(server)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	data, _ := json.Marshal(postBody)
	reader := io.NopCloser(bytes.NewReader(data))

	nodeResponse, err := ns.CallNode(&server.Node, "PUT", "/daemon/server/"+postBody.Identifier+"/definition", reader, c.Request.Header)
	defer utils.CloseResponse(nodeResponse)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	if nodeResponse.StatusCode != http.StatusNoContent {
		resData, err := io.ReadAll(nodeResponse.Body)
		if err != nil {
			logging.Error.Printf("Failed to parse response from daemon\n%s", err.Error())
		}
		logging.Error.Printf("Unexpected response from daemon: %+v\n%s", nodeResponse.StatusCode, string(resData))
		//assume daemon gives us a valid response, directly forward to client
		c.Header("Content-Type", "application/json")
		c.Status(nodeResponse.StatusCode)
		_, _ = c.Writer.Write(resData)
		return
	}

	if response.HandleError(c, db.Commit().Error, http.StatusInternalServerError) {
		return
	}
	c.Status(http.StatusNoContent)
}

// @Summary Deletes a server
// @Description Deletes a server from the panel
// @Success 204 {object} nil
// @Param id path string true "Server ID"
// @Router /api/servers/{id} [delete]
// @Security OAuth2Application[server.delete]
func deleteServer(c *gin.Context) {
	var err error

	db := middleware.GetDatabase(c)
	ss := &services.Server{DB: db}
	ns := &services.Node{DB: db}

	server := getServerFromGin(c)

	node := &server.Node

	//we need to know what users are impacted by a server being deleted
	ps := services.Permission{DB: db}
	users := make([]models.User, 0)
	perms, err := ps.GetForServer(server.Identifier)
	if err != nil {
		response.HandleError(c, err, http.StatusInternalServerError)
		return
	}
	for _, p := range perms {
		exists := false
		for _, u := range users {
			if u.ID == p.User.ID {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		users = append(users, p.User)
	}

	_, skipNode := c.GetQuery("skipNode")
	if !skipNode {
		nodeRes, err := ns.CallNode(node, "DELETE", "/daemon/server/"+server.Identifier, nil, nil)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			//node didn't permit it, REVERT!
			db.Rollback()
			return
		}

		if nodeRes.StatusCode != http.StatusNoContent {
			response.HandleError(c, errors.New("invalid status code response: "+nodeRes.Status), http.StatusInternalServerError)
			return
		}
	}

	err = ss.Delete(server.Identifier)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		db.Rollback()
		return
	}

	if response.HandleError(c, db.Commit().Error, http.StatusInternalServerError) {
		return
	}

	es := services.GetEmailService()
	for _, u := range users {
		err = es.SendEmail(u.Email, "deletedServer", map[string]interface{}{
			"Server": server,
		}, true)
		if err != nil {
			//since we don't want to tell the user it failed, we'll log and move on
			logging.Error.Printf("Error sending email: %s\n", err)
		}
	}

	c.Status(http.StatusNoContent)
}

// @Summary Gets all users for a server
// @Success 200 {object} []models.UserPermissionsView
// @Param id path string true "Server ID"
// @Param email path string true "Email"
// @Router /api/servers/{id}/user [get]
// @Router /api/servers/{id}/user/{email} [get]
// @Security OAuth2Application[server.users.view]
func getServerUsers(c *gin.Context) {
	var err error
	db := middleware.GetDatabase(c)
	ps := &services.Permission{DB: db}

	server := getServerFromGin(c)

	email := c.Param("email")

	var perms []*models.Permissions
	if email != "" {
		us := &services.User{DB: db}
		var user *models.User
		user, err = us.GetByEmail(email)
		if user == nil || errors.Is(err, gorm.ErrRecordNotFound) {
			response.HandleError(c, err, http.StatusNotFound)
			return
		}
		var p *models.Permissions
		p, err = ps.GetForUserAndServer(user.ID, server.Identifier)
		if p != nil {
			perms = []*models.Permissions{p}
		}
	} else {
		perms, err = ps.GetForServer(server.Identifier)
	}

	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	users := map[*models.User][]*scopes.Scope{}

	for _, v := range perms {
		p := make([]*scopes.Scope, 0)
		for z, r := range users {
			if v.User.ID == z.ID {
				//this is the user
				p = r
				break
			}
		}
		p = append(p, v.Scopes...)

		found := false
		for z := range users {
			if v.User.ID == z.ID {
				//this is the user
				users[z] = p
				found = true
				break
			}
		}
		if !found {
			users[&v.User] = p
		}
	}

	data := make([]*models.UserPermissionsView, 0)
	for k, v := range users {
		data = append(data, &models.UserPermissionsView{
			Username: k.Username,
			Email:    k.Email,
			Scopes:   v,
		})
	}

	c.JSON(http.StatusOK, data)
}

// @Summary Edits access to a server
// @Success 204 {object} nil
// @Param id path string true "Server ID"
// @Param email path string true "Email of user"
// @Param permissions body models.PermissionView true "New permissions to apply"
// @Router /api/servers/{id}/users/{email} [put]
// @Security OAuth2Application[server.users.edit]
func editServerUser(c *gin.Context) {
	var err error
	db := middleware.GetDatabase(c)
	us := &services.User{DB: db}
	ps := &services.Permission{DB: db}

	email := c.Param("email")
	username := c.Param("username")
	if email == "" && username == "" {
		return
	}

	perms := &models.PermissionView{}
	err = c.BindJSON(perms)
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	server := getServerFromGin(c)

	currentUser := c.MustGet("user").(*models.User)
	currentPerms, err := ps.GetForUserAndServer(currentUser.ID, server.Identifier)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	currentGlobalPerms, err := ps.GetForUserAndServer(currentUser.ID, "")
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	var registerToken string
	var user *models.User
	if email != "" {
		user, err = us.GetByEmail(email)
	} else {
		user, err = us.Get(username)
	}

	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && response.HandleError(c, err, http.StatusInternalServerError) {
		return
	} else if errors.Is(err, gorm.ErrRecordNotFound) {
		if email == "" {
			response.HandleError(c, err, http.StatusBadRequest)
			return
		}
		//we need to create the user here, since it's a new email we've not seen

		un, err := uuid.NewV4()
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
		user = &models.User{
			Username: un.String(),
			Email:    email,
		}
		token, err := uuid.NewV4()
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
		registerToken = token.String()
		err = user.SetPassword(registerToken)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}

		err = us.Create(user)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
	}

	existing, err := ps.GetForUserAndServer(user.ID, server.Identifier)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	var firstTimeAccess = false
	if existing.ID == 0 {
		firstTimeAccess = true
	}

	//update perms to match this "setup", but not stomp over what the user can't change
	if scopes.ContainsScope(currentPerms.Scopes, scopes.ScopeServerAdmin) || scopes.ContainsScope(currentGlobalPerms.Scopes, scopes.ScopeServerAdmin) || scopes.ContainsScope(currentGlobalPerms.Scopes, scopes.ScopeAdmin) {
		existing.Scopes = perms.Scopes
	} else {
		//update perms to match this "setup", but not stomp over what the user can't change
		replacement := scopes.UpdateScopesWhereGranted(existing.Scopes, perms.Scopes, currentPerms.Scopes)
		existing.Scopes = replacement
	}

	err = ps.UpdatePermissions(existing)

	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	if response.HandleError(c, db.Commit().Error, http.StatusInternalServerError) {
		return
	}

	//now we can send emails to the people
	if firstTimeAccess {
		es := services.GetEmailService()
		err = es.SendEmail(user.Email, "addedToServer", map[string]interface{}{
			"Server":        server,
			"RegisterToken": registerToken,
			"Email":         user.Email,
		}, true)
		if err != nil {
			//since we don't want to tell the user it failed, we'll log and move on
			logging.Error.Printf("Error sending email: %s\n", err)
		}
	}

	c.Status(http.StatusNoContent)
}

// @Summary Removes access to a server
// @Success 204 {object} nil
// @Param id path string true "Server ID"
// @Param email path string true "Email of user"
// @Router /api/servers/{id}/users/{email} [delete]
// @Security OAuth2Application[server.users.delete]
func removeServerUser(c *gin.Context) {
	var err error
	db := middleware.GetDatabase(c)
	us := &services.User{DB: db}
	ps := &services.Permission{DB: db}

	email := c.Param("email")
	username := c.Param("username")
	if email == "" && username == "" {
		return
	}

	server := getServerFromGin(c)

	var user *models.User
	if email != "" {
		user, err = us.GetByEmail(email)
	} else {
		user, err = us.Get(username)
	}

	if err != nil && response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	perms, err := ps.GetForUserAndServer(user.ID, server.Identifier)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	err = ps.Remove(perms)

	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	if response.HandleError(c, db.Commit().Error, http.StatusInternalServerError) {
		return
	}

	es := services.GetEmailService()
	err = es.SendEmail(user.Email, "removedFromServer", map[string]interface{}{
		"Server": server,
	}, true)
	if err != nil {
		//since we don't want to tell the user it failed, we'll log and move on
		logging.Error.Printf("Error sending email: %s\n", err)
	}

	c.Status(http.StatusNoContent)
}

// @Summary Rename server
// @Description Renames a server
// @Success 204 {object} nil
// @Param id path string true "Server ID"
// @Param name path string true "New server name"
// @Router /api/servers/{id}/name/{name} [put]
// @Security OAuth2Application[server.name.edit]
func renameServer(c *gin.Context) {
	server := getServerFromGin(c)
	db := middleware.GetDatabase(c)
	ss := &services.Server{DB: db}

	server.Name = c.Param("name")
	err := ss.Update(server)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	c.Status(http.StatusNoContent)
}

// @Summary Update server data
// @Description Updates a server's set of variables
// @Success 202 {object} nil
// @Param id path string true "Server ID"
// @Param server body map[string]interface{} true "Server variables"
// @Router /api/servers/{id}/data [post]
// @Security OAuth2Application[server.data.edit]
func editServerData(c *gin.Context) {
	proxyServerRequest(c)
}

// @Summary Update server data with admin level rights
// @Description Updates a server's set of variables
// @Success 202 {object} nil
// @Param id path string true "Server ID"
// @Param server body map[string]interface{} true "Server variables"
// @Router /api/servers/{id}/data [put]
// @Security OAuth2Application[server.data.edit.admin]
func editServerDataAdmin(c *gin.Context) {
	server := getServerFromGin(c)

	//clone request body, so we can re-set it for the proxy call
	useHere := &bytes.Buffer{}
	useThere := &bytes.Buffer{}

	multi := io.MultiWriter(useHere, useThere)
	_, err := io.Copy(multi, c.Request.Body)
	if err != nil && response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	_ = c.Request.Body.Close()
	c.Request.Body = io.NopCloser(useThere)

	var postBody map[string]interface{}
	err = json.NewDecoder(useHere).Decode(&postBody)
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	dirty := false
	port, exist := postBody["port"]
	if exist {
		portVal, err := cast.ToUint16E(port)
		if response.HandleError(c, err, http.StatusBadRequest) {
			return
		}
		server.Port = portVal
		dirty = true
	}

	ip, exist := postBody["ip"]
	if exist {
		if response.HandleError(c, err, http.StatusBadRequest) {
			return
		}
		server.IP = cast.ToString(ip)
		dirty = true
	}

	if dirty {
		db := middleware.GetDatabase(c)
		ss := &services.Server{DB: db}
		err = ss.Update(server)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
	}

	proxyServerRequest(c)
}

// @Summary Gets servers backups
// @Description Gets all backups made on this server
// @Success 200 {object} models.Backup
// @Param id path string true "Server ID"
// @Router /api/servers/{id}/backup [get]
// @Security OAuth2Application[server.backup.view]
func getBackups(c *gin.Context) {
	server := getServerFromGin(c)
	db := middleware.GetDatabase(c)
	bs := &services.Backup{DB: db}

	records, err := bs.GetAllForServer(server.Identifier)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	if len(records) > 0 {
		files := make([]string, 0, len(records))
		for _, record := range records {
			files = append(files, record.FileName)
		}
		body, err := json.Marshal(gin.H{"files": files})
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), services.NodeCallTimeout)
		defer cancel()
		result, err := (&services.Node{DB: db}).CallNodeWithContext(ctx, &server.Node, http.MethodPost, "/daemon/server/"+server.Identifier+"/backup/status", io.NopCloser(bytes.NewReader(body)), http.Header{"Content-Type": []string{"application/json"}})
		defer utils.CloseResponse(result)
		if err != nil || result == nil || result.StatusCode != http.StatusOK {
			if err == nil {
				err = errors.New("could not retrieve backup status from node")
			}
			response.HandleError(c, err, http.StatusBadGateway)
			return
		}
		var statuses map[string]string
		if err := json.NewDecoder(result.Body).Decode(&statuses); response.HandleError(c, err, http.StatusBadGateway) {
			return
		}
		for _, record := range records {
			state, exists := statuses[record.FileName]
			if !exists {
				response.HandleError(c, errors.New("node did not return a backup status"), http.StatusBadGateway)
				return
			}
			record.Status = state
		}
	}
	c.JSON(http.StatusOK, records)
}

// @Summary Gets a specific backup on a server
// @Description Gets a specific backup made on this server
// @Success 200 {object} models.Backup
// @Param id path string true "Server ID"
// @Param backupId path string true "BackupId"
// @Router /api/servers/{id}/backup/{backupId} [get]
// @Security OAuth2Application[server.backup.view]
func getBackup(c *gin.Context) {
	server := getServerFromGin(c)
	db := middleware.GetDatabase(c)
	bs := &services.Backup{DB: db}
	backupId, err := cast.ToUintE(c.Param("backupId"))
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	records, err := bs.Get(server.Identifier, backupId)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	c.JSON(http.StatusOK, records)
}

// @Summary Create backup
// @Description Creates a full backup of the server
// @Success 204 {object} nil
// @Param id path string true "Server ID"
// @Query name query string true "name of the backup"
// @Router /api/servers/{id}/backup/create [post]
// @Security OAuth2Application[server.backup.create]
func createBackup(c *gin.Context) {
	server := getServerFromGin(c)
	db := middleware.GetDatabase(c)
	ns := &services.Node{DB: db}
	bs := &services.Backup{DB: db}
	name := strings.TrimSpace(c.Query("name"))
	node := &server.Node

	if c.Query("automaticVps") != "" {
		response.HandleError(c, errors.New("automatic backup mode is reserved for the scheduler"), http.StatusBadRequest)
		return
	}
	if name == "" {
		response.HandleError(c, pufferpanel.ErrFieldRequired("name"), http.StatusBadRequest)
		return
	}

	if server.BackupLimit > 0 {
		var count int64
		if err := db.Model(&models.Backup{}).Where("server_id = ?", server.Identifier).Count(&count).Error; response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
		if count >= int64(server.BackupLimit) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "backup limit reached"})
			return
		}
	}

	resolvedPath := "/daemon/server/" + strings.TrimPrefix(c.Request.URL.Path, "/api/servers/")
	if c.Request.URL.RawQuery != "" {
		resolvedPath += "?" + c.Request.URL.RawQuery
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), services.NodeCallTimeout)
	defer cancel()
	callResponse, err := ns.CallNodeWithContext(ctx, node, c.Request.Method, resolvedPath, c.Request.Body, c.Request.Header)
	defer utils.CloseResponse(callResponse)
	if callResponse == nil || callResponse.StatusCode == 0 {
		if err == nil {
			err = errors.New("node returned no response while creating backup")
		}
		response.HandleError(c, err, http.StatusBadGateway)
		return
	}
	if response.HandleError(c, err, http.StatusBadGateway) {
		return
	}

	if callResponse.StatusCode < http.StatusOK || callResponse.StatusCode >= http.StatusMultipleChoices {
		newHeaders := cleanHttpReturnErrors(callResponse.Header)
		c.DataFromReader(callResponse.StatusCode, callResponse.ContentLength, callResponse.Header.Get("Content-Type"), callResponse.Body, newHeaders)
		c.Abort()
		return
	}

	responseData := &pufferpanel.ServerBackupResponse{}
	err = json.NewDecoder(callResponse.Body).Decode(responseData)
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	backup := &models.Backup{Name: name, FileName: responseData.BackupFileName, ServerID: server.Identifier}
	err = bs.Create(backup)
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	c.Status(http.StatusNoContent)
}

func updateServerMetadata(c *gin.Context) {
	server := getServerFromGin(c)
	var metadata struct {
		Notes string  `json:"notes"`
		Tags  string  `json:"tags"`
		Icon  *string `json:"icon"`
	}
	if err := c.ShouldBindJSON(&metadata); response.HandleError(c, err, http.StatusBadRequest) {
		return
	}
	if len(metadata.Notes) > 2000 || len(metadata.Tags) > 255 || metadata.Icon != nil && !validServerIcon(*metadata.Icon) {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	server.Notes = metadata.Notes
	server.Tags = metadata.Tags
	if metadata.Icon != nil {
		server.Icon = strings.TrimSpace(*metadata.Icon)
	}
	if err := (&services.Server{DB: middleware.GetDatabase(c)}).Update(server); response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	c.Status(http.StatusNoContent)
}

func validServerIcon(icon string) bool {
	if len(icon) > 64 {
		return false
	}
	for _, character := range icon {
		if !(character >= 'a' && character <= 'z') && !(character >= 'A' && character <= 'Z') && !(character >= '0' && character <= '9') && character != '-' {
			return false
		}
	}
	return true
}

func updateAutomaticBackup(c *gin.Context) {
	server := getServerFromGin(c)
	var settings struct {
		Enabled       bool `json:"enabled"`
		Retention     uint `json:"retention"`
		IntervalHours uint `json:"intervalHours"`
	}
	if err := c.ShouldBindJSON(&settings); response.HandleError(c, err, http.StatusBadRequest) {
		return
	}
	if settings.Retention == 0 || settings.Retention > 168 {
		response.HandleError(c, pufferpanel.ErrFieldNotBetween("retention", 1, 168), http.StatusBadRequest)
		return
	}
	if settings.IntervalHours == 0 {
		settings.IntervalHours = 24
	}
	if settings.IntervalHours > 168 {
		response.HandleError(c, pufferpanel.ErrFieldNotBetween("intervalHours", 1, 168), http.StatusBadRequest)
		return
	}
	server.AutoBackupEnabled = settings.Enabled
	server.AutoBackupRetention = settings.Retention
	server.AutoBackupInterval = settings.IntervalHours
	if err := (&services.Server{DB: middleware.GetDatabase(c)}).Update(server); response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	c.Status(http.StatusNoContent)
}

// @Summary Delete backup
// @Description Removes the backup and its associated file
// @Success 204 {object} nil
// @Param id path string true "Server ID"
// @Param backupId path string true "Backup ID"
// @Router /api/servers/{id}/backup/delete/{backupId} [delete]
// @Security OAuth2Application[server.backup.delete]
func deleteBackup(c *gin.Context) {
	server := getServerFromGin(c)
	db := middleware.GetDatabase(c)
	ns := &services.Node{DB: db}
	bs := &services.Backup{DB: db}
	node := &server.Node

	backupId, err := cast.ToUintE(c.Param("backupId"))
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	backup, err := bs.Get(server.Identifier, backupId)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	if backup == nil {
		c.Status(http.StatusNotFound)
		return
	}

	resolvedPath := "/daemon/server/" + server.Identifier + "/backup" + "?fileName=" + backup.FileName

	callResponse, err := ns.CallNode(node, "DELETE", resolvedPath, nil, nil)
	defer utils.CloseResponse(callResponse)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	if callResponse == nil {
		response.HandleError(c, errors.New("node returned no response while deleting backup"), http.StatusBadGateway)
		return
	}
	if callResponse.StatusCode < http.StatusOK || callResponse.StatusCode >= http.StatusMultipleChoices {
		newHeaders := cleanHttpReturnErrors(callResponse.Header)

		c.DataFromReader(callResponse.StatusCode, callResponse.ContentLength, callResponse.Header.Get("Content-Type"), callResponse.Body, newHeaders)
		c.Abort()
		return
	}

	err = bs.Delete(backupId)
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	c.Status(http.StatusNoContent)
}

// @Summary Restore backup
// @Description Removes all exisiting files and restores the server to the state of the backup
// @Success 204 {object} nil
// @Param id path string true "Server ID"
// @Param backupId path string true "Backup ID"
// @Router /api/servers/{id}/backup/restore/{backupId} [post]
// @Security OAuth2Application[server.backup.restore]
func restoreBackup(c *gin.Context) {
	server := getServerFromGin(c)
	db := middleware.GetDatabase(c)
	ns := &services.Node{DB: db}
	bs := &services.Backup{DB: db}
	node := &server.Node

	backupId, err := cast.ToUintE(c.Param("backupId"))
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	backup, err := bs.Get(server.Identifier, backupId)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	if backup == nil {
		c.Status(http.StatusNotFound)
		return
	}

	resolvedPath := "/daemon/server/" + server.Identifier + "/backup/restore" + "?fileName=" + backup.FileName

	callResponse, err := ns.CallNode(node, "POST", resolvedPath, nil, nil)
	defer utils.CloseResponse(callResponse)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	if callResponse == nil {
		response.HandleError(c, errors.New("node returned no response while restoring backup"), http.StatusBadGateway)
		return
	}
	if callResponse.StatusCode < http.StatusOK || callResponse.StatusCode >= http.StatusMultipleChoices {
		newHeaders := cleanHttpReturnErrors(callResponse.Header)

		c.DataFromReader(callResponse.StatusCode, callResponse.ContentLength, callResponse.Header.Get("Content-Type"), callResponse.Body, newHeaders)
		c.Abort()
		return
	}

	c.Status(http.StatusNoContent)
}

// @Summary Download backup
// @Description Download a server backup
// @Success 204 {object} nil
// @Param id path string true "Server ID"
// @Param backupId path string true "Backup ID"
// @Router /api/servers/{id}/backup/download/{backupId} [get]
// @Security OAuth2Application[server.backup.restore]
func downloadBackup(c *gin.Context) {
	server := getServerFromGin(c)
	db := middleware.GetDatabase(c)
	ns := &services.Node{DB: db}
	bs := &services.Backup{DB: db}
	node := &server.Node

	backupId, err := cast.ToUintE(c.Param("backupId"))
	if response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	backup, err := bs.Get(server.Identifier, backupId)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	if backup == nil {
		c.Status(http.StatusNotFound)
		return
	}

	resolvedPath := "/daemon/server/" + server.Identifier + "/backup/download" + "?fileName=" + backup.FileName

	callResponse, err := ns.CallNode(node, "GET", resolvedPath, nil, nil)
	defer utils.CloseResponse(callResponse)
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}
	if callResponse == nil {
		response.HandleError(c, errors.New("node returned no response while downloading backup"), http.StatusBadGateway)
		return
	}

	newHeaders := cleanHttpReturnErrors(callResponse.Header)

	c.DataFromReader(callResponse.StatusCode, callResponse.ContentLength, callResponse.Header.Get("Content-Type"), callResponse.Body, newHeaders)
}

func getFromData(variables map[string]pufferpanel.Variable, key string) (result interface{}, exists bool) {
	for k, v := range variables {
		if k == key {
			return v.Value, true
		}
	}
	return nil, false
}

func getFromDataOrDefault(variables map[string]pufferpanel.Variable, key string, val interface{}) (interface{}, error) {
	res, exists := getFromData(variables, key)

	if exists {
		return utils.Convert(res, val)
	}

	return val, nil
}

func proxyServerRequest(c *gin.Context) {
	db := middleware.GetDatabase(c)
	ns := &services.Node{DB: db}

	resolvedPath := "/daemon/server/" + strings.TrimPrefix(c.Request.URL.Path, "/api/servers/")
	if c.Request.URL.RawQuery != "" {
		resolvedPath += "?" + c.Request.URL.RawQuery
	}

	user := c.MustGet("user").(*models.User)
	server := c.MustGet("server").(*models.Server)
	node := &server.Node

	ts, err := services.NewTokenService()
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	token, err := ts.GenerateRequest()
	if response.HandleError(c, err, http.StatusInternalServerError) {
		return
	}

	//switch to our token for auth
	c.Request.Header.Set("Authorization", "Bearer "+token)

	if c.IsWebsocket() {
		//for websocket, nuke the query params to avoid trying to escalate
		resolvedPath = strings.SplitN(resolvedPath, "?", 2)[0]
		if !strings.HasPrefix(resolvedPath, "/") {
			resolvedPath = "/" + resolvedPath
		}

		permService := &services.Permission{DB: db}
		perms, err := permService.GetForUserAndServer(user.ID, server.Identifier)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}

		allScopes := perms.Scopes

		perms, err = permService.GetForUserAndServer(user.ID, "")
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}

		allScopes = append(allScopes, perms.Scopes...)

		//add the params we can grant for this request
		var params []string
		if scopes.ContainsScope(allScopes, scopes.ScopeServerConsole) {
			params = append(params, "console")
		}
		if scopes.ContainsScope(allScopes, scopes.ScopeServerStatus) {
			params = append(params, "status")
		}
		if scopes.ContainsScope(allScopes, scopes.ScopeServerStats) {
			params = append(params, "stats")
		}
		resolvedPath = resolvedPath + "?" + strings.Join(params, "&")

		proxySocketRequest(c, resolvedPath, ns, node)
	} else {
		proxyHttpRequest(c, resolvedPath, ns, node)
	}

	c.Abort()
}

const maxPluginDownloadSize = 64 * 1024 * 1024
const modrinthAPIBase = "https://api.modrinth.com/v2"
const modrinthPlayitProjectID = "og7kbNBC"
const modrinthPlayitProjectSlug = "playit-companion"

var playitPluginFilenamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,196}\.jar$`)

func shouldInstallPlayitPlugin(serverType, launcher string) bool {
	if serverType != "minecraft-java" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(launcher)) {
	case "paper", "purpur", "pufferfish", "spigot":
		return true
	default:
		return false
	}
}

func playitPluginInstallOperations(pluginURL, filename string) []pufferpanel.ConditionalMetadataType {
	return []pufferpanel.ConditionalMetadataType{
		{MetadataType: pufferpanel.MetadataType{Type: "mkdir", Metadata: map[string]interface{}{"target": "plugins"}}},
		{MetadataType: pufferpanel.MetadataType{Type: "download", Metadata: map[string]interface{}{"files": []string{pluginURL}}}},
		{MetadataType: pufferpanel.MetadataType{Type: "move", Metadata: map[string]interface{}{"source": filename, "target": "plugins/" + filename}}},
	}
}

func getPlayitPluginAsset(gameVersion string) (string, string, error) {
	versionFilter := gameVersion
	if strings.EqualFold(versionFilter, "latest") {
		versionFilter = ""
	}
	endpoint, _ := url.Parse(modrinthAPIBase + "/project/" + modrinthPlayitProjectID + "/version")
	params := endpoint.Query()
	params.Set("loaders", `["paper","purpur","spigot","bukkit"]`)
	if versionFilter != "" {
		encodedVersion, _ := json.Marshal([]string{versionFilter})
		params.Set("game_versions", string(encodedVersion))
	}
	params.Set("featured", "true")
	params.Set("include_changelog", "false")
	endpoint.RawQuery = params.Encode()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return "", "", err
	}
	request.Header.Set("User-Agent", "PufferPanel/3 plugin manager")
	remoteResponse, err := pufferpanel.Http().Do(request)
	if err != nil {
		return "", "", err
	}
	defer utils.CloseResponse(remoteResponse)
	if remoteResponse.StatusCode != http.StatusOK {
		return "", "", errors.New("Playit plugin catalogue is unavailable")
	}
	var versions []struct {
		VersionNumber string   `json:"version_number"`
		GameVersions  []string `json:"game_versions"`
		Loaders       []string `json:"loaders"`
		Files         []struct {
			URL      string `json:"url"`
			Filename string `json:"filename"`
			Primary  bool   `json:"primary"`
		} `json:"files"`
	}
	if err = json.NewDecoder(remoteResponse.Body).Decode(&versions); err != nil {
		return "", "", err
	}
	pluginURL, filename, _ := selectBestModrinthPluginVersion(versions, versionFilter)
	parsedURL, err := url.Parse(pluginURL)
	if err != nil || parsedURL.Scheme != "https" || !strings.EqualFold(parsedURL.Hostname(), "cdn.modrinth.com") ||
		!playitPluginFilenamePattern.MatchString(filename) || filepath.Base(parsedURL.Path) != filename {
		return "", "", errors.New("no compatible Playit plugin version was found")
	}
	return pluginURL, filename, nil
}

type pluginDownloadRequest struct {
	URL string `json:"url"`
}

func normalizeModrinthQuery(query string) string {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(strings.ToLower(trimmed), "playit") {
		return "playit companion"
	}
	return trimmed
}

func selectBestModrinthPluginVersion(versions []struct {
	VersionNumber string   `json:"version_number"`
	GameVersions  []string `json:"game_versions"`
	Loaders       []string `json:"loaders"`
	Files         []struct {
		URL      string `json:"url"`
		Filename string `json:"filename"`
		Primary  bool   `json:"primary"`
	} `json:"files"`
}, requestedGameVersion string) (string, string, string) {
	preferredLoaders := []string{"paper", "purpur", "spigot", "bukkit"}
	preferredProject := strings.EqualFold(requestedGameVersion, "")

	for _, version := range versions {
		if requestedGameVersion != "" && !containsString(version.GameVersions, requestedGameVersion) {
			continue
		}
		if !containsAnyLoader(version.Loaders, preferredLoaders) {
			continue
		}
		if !preferredProject && !containsString(version.GameVersions, requestedGameVersion) {
			continue
		}
		for _, file := range version.Files {
			if file.Primary || len(version.Files) == 1 {
				return file.URL, file.Filename, version.VersionNumber
			}
		}
	}

	for _, version := range versions {
		if requestedGameVersion != "" && !containsString(version.GameVersions, requestedGameVersion) {
			continue
		}
		for _, file := range version.Files {
			if file.Primary || len(version.Files) == 1 {
				return file.URL, file.Filename, version.VersionNumber
			}
		}
	}

	return "", "", ""
}

func containsString(values []string, needle string) bool {
	for _, value := range values {
		if strings.EqualFold(value, needle) {
			return true
		}
	}
	return false
}

func containsAnyLoader(loaders []string, preferred []string) bool {
	loaderSet := make(map[string]struct{}, len(loaders))
	for _, loader := range loaders {
		loaderSet[strings.ToLower(strings.TrimSpace(loader))] = struct{}{}
	}
	for _, preferredLoader := range preferred {
		if _, ok := loaderSet[strings.ToLower(strings.TrimSpace(preferredLoader))]; ok {
			return true
		}
	}
	return false
}

func searchModrinthPlugins(c *gin.Context) {
	query := strings.TrimSpace(c.Query("query"))
	if query == "" || len(query) > 100 {
		response.HandleError(c, errors.New("a plugin search query of up to 100 characters is required"), http.StatusBadRequest)
		return
	}
	query = normalizeModrinthQuery(query)
	endpoint, _ := url.Parse(modrinthAPIBase + "/search")
	params := endpoint.Query()
	params.Set("query", query)
	params.Set("limit", "12")
	params.Set("index", "downloads")
	params.Set("facets", `[["all_project_types:plugin"]]`)
	endpoint.RawQuery = params.Encode()
	request, _ := http.NewRequest(http.MethodGet, endpoint.String(), nil)
	request.Header.Set("User-Agent", "PufferPanel/3 plugin manager")
	remoteResponse, err := pufferpanel.Http().Do(request)
	defer utils.CloseResponse(remoteResponse)
	if (remoteResponse == nil || remoteResponse.StatusCode != http.StatusOK) && response.HandleError(c, err, http.StatusBadGateway) {
		return
	}
	if remoteResponse.StatusCode != http.StatusOK {
		response.HandleError(c, errors.New("plugin catalogue is unavailable"), http.StatusBadGateway)
		return
	}
	c.DataFromReader(http.StatusOK, remoteResponse.ContentLength, "application/json", remoteResponse.Body, nil)
}

func getModrinthPluginVersion(c *gin.Context) {
	projectID := c.Param("projectId")
	requestedGameVersion := strings.TrimSpace(c.Query("gameVersion"))
	if strings.EqualFold(projectID, modrinthPlayitProjectID) || strings.EqualFold(projectID, modrinthPlayitProjectSlug) || strings.Contains(strings.ToLower(projectID), "playit") {
		projectID = modrinthPlayitProjectID
	}
	endpoint, _ := url.Parse(modrinthAPIBase + "/project/" + url.PathEscape(projectID) + "/version")
	params := endpoint.Query()
	params.Set("loaders", `["paper","purpur","spigot","bukkit"]`)
	if requestedGameVersion != "" {
		params.Set("game_versions", "[\""+requestedGameVersion+"\"]")
	}
	params.Set("featured", "true")
	params.Set("include_changelog", "false")
	endpoint.RawQuery = params.Encode()
	request, _ := http.NewRequest(http.MethodGet, endpoint.String(), nil)
	request.Header.Set("User-Agent", "PufferPanel/3 plugin manager")
	remoteResponse, err := pufferpanel.Http().Do(request)
	defer utils.CloseResponse(remoteResponse)
	if (remoteResponse == nil || remoteResponse.StatusCode != http.StatusOK) && response.HandleError(c, err, http.StatusBadGateway) {
		return
	}
	if remoteResponse.StatusCode != http.StatusOK {
		response.HandleError(c, errors.New("plugin version is unavailable"), http.StatusBadGateway)
		return
	}
	var versions []struct {
		VersionNumber string   `json:"version_number"`
		GameVersions  []string `json:"game_versions"`
		Loaders       []string `json:"loaders"`
		Files         []struct {
			URL      string `json:"url"`
			Filename string `json:"filename"`
			Primary  bool   `json:"primary"`
		} `json:"files"`
	}
	if err = json.NewDecoder(remoteResponse.Body).Decode(&versions); response.HandleError(c, err, http.StatusBadGateway) {
		return
	}
	if fileURL, fileName, versionNumber := selectBestModrinthPluginVersion(versions, requestedGameVersion); fileURL != "" {
		c.JSON(http.StatusOK, gin.H{"url": fileURL, "filename": fileName, "version": versionNumber})
		return
	}
	response.HandleError(c, errors.New("no compatible plugin version was found"), http.StatusNotFound)
}

// downloadPlugin downloads a Java plugin from a public HTTPS URL directly to the
// server's plugins directory. This avoids browser CORS restrictions while the
// host and file checks prevent it being used as an arbitrary file proxy.
func downloadPlugin(c *gin.Context) {
	request := &pluginDownloadRequest{}
	if err := c.ShouldBindJSON(request); response.HandleError(c, err, http.StatusBadRequest) {
		return
	}

	pluginURL, err := url.ParseRequestURI(request.URL)
	if err != nil || pluginURL.Scheme != "https" || pluginURL.Hostname() == "" {
		response.HandleError(c, errors.New("a public HTTPS plugin URL is required"), http.StatusBadRequest)
		return
	}
	if !isPublicPluginHost(pluginURL.Hostname()) {
		response.HandleError(c, errors.New("plugin URL must resolve to a public address"), http.StatusBadRequest)
		return
	}

	fileName := filepath.Base(pluginURL.Path)
	if fileName == "." || fileName == "/" || !strings.HasSuffix(strings.ToLower(fileName), ".jar") {
		response.HandleError(c, errors.New("plugin URL must point to a .jar file"), http.StatusBadRequest)
		return
	}

	server := getServerFromGin(c)
	nodeService := &services.Node{DB: middleware.GetDatabase(c)}
	folderResponse, err := nodeService.CallNode(&server.Node, http.MethodPut, "/daemon/server/"+server.Identifier+"/file/plugins?folder=true", nil, http.Header{})
	defer utils.CloseResponse(folderResponse)
	if (folderResponse == nil || folderResponse.StatusCode == 0) && response.HandleError(c, err, http.StatusBadGateway) {
		return
	}
	if folderResponse.StatusCode < http.StatusOK || folderResponse.StatusCode >= http.StatusMultipleChoices {
		response.HandleError(c, errors.New("node could not create the plugins directory"), http.StatusBadGateway)
		return
	}

	client := &http.Client{
		Timeout: 90 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	remoteResponse, err := client.Get(pluginURL.String())
	if response.HandleError(c, err, http.StatusBadGateway) {
		return
	}
	defer utils.CloseResponse(remoteResponse)
	if remoteResponse.StatusCode < http.StatusOK || remoteResponse.StatusCode >= http.StatusMultipleChoices {
		response.HandleError(c, errors.New("plugin download returned an unsuccessful status"), http.StatusBadGateway)
		return
	}
	if remoteResponse.ContentLength > maxPluginDownloadSize {
		response.HandleError(c, errors.New("plugin file is larger than 64 MiB"), http.StatusRequestEntityTooLarge)
		return
	}

	contents, err := io.ReadAll(io.LimitReader(remoteResponse.Body, maxPluginDownloadSize+1))
	if response.HandleError(c, err, http.StatusBadGateway) {
		return
	}
	if len(contents) > maxPluginDownloadSize {
		response.HandleError(c, errors.New("plugin file is larger than 64 MiB"), http.StatusRequestEntityTooLarge)
		return
	}

	headers := http.Header{"Content-Type": []string{"application/java-archive"}}
	nodeResponse, err := nodeService.CallNode(&server.Node, http.MethodPut, "/daemon/server/"+server.Identifier+"/file/plugins/"+url.PathEscape(fileName), io.NopCloser(bytes.NewReader(contents)), headers)
	defer utils.CloseResponse(nodeResponse)
	if (nodeResponse == nil || nodeResponse.StatusCode == 0) && response.HandleError(c, err, http.StatusBadGateway) {
		return
	}
	if nodeResponse.StatusCode < http.StatusOK || nodeResponse.StatusCode >= http.StatusMultipleChoices {
		response.HandleError(c, errors.New("node could not save the plugin"), http.StatusBadGateway)
		return
	}
	c.Status(http.StatusNoContent)
}

func isPublicPluginHost(host string) bool {
	addresses, err := net.LookupIP(host)
	if err != nil || len(addresses) == 0 {
		return false
	}
	for _, address := range addresses {
		if address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsLinkLocalMulticast() || address.IsUnspecified() {
			return false
		}
	}
	return true
}

func proxyHttpRequest(c *gin.Context, path string, ns *services.Node, node *models.Node) {
	if node.IsLocal() {
		var err error
		c.Request.URL, err = url.Parse("http://localhost:8080" + path)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}

		pufferpanel.Engine.Handler().ServeHTTP(c.Writer, c.Request)
	} else {
		callResponse, err := ns.CallNode(node, c.Request.Method, path, c.Request.Body, c.Request.Header)
		defer utils.CloseResponse(callResponse)

		if (callResponse == nil || callResponse.StatusCode == 0) && response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}

		newHeaders := cleanHttpReturnErrors(callResponse.Header)

		c.DataFromReader(callResponse.StatusCode, callResponse.ContentLength, callResponse.Header.Get("Content-Type"), callResponse.Body, newHeaders)
	}
}

func cleanHttpReturnErrors(currentHeaders http.Header) map[string]string {
	//Even though apache isn't going to be in place, we can't set certain headers
	newHeaders := make(map[string]string)
	for k, v := range currentHeaders {
		switch k {
		case "Transfer-Encoding":
		case "Content-Type":
		case "Content-Length":
			continue
		default:
			newHeaders[k] = strings.Join(v, ", ")
		}
	}
	return newHeaders
}

func proxySocketRequest(c *gin.Context, path string, ns *services.Node, node *models.Node) {
	if node.IsLocal() {
		//have gin handle the request again, but send it to daemon instead
		//c.Request.URL.Path = path
		addr, err := url.Parse(path)
		if response.HandleError(c, err, http.StatusInternalServerError) {
			return
		}
		c.Request.URL = addr
		pufferpanel.Engine.HandleContext(c)
	} else {
		err := ns.OpenSocket(node, path, c.Writer, c.Request)
		response.HandleError(c, err, http.StatusInternalServerError)
	}
	c.Abort()
}

func getServerFromGin(c *gin.Context) *models.Server {
	return c.MustGet("server").(*models.Server)
}
