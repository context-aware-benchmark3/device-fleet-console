package web

import (
	"net/http"

	"device-fleet-console/internal/store"

	"github.com/gin-gonic/gin"
)

type Release struct {
	ID      int64  `json:"id"`
	Version string `json:"version"`
	Model   string `json:"model"`
	Channel string `json:"channel"`
	Notes   string `json:"notes"`
}

type Rollout struct {
	ID          int64  `json:"id"`
	Version     string `json:"version"`
	Model       string `json:"model"`
	TargetCount int    `json:"targetCount"`
	Status      string `json:"status"`
	RequestedBy string `json:"requestedBy"`
	CreatedAt   string `json:"createdAt"`
}

func (s *Server) firmwareChannel() string {
	var channel string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'firmware_channel'`).Scan(&channel); err != nil {
		return "stable"
	}
	return channel
}

func (s *Server) listReleases(c *gin.Context) {
	channel := s.firmwareChannel()
	query := `SELECT id, version, model, channel, notes FROM firmware_releases WHERE channel = 'stable' ORDER BY model, version`
	if channel == "beta" {
		query = `SELECT id, version, model, channel, notes FROM firmware_releases ORDER BY model, version`
	}
	rows, err := s.db.Query(query)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load releases"})
		return
	}
	defer rows.Close()
	releases := []Release{}
	for rows.Next() {
		var r Release
		if err := rows.Scan(&r.ID, &r.Version, &r.Model, &r.Channel, &r.Notes); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load releases"})
			return
		}
		releases = append(releases, r)
	}
	c.JSON(http.StatusOK, gin.H{"channel": channel, "releases": releases})
}

func (s *Server) listRollouts(c *gin.Context) {
	rows, err := s.db.Query(`SELECT r.id, f.version, r.model, r.target_count, r.status, r.requested_by, r.created_at FROM firmware_rollouts r JOIN firmware_releases f ON f.id = r.release_id ORDER BY r.id DESC`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load rollouts"})
		return
	}
	defer rows.Close()
	rollouts := []Rollout{}
	for rows.Next() {
		var r Rollout
		if err := rows.Scan(&r.ID, &r.Version, &r.Model, &r.TargetCount, &r.Status, &r.RequestedBy, &r.CreatedAt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load rollouts"})
			return
		}
		rollouts = append(rollouts, r)
	}
	c.JSON(http.StatusOK, rollouts)
}

type rolloutRequest struct {
	ReleaseID   int64  `json:"releaseId"`
	RequestedBy string `json:"requestedBy"`
}

func (s *Server) createRollout(c *gin.Context) {
	var req rolloutRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ReleaseID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "releaseId is required"})
		return
	}
	var version, model string
	if err := s.db.QueryRow(`SELECT version, model FROM firmware_releases WHERE id = ?`, req.ReleaseID).Scan(&version, &model); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "release not found"})
		return
	}
	var targets int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE model = ? AND status = 'active'`, model).Scan(&targets); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not count devices"})
		return
	}
	res, err := s.db.Exec(`INSERT INTO firmware_rollouts (release_id, model, target_count, status, requested_by, created_at) VALUES (?, ?, ?, 'deployed', ?, ?)`, req.ReleaseID, model, targets, req.RequestedBy, store.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create rollout"})
		return
	}
	if _, err := s.db.Exec(`UPDATE devices SET firmware_version = ? WHERE model = ? AND status = 'active'`, version, model); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not update devices"})
		return
	}
	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{"rolloutId": id, "version": version, "model": model, "targetCount": targets, "status": "deployed"})
}
