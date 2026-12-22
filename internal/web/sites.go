package web

import (
	"encoding/csv"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type Site struct {
	ID           int64  `json:"id"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	Address      string `json:"address"`
	ContactName  string `json:"contactName"`
	ContactPhone string `json:"contactPhone"`
	DeviceCount  int    `json:"deviceCount"`
}

func (s *Server) listSites(c *gin.Context) {
	rows, err := s.db.Query(`SELECT s.id, s.code, s.name, s.address, s.contact_name, s.contact_phone, COUNT(d.id) FROM sites s LEFT JOIN devices d ON d.site_id = s.id GROUP BY s.id ORDER BY s.code`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load sites"})
		return
	}
	defer rows.Close()
	sites := []Site{}
	for rows.Next() {
		var site Site
		if err := rows.Scan(&site.ID, &site.Code, &site.Name, &site.Address, &site.ContactName, &site.ContactPhone, &site.DeviceCount); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load sites"})
			return
		}
		sites = append(sites, site)
	}
	c.JSON(http.StatusOK, sites)
}

func (s *Server) exportSites(c *gin.Context) {
	rows, err := s.db.Query(`SELECT code, name, address, contact_name, contact_phone, access_code FROM sites ORDER BY code`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not export sites"})
		return
	}
	defer rows.Close()
	filename := "field-sheet-" + time.Now().Format("20060102") + ".csv"
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", "attachment; filename="+filename)
	writer := csv.NewWriter(c.Writer)
	_ = writer.Write([]string{"site_code", "site_name", "address", "contact_name", "contact_phone", "gate_access_code"})
	for rows.Next() {
		var code, name, address, contact, phone, access string
		if err := rows.Scan(&code, &name, &address, &contact, &phone, &access); err != nil {
			return
		}
		_ = writer.Write([]string{code, name, address, contact, phone, access})
	}
	writer.Flush()
}
