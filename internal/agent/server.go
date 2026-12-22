package agent

import (
	"bufio"
	"database/sql"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
)

var configurableKeys = map[string]bool{
	"wifi_ssid":          true,
	"telemetry_interval": true,
	"ntp_server":         true,
}

func ListenAndServe(db *sql.DB, addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Printf("field agent service listening on %s", addr)
	for {
		conn, err := listener.Accept()
		if err != nil {
			continue
		}
		go handle(db, conn)
	}
}

func handle(db *sql.DB, conn net.Conn) {
	defer conn.Close()
	fmt.Fprintln(conn, "FLEET-AGENT 1.4 READY")
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "SETCONFIG":
			fmt.Fprintln(conn, setConfig(db, fields[1:]))
		case "DECOMMISSION":
			fmt.Fprintln(conn, decommission(db, fields[1:]))
		case "QUIT":
			fmt.Fprintln(conn, "BYE")
			return
		default:
			fmt.Fprintln(conn, "ERR unknown command")
		}
	}
}

func setConfig(db *sql.DB, args []string) string {
	if len(args) != 3 {
		return "ERR usage: SETCONFIG <serial> <key> <value>"
	}
	serial, key, value := args[0], args[1], args[2]
	if !configurableKeys[key] {
		return "ERR key not configurable"
	}
	if key == "telemetry_interval" {
		if seconds, err := strconv.Atoi(value); err != nil || seconds < 10 {
			return "ERR telemetry_interval must be at least 10 seconds"
		}
	}
	res, err := db.Exec(`UPDATE device_config SET value = ? WHERE key = ? AND device_id = (SELECT id FROM devices WHERE serial = ?)`, value, key, serial)
	if err != nil {
		return "ERR update failed"
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return "ERR device not found"
	}
	return "OK " + serial + " " + key + "=" + value
}

func decommission(db *sql.DB, args []string) string {
	if len(args) != 1 {
		return "ERR usage: DECOMMISSION <serial>"
	}
	res, err := db.Exec(`UPDATE devices SET status = 'decommissioned' WHERE serial = ? AND status = 'active'`, args[0])
	if err != nil {
		return "ERR update failed"
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return "ERR active device not found"
	}
	return "OK " + args[0] + " decommissioned"
}
