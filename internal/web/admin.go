package web

import (
	"net/http"
	"strconv"
	"strings"

	"device-fleet-console/internal/store"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type userRow struct {
	ID        int64  `json:"id"`
	Email     string `json:"email"`
	FullName  string `json:"fullName"`
	Role      string `json:"role"`
	CreatedAt string `json:"createdAt"`
}

func (s *Server) listUsers(c *gin.Context) {
	rows, err := s.db.Query(`SELECT id, email, full_name, role, created_at FROM users ORDER BY id`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load users"})
		return
	}
	defer rows.Close()
	users := []userRow{}
	for rows.Next() {
		var u userRow
		if err := rows.Scan(&u.ID, &u.Email, &u.FullName, &u.Role, &u.CreatedAt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load users"})
			return
		}
		users = append(users, u)
	}
	c.JSON(http.StatusOK, users)
}

type createUserRequest struct {
	Email    string `json:"email"`
	FullName string `json:"fullName"`
	Role     string `json:"role"`
	Password string `json:"password"`
}

func (s *Server) createUser(c *gin.Context) {
	var req createUserRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Email == "" || req.FullName == "" || len(req.Password) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email, full name and a password of at least 8 characters are required"})
		return
	}
	if req.Role != "administrator" && req.Role != "technician" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "role must be administrator or technician"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create user"})
		return
	}
	res, err := s.db.Exec(`INSERT INTO users (email, full_name, role, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`, strings.ToLower(strings.TrimSpace(req.Email)), req.FullName, req.Role, string(hash), store.Now())
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "a user with this email already exists"})
		return
	}
	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{"id": id, "email": req.Email, "role": req.Role})
}

func (s *Server) getSettings(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"offlineAfterMinutes": int(s.offlineThreshold().Minutes()),
		"firmwareChannel":     s.firmwareChannel(),
	})
}

type settingsRequest struct {
	OfflineAfterMinutes int    `json:"offlineAfterMinutes"`
	FirmwareChannel     string `json:"firmwareChannel"`
}

func (s *Server) updateSettings(c *gin.Context) {
	var req settingsRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.OfflineAfterMinutes < 5 || req.OfflineAfterMinutes > 1440 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "offline threshold must be between 5 and 1440 minutes"})
		return
	}
	if req.FirmwareChannel != "stable" && req.FirmwareChannel != "beta" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "firmware channel must be stable or beta"})
		return
	}
	if _, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES ('offline_after_minutes', ?), ('firmware_channel', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, strconv.Itoa(req.OfflineAfterMinutes), req.FirmwareChannel); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not save settings"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"offlineAfterMinutes": req.OfflineAfterMinutes, "firmwareChannel": req.FirmwareChannel})
}
