package web

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type configEntry struct {
	Key          string `json:"key"`
	Value        string `json:"value"`
	DefaultValue string `json:"defaultValue"`
}

func (s *Server) ping(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) deviceConfig(c *gin.Context) {
	serial := c.Param("serial")
	rows, err := s.db.Query(`SELECT dc.key, dc.value, dc.default_value FROM device_config dc JOIN devices d ON d.id = dc.device_id WHERE d.serial = ? ORDER BY dc.key`, serial)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load configuration"})
		return
	}
	defer rows.Close()
	entries := []configEntry{}
	for rows.Next() {
		var e configEntry
		if err := rows.Scan(&e.Key, &e.Value, &e.DefaultValue); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load configuration"})
			return
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"serial": serial, "config": entries})
}

func (s *Server) factoryReset(c *gin.Context) {
	serial := c.Param("serial")
	res, err := s.db.Exec(`UPDATE device_config SET value = default_value WHERE device_id = (SELECT id FROM devices WHERE serial = ?)`, serial)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not reset device"})
		return
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"serial": serial, "status": "factory defaults restored"})
}
