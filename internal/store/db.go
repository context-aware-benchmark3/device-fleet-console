package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	email TEXT NOT NULL UNIQUE,
	full_name TEXT NOT NULL,
	role TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sites (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	code TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	address TEXT NOT NULL,
	contact_name TEXT NOT NULL,
	contact_phone TEXT NOT NULL,
	access_code TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS devices (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	serial TEXT NOT NULL UNIQUE,
	model TEXT NOT NULL,
	site_id INTEGER NOT NULL REFERENCES sites(id),
	firmware_version TEXT NOT NULL,
	status TEXT NOT NULL,
	network_isolated INTEGER NOT NULL DEFAULT 0,
	isolation_reason TEXT NOT NULL DEFAULT '',
	last_seen TEXT NOT NULL,
	enrollment_key_hash TEXT NOT NULL,
	key_rotated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS device_config (
	device_id INTEGER NOT NULL REFERENCES devices(id),
	key TEXT NOT NULL,
	value TEXT NOT NULL,
	default_value TEXT NOT NULL,
	PRIMARY KEY (device_id, key)
);
CREATE TABLE IF NOT EXISTS device_commands (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	device_id INTEGER NOT NULL REFERENCES devices(id),
	command TEXT NOT NULL,
	requested_by TEXT NOT NULL,
	status TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS firmware_releases (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	version TEXT NOT NULL,
	model TEXT NOT NULL,
	channel TEXT NOT NULL,
	notes TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS firmware_rollouts (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	release_id INTEGER NOT NULL REFERENCES firmware_releases(id),
	model TEXT NOT NULL,
	target_count INTEGER NOT NULL,
	status TEXT NOT NULL,
	requested_by TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`

func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	if err := seed(db); err != nil {
		return nil, err
	}
	return db, nil
}

func Now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func HashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func seed(db *sql.DB) error {
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	now := time.Now().UTC()
	stamp := now.Format(time.RFC3339)

	users := []struct{ email, name, role, password string }{
		{"admin@fleetops.local", "Helen Carter", "administrator", "Admin#2024"},
		{"maria.santos@fleetops.local", "Maria Santos", "technician", "Field#2024"},
	}
	for _, u := range users {
		hash, err := bcrypt.GenerateFromPassword([]byte(u.password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := db.Exec(`INSERT INTO users (email, full_name, role, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`, u.email, u.name, u.role, string(hash), stamp); err != nil {
			return err
		}
	}

	sites := []struct{ code, name, address, contact, phone, access string }{
		{"LIS-01", "Lisbon Cold Storage", "Rua do Porto 41, 1200-001 Lisboa", "Rui Almeida", "+351 912 300 411", "4417-2290"},
		{"OPO-02", "Porto Distribution Hub", "Avenida da Boavista 1820, 4100-115 Porto", "Ana Ferreira", "+351 913 552 018", "8830-1174"},
		{"FAR-03", "Faro Pharmacy Depot", "Estrada Nacional 125 km 103, 8005-146 Faro", "Joao Pires", "+351 916 774 205", "5521-9036"},
	}
	for _, s := range sites {
		if _, err := db.Exec(`INSERT INTO sites (code, name, address, contact_name, contact_phone, access_code) VALUES (?, ?, ?, ?, ?, ?)`, s.code, s.name, s.address, s.contact, s.phone, s.access); err != nil {
			return err
		}
	}

	devices := []struct {
		serial, model  string
		site           int
		firmware       string
		minutesAgo     int
		ssid, psk, ntp string
	}{
		{"EG-200-1001", "EG-200", 1, "3.4.1", 2, "LIS-IOT", "Lx7!coldchain-2291", "pool.ntp.org"},
		{"TS-40-2001", "TS-40", 1, "1.9.0", 5, "LIS-IOT", "Lx7!coldchain-2291", "pool.ntp.org"},
		{"EG-200-1002", "EG-200", 2, "3.4.1", 45, "OPO-SENSORS", "Hub#porto-5518", "pool.ntp.org"},
		{"PM-12-3001", "PM-12", 2, "2.2.3", 3, "OPO-SENSORS", "Hub#porto-5518", "time.google.com"},
		{"TS-40-2002", "TS-40", 3, "1.8.4", 180, "FAR-PHARMA", "Faro$depot-0336", "pool.ntp.org"},
		{"EG-200-1003", "EG-200", 3, "3.3.9", 1, "FAR-PHARMA", "Faro$depot-0336", "pool.ntp.org"},
	}
	for i, d := range devices {
		lastSeen := now.Add(-time.Duration(d.minutesAgo) * time.Minute).Format(time.RFC3339)
		res, err := db.Exec(`INSERT INTO devices (serial, model, site_id, firmware_version, status, last_seen, enrollment_key_hash, key_rotated_at) VALUES (?, ?, ?, ?, 'active', ?, ?, ?)`, d.serial, d.model, d.site, d.firmware, lastSeen, HashKey(d.serial+"-enroll-"+string(rune('a'+i))), stamp)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		config := [][3]string{
			{"wifi_ssid", d.ssid, "FLEET-SETUP"},
			{"wifi_psk", d.psk, ""},
			{"telemetry_interval", "60", "300"},
			{"ntp_server", d.ntp, "pool.ntp.org"},
		}
		for _, kv := range config {
			if _, err := db.Exec(`INSERT INTO device_config (device_id, key, value, default_value) VALUES (?, ?, ?, ?)`, id, kv[0], kv[1], kv[2]); err != nil {
				return err
			}
		}
	}

	releases := []struct{ version, model, channel, notes string }{
		{"3.4.2", "EG-200", "stable", "Modem watchdog and LTE failover fixes"},
		{"1.9.1", "TS-40", "stable", "Probe calibration drift correction"},
		{"3.5.0-beta.2", "EG-200", "beta", "MQTT 5 uplink and local buffering"},
		{"2.3.0-beta.1", "PM-12", "beta", "Harmonics reporting per phase"},
	}
	for _, r := range releases {
		if _, err := db.Exec(`INSERT INTO firmware_releases (version, model, channel, notes) VALUES (?, ?, ?, ?)`, r.version, r.model, r.channel, r.notes); err != nil {
			return err
		}
	}

	commands := []struct {
		device             int
		command, by, state string
	}{
		{3, "reboot", "maria.santos@fleetops.local", "completed"},
		{5, "reboot", "maria.santos@fleetops.local", "queued"},
	}
	for _, c := range commands {
		if _, err := db.Exec(`INSERT INTO device_commands (device_id, command, requested_by, status, created_at) VALUES (?, ?, ?, ?, ?)`, c.device, c.command, c.by, c.state, stamp); err != nil {
			return err
		}
	}

	if _, err := db.Exec(`INSERT INTO settings (key, value) VALUES ('offline_after_minutes', '30'), ('firmware_channel', 'stable')`); err != nil {
		return err
	}
	return nil
}
