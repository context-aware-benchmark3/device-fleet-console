package web

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

type monitoringEvent struct {
	Serial string `json:"serial"`
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func (s *Server) monitoringWebhook(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 64*1024))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unreadable event"})
		return
	}
	var event monitoringEvent
	if err := json.Unmarshal(body, &event); err != nil || event.Serial == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "serial and action are required"})
		return
	}
	var isolated int
	switch event.Action {
	case "isolate":
		isolated = 1
	case "restore":
		isolated = 0
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "action must be isolate or restore"})
		return
	}
	res, err := s.db.Exec(`UPDATE devices SET network_isolated = ?, isolation_reason = ? WHERE serial = ?`, isolated, event.Reason, event.Serial)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not apply event"})
		return
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"serial": event.Serial, "networkIsolated": isolated == 1})
}
