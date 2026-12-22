package web

import (
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"device-fleet-console/internal/store"

	"github.com/gin-gonic/gin"
)

type Device struct {
	ID              int64  `json:"id"`
	Serial          string `json:"serial"`
	Model           string `json:"model"`
	SiteCode        string `json:"siteCode"`
	SiteName        string `json:"siteName"`
	FirmwareVersion string `json:"firmwareVersion"`
	Status          string `json:"status"`
	NetworkIsolated bool   `json:"networkIsolated"`
	IsolationReason string `json:"isolationReason"`
	LastSeen        string `json:"lastSeen"`
	KeyRotatedAt    string `json:"keyRotatedAt"`
	Online          bool   `json:"online"`
}

type Command struct {
	ID          int64  `json:"id"`
	Serial      string `json:"serial"`
	Command     string `json:"command"`
	RequestedBy string `json:"requestedBy"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
}

const deviceColumns = `d.id, d.serial, d.model, s.code, s.name, d.firmware_version, d.status, d.network_isolated, d.isolation_reason, d.last_seen, d.key_rotated_at`

func scanDevice(row interface{ Scan(...any) error }, offlineAfter time.Duration) (Device, error) {
	var d Device
	var isolated int
	err := row.Scan(&d.ID, &d.Serial, &d.Model, &d.SiteCode, &d.SiteName, &d.FirmwareVersion, &d.Status, &isolated, &d.IsolationReason, &d.LastSeen, &d.KeyRotatedAt)
	if err != nil {
		return d, err
	}
	d.NetworkIsolated = isolated == 1
	if seen, err := time.Parse(time.RFC3339, d.LastSeen); err == nil {
		d.Online = d.Status == "active" && time.Since(seen) <= offlineAfter
	}
	return d, nil
}

func (s *Server) offlineThreshold() time.Duration {
	var value string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'offline_after_minutes'`).Scan(&value); err != nil {
		return 30 * time.Minute
	}
	minutes, err := strconv.Atoi(value)
	if err != nil {
		return 30 * time.Minute
	}
	return time.Duration(minutes) * time.Minute
}

func (s *Server) loadDevices() ([]Device, error) {
	threshold := s.offlineThreshold()
	rows, err := s.db.Query(`SELECT ` + deviceColumns + ` FROM devices d JOIN sites s ON s.id = d.site_id ORDER BY d.serial`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	devices := []Device{}
	for rows.Next() {
		d, err := scanDevice(rows, threshold)
		if err != nil {
			return nil, err
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}

func (s *Server) loadCommands(where string, args ...any) ([]Command, error) {
	rows, err := s.db.Query(`SELECT c.id, d.serial, c.command, c.requested_by, c.status, c.created_at FROM device_commands c JOIN devices d ON d.id = c.device_id `+where+` ORDER BY c.id DESC LIMIT 20`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	commands := []Command{}
	for rows.Next() {
		var cmd Command
		if err := rows.Scan(&cmd.ID, &cmd.Serial, &cmd.Command, &cmd.RequestedBy, &cmd.Status, &cmd.CreatedAt); err != nil {
			return nil, err
		}
		commands = append(commands, cmd)
	}
	return commands, rows.Err()
}

func (s *Server) dashboard(c *gin.Context) {
	devices, err := s.loadDevices()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load devices"})
		return
	}
	commands, err := s.loadCommands("")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load commands"})
		return
	}
	offline := []Device{}
	online, isolated := 0, 0
	for _, d := range devices {
		if d.NetworkIsolated {
			isolated++
		}
		if d.Online {
			online++
		} else if d.Status == "active" {
			offline = append(offline, d)
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"totalDevices":        len(devices),
		"onlineDevices":       online,
		"offlineDevices":      offline,
		"isolatedDevices":     isolated,
		"offlineAfterMinutes": int(s.offlineThreshold().Minutes()),
		"recentCommands":      commands,
	})
}

func (s *Server) listDevices(c *gin.Context) {
	devices, err := s.loadDevices()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load devices"})
		return
	}
	c.JSON(http.StatusOK, devices)
}

func (s *Server) getDevice(c *gin.Context) {
	threshold := s.offlineThreshold()
	row := s.db.QueryRow(`SELECT `+deviceColumns+` FROM devices d JOIN sites s ON s.id = d.site_id WHERE d.serial = ?`, c.Param("serial"))
	device, err := scanDevice(row, threshold)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load device"})
		return
	}
	commands, err := s.loadCommands("WHERE d.id = ?", device.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load commands"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"device": device, "commands": commands})
}

type commandRequest struct {
	RequestedBy string `json:"requestedBy"`
}

func (s *Server) rebootDevice(c *gin.Context) {
	serial := c.Param("serial")
	var req commandRequest
	_ = c.ShouldBindJSON(&req)
	var deviceID int64
	if err := s.db.QueryRow(`SELECT id FROM devices WHERE serial = ? AND status = 'active'`, serial).Scan(&deviceID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "active device not found"})
		return
	}
	res, err := s.db.Exec(`INSERT INTO device_commands (device_id, command, requested_by, status, created_at) VALUES (?, 'reboot', ?, 'queued', ?)`, deviceID, req.RequestedBy, store.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not queue reboot"})
		return
	}
	id, _ := res.LastInsertId()
	c.JSON(http.StatusAccepted, gin.H{"commandId": id, "serial": serial, "command": "reboot", "status": "queued"})
}
