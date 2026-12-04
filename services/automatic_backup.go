package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/pufferpanel/pufferpanel/v3"
	"github.com/pufferpanel/pufferpanel/v3/database"
	"github.com/pufferpanel/pufferpanel/v3/logging"
	"github.com/pufferpanel/pufferpanel/v3/models"
	"github.com/pufferpanel/pufferpanel/v3/utils"
	"gorm.io/gorm"
)

// StartAutomaticBackups checks enabled servers hourly and creates backups when
// their configured interval has elapsed. Deployments should run a single panel.
func StartAutomaticBackups() {
	go func() {
		RunAutomaticBackups()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			RunAutomaticBackups()
		}
	}()
}

func RunAutomaticBackups() {
	db, err := database.GetConnection()
	if err != nil {
		logging.Error.Printf("automatic backups: %s", err)
		return
	}
	var servers []*models.Server
	if err = db.Preload("Node").Where("auto_backup_enabled = ?", true).Find(&servers).Error; err != nil {
		logging.Error.Printf("automatic backups: %s", err)
		return
	}
	for _, server := range servers {
		runAutomaticBackup(db, server)
	}
}

func runAutomaticBackup(db *gorm.DB, server *models.Server) {
	var lastBackup models.Backup
	err := db.Where("server_id = ? AND name LIKE ?", server.Identifier, "Automatic %").Order("created_at DESC").First(&lastBackup).Error
	if err == nil {
		state, stateErr := automaticBackupState(db, server, lastBackup.FileName)
		if stateErr != nil {
			logging.Error.Printf("automatic backup status for %s failed: %s", server.Identifier, stateErr)
			return
		}
		due, dueErr := automaticBackupShouldRun(state, lastBackup.CreatedAt, time.Now(), server.AutoBackupInterval)
		if dueErr != nil {
			logging.Error.Printf("automatic backup status for %s: %s", server.Identifier, dueErr)
			return
		}
		if !due {
			if state == "complete" {
				pruneAutomaticBackups(db, server)
			}
			return
		}
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logging.Error.Printf("automatic backup lookup for %s failed: %s", server.Identifier, err)
		return
	}
	ns := &Node{DB: db}
	ctx, cancel := context.WithTimeout(context.Background(), NodeCallTimeout)
	defer cancel()
	path := "/daemon/server/" + server.Identifier + "/backup/create"
	if server.Type == "hypervm" {
		path += "?automaticVps=true"
	}
	response, err := ns.CallNodeWithContext(ctx, &server.Node, http.MethodPost, path, nil, nil)
	defer utils.CloseResponse(response)
	if err != nil || response == nil {
		logging.Error.Printf("automatic backup for %s failed: %v", server.Identifier, err)
		return
	}
	if response.StatusCode != http.StatusOK {
		logging.Error.Printf("automatic backup for %s failed with status %d", server.Identifier, response.StatusCode)
		return
	}
	var result pufferpanel.ServerBackupResponse
	if err = json.NewDecoder(response.Body).Decode(&result); err != nil {
		logging.Error.Printf("automatic backup for %s could not be decoded: %s", server.Identifier, err)
		return
	}
	backup := &models.Backup{ServerID: server.Identifier, FileName: result.BackupFileName, Name: "Automatic " + time.Now().Format("2006-01-02 15:04")}
	if err = (&Backup{DB: db}).Create(backup); err != nil {
		logging.Error.Printf("automatic backup for %s could not be saved: %s", server.Identifier, err)
		return
	}
	pruneAutomaticBackups(db, server)
}

func automaticBackupState(db *gorm.DB, server *models.Server, fileName string) (string, error) {
	data, err := json.Marshal(map[string][]string{"files": {fileName}})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), NodeCallTimeout)
	defer cancel()
	headers := http.Header{"Content-Type": []string{"application/json"}}
	result, err := (&Node{DB: db}).CallNodeWithContext(ctx, &server.Node, http.MethodPost, "/daemon/server/"+server.Identifier+"/backup/status", io.NopCloser(bytes.NewReader(data)), headers)
	defer utils.CloseResponse(result)
	if err != nil {
		return "", err
	}
	if result == nil || result.StatusCode != http.StatusOK {
		return "", errors.New("node could not report backup status")
	}
	var statuses map[string]string
	if err := json.NewDecoder(result.Body).Decode(&statuses); err != nil {
		return "", err
	}
	if statuses[fileName] == "" {
		return "", errors.New("node omitted backup status")
	}
	return statuses[fileName], nil
}

func automaticBackupDue(lastBackup, now time.Time, intervalHours uint) bool {
	if lastBackup.IsZero() {
		return true
	}
	if intervalHours == 0 {
		intervalHours = 24
	}
	return now.Sub(lastBackup) >= time.Duration(intervalHours)*time.Hour
}

func automaticBackupShouldRun(state string, lastBackup, now time.Time, intervalHours uint) (bool, error) {
	switch state {
	case "pending":
		return false, nil
	case "failed":
		return true, nil
	case "complete":
		return automaticBackupDue(lastBackup, now, intervalHours), nil
	default:
		return false, errors.New("unknown backup status: " + state)
	}
}

func pruneAutomaticBackups(db *gorm.DB, server *models.Server) {
	retention := server.AutoBackupRetention
	if retention == 0 {
		retention = 24
	}
	var backups []models.Backup
	if err := db.Where("server_id = ? AND name LIKE ?", server.Identifier, "Automatic %").Order("created_at DESC").Find(&backups).Error; err != nil {
		logging.Error.Printf("automatic backup pruning for %s failed: %s", server.Identifier, err)
		return
	}
	if uint(len(backups)) <= retention {
		return
	}
	ns := &Node{DB: db}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	check, err := ns.CallNodeWithContext(ctx, &server.Node, http.MethodGet,
		"/daemon/server/"+server.Identifier+"/backup/verify?fileName="+url.QueryEscape(backups[0].FileName), nil, nil)
	if err != nil || check == nil {
		utils.CloseResponse(check)
		logging.Error.Printf("automatic backup validation for %s failed: %v", server.Identifier, err)
		return
	}
	status := check.StatusCode
	utils.CloseResponse(check)
	if status != http.StatusNoContent {
		logging.Error.Printf("automatic backup validation for %s returned status %d; retaining previous backups", server.Identifier, status)
		return
	}
	for index := retention; index < uint(len(backups)); index++ {
		backup := backups[index]
		response, err := ns.CallNode(&server.Node, http.MethodDelete, "/daemon/server/"+server.Identifier+"/backup?fileName="+url.QueryEscape(backup.FileName), nil, nil)
		utils.CloseResponse(response)
		if err != nil || response == nil || response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			logging.Error.Printf("automatic backup pruning for %s failed: %v", server.Identifier, err)
			continue
		}
		if err = db.Delete(&backup).Error; err != nil {
			logging.Error.Printf("automatic backup record pruning for %s failed: %s", server.Identifier, err)
		}
	}
}
