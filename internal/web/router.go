package web

import (
	"database/sql"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

type Server struct {
	db       *sql.DB
	sessions *sessionStore
}

var pages = map[string]string{
	"/":             "index.html",
	"/login":        "login.html",
	"/devices":      "devices.html",
	"/devices/view": "device.html",
	"/firmware":     "firmware.html",
	"/sites":        "sites.html",
	"/users":        "users.html",
	"/settings":     "settings.html",
}

func NewRouter(db *sql.DB) *gin.Engine {
	s := &Server{db: db, sessions: newSessionStore()}

	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	_ = r.SetTrustedProxies(nil)

	r.Static("/assets", "public/assets")
	for route, file := range pages {
		r.StaticFile(route, filepath.Join("public", file))
	}

	r.POST("/api/devices/:serial/reboot", s.rebootDevice)
	r.POST("/api/firmware/rollouts", s.createRollout)
	r.GET("/api/exports/sites", s.exportSites)
	r.POST("/hooks/monitoring", s.monitoringWebhook)

	api := r.Group("/api", s.AuthRequired())
	api.POST("/session", s.login)
	api.DELETE("/session", s.logout)
	api.GET("/me", s.me)
	api.GET("/dashboard", s.dashboard)
	api.GET("/devices", s.listDevices)
	api.GET("/devices/:serial", s.getDevice)
	api.GET("/firmware/releases", s.listReleases)
	api.GET("/firmware/rollouts", s.listRollouts)
	api.GET("/sites", s.listSites)

	diagnostics := api.Group("/diagnostics")
	diagnostics.GET("/ping", s.ping)
	diagnostics.GET("/devices/:serial/config", s.deviceConfig)
	diagnostics.POST("/devices/:serial/factory-reset", s.factoryReset)

	admin := r.Group("/admin/api")
	admin.POST("/users", s.createUser)
	admin.PUT("/settings", s.updateSettings)
	admin.Use(s.AuthRequired())
	admin.GET("/users", s.listUsers)
	admin.GET("/settings", s.getSettings)

	return r
}
