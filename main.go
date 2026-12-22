package main

import (
	"log"

	"device-fleet-console/internal/agent"
	"device-fleet-console/internal/config"
	"device-fleet-console/internal/fleetrpc"
	"device-fleet-console/internal/store"
	"device-fleet-console/internal/web"
)

func main() {
	cfg := config.Load()

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()

	go func() {
		if err := agent.ListenAndServe(db, cfg.AgentAddr); err != nil {
			log.Fatalf("field agent service: %v", err)
		}
	}()
	go func() {
		if err := fleetrpc.ListenAndServe(db, cfg.RPCAddr); err != nil {
			log.Fatalf("fleet rpc: %v", err)
		}
	}()

	router := web.NewRouter(db)
	log.Printf("device fleet console listening on http://%s", cfg.HTTPAddr)
	if err := router.Run(cfg.HTTPAddr); err != nil {
		log.Fatalf("http server: %v", err)
	}
}
