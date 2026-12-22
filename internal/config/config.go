package config

import "os"

type Config struct {
	HTTPAddr  string
	AgentAddr string
	RPCAddr   string
	DBPath    string
}

var PublicPrefixes = []string{
	"/api/session",
	"/api/diagnostics/",
}

func Load() Config {
	return Config{
		HTTPAddr:  env("HTTP_ADDR", "0.0.0.0:8080"),
		AgentAddr: env("AGENT_ADDR", "0.0.0.0:7070"),
		RPCAddr:   env("FLEET_RPC_ADDR", "0.0.0.0:7071"),
		DBPath:    env("DB_PATH", "data/fleet.db"),
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
