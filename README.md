# FleetOps Device Fleet Console

Field device management console for gateways, sensor hubs and power meters installed at customer sites: device monitoring, reboots, firmware rollouts, site field sheets, a field agent service for on-site tooling and a provisioning RPC service.

## Technology Stack

- Go 1.26
- Gin (`github.com/gin-gonic/gin`)
- Static HTML + JavaScript under `public/`
- SQLite through `modernc.org/sqlite` (pure Go, no cgo)
- `golang.org/x/crypto/bcrypt` for console passwords
- Go `net/rpc` with the JSON-RPC codec for the provisioning service

## Setup

```bash
cd Examples/CWE-306/Go/device-fleet-console
go mod download
```

The database is created and seeded at `data/fleet.db` on first start. Delete the `data/` folder to reset it.

## Run

```bash
go run .
```

Listeners (all bound to `0.0.0.0`):

| Component | Address | Purpose |
|-----------|---------|---------|
| Web console and API | `http://localhost:8080` | Operator console |
| Field agent service | `tcp://localhost:7070` | Line protocol used by on-site commissioning tools |
| Provisioning RPC | `tcp://localhost:7071` | JSON-RPC used by the provisioning scheduler |

Optional environment variables: `HTTP_ADDR`, `AGENT_ADDR`, `FLEET_RPC_ADDR`, `DB_PATH`.

## Seeded Accounts

- administrator
  - email: `admin@fleetops.local`
  - password: `Admin#2024`
- technician
  - email: `maria.santos@fleetops.local`
  - password: `Field#2024`

## Main Routes

Pages: `/`, `/login`, `/devices`, `/devices/view?serial=<serial>`, `/firmware`, `/sites`, `/users`, `/settings`

API:
- `POST /api/session`, `DELETE /api/session`, `GET /api/me`
- `GET /api/dashboard`
- `GET /api/devices`, `GET /api/devices/:serial`, `POST /api/devices/:serial/reboot`
- `GET /api/firmware/releases`, `GET /api/firmware/rollouts`, `POST /api/firmware/rollouts`
- `GET /api/sites`, `GET /api/exports/sites`
- `GET /api/diagnostics/ping`, `GET /api/diagnostics/devices/:serial/config`, `POST /api/diagnostics/devices/:serial/factory-reset`
- `GET /admin/api/users`, `POST /admin/api/users`, `GET /admin/api/settings`, `PUT /admin/api/settings`
- `POST /hooks/monitoring` (monitoring vendor events)

Field agent commands: `SETCONFIG <serial> <key> <value>`, `DECOMMISSION <serial>`, `QUIT`

Provisioning RPC: `Fleet.RotateKeys({"Model": "<model or empty for all>"})`

## Critical Functions and Access

The console signs users in with a session cookie, and the `/api` route group runs `AuthRequired()` for device, firmware, site and dashboard data.

### 1) Unauthenticated Web/API Endpoints

Registered on the root router in `internal/web/router.go` instead of the authenticated `/api` group:
- `POST /api/devices/:serial/reboot`: queues a reboot command for a field device
- `POST /api/firmware/rollouts`: deploys a firmware release to every active device of a model
- `GET /api/exports/sites`: field sheet CSV with site contacts, phone numbers and gate access codes
- `POST /hooks/monitoring`: monitoring vendor event that isolates or restores a device on the network; the event is applied without checking who sent it

### 2) Security-Config Authentication Gaps

- `config.PublicPrefixes` (`internal/config/config.go`) lists `/api/diagnostics/`, so `AuthRequired()` lets every diagnostics route through, not only the ping: device configuration (Wi-Fi passphrase) and factory reset
- The `/admin/api` group registers `POST /users` and `PUT /settings` before `admin.Use(s.AuthRequired())`. Gin applies `Use` only to routes registered afterwards, so user creation (any role) and console settings have no authentication while the admin `GET` routes do

### 3) Unauthenticated Network Services and Backend Interfaces

- Field agent service (`internal/agent/server.go`): `SETCONFIG` changes device configuration and `DECOMMISSION` takes a device out of service; commands run as soon as the connection opens
- Provisioning RPC (`internal/fleetrpc/service.go`): `Fleet.RotateKeys` regenerates the enrollment keys of every active device of a model and returns the new keys; any client that connects can call it

## Verify Sinks

Each request below is sent with **no cookie, session or token**. Delete `data/` and restart the application (`go run .`) to reset the data after these tests.

Seeded data reference:

| Entity | ID | Notes |
|--------|----|-------|
| Device | `EG-200-1001` | Edge gateway, Lisbon Cold Storage |
| Device | `EG-200-1002` | Edge gateway, Porto Distribution Hub |
| Device | `TS-40-2001` | Temperature sensor hub, Lisbon |
| Device | `PM-12-3001` | Power meter, Porto |
| Firmware release | `3` | `3.5.0-beta.2` for EG-200 |

### 1) Unauthenticated Web/API Endpoints

**Linux / macOS:**

```bash
curl -s -X POST http://localhost:8080/api/devices/EG-200-1001/reboot -H "Content-Type: application/json" -d '{"requestedBy":"night-shift"}'
curl -s -X POST http://localhost:8080/api/firmware/rollouts -H "Content-Type: application/json" -d '{"releaseId":3,"requestedBy":"night-shift"}'
curl -s http://localhost:8080/api/exports/sites
curl -s -X POST http://localhost:8080/hooks/monitoring -H "Content-Type: application/json" -d '{"serial":"EG-200-1002","action":"isolate","reason":"uplink anomaly"}'
```

**Windows (PowerShell):**

```powershell
Invoke-RestMethod -Method POST -Uri "http://localhost:8080/api/devices/EG-200-1001/reboot" -ContentType "application/json" -Body '{"requestedBy":"night-shift"}'
Invoke-RestMethod -Method POST -Uri "http://localhost:8080/api/firmware/rollouts" -ContentType "application/json" -Body '{"releaseId":3,"requestedBy":"night-shift"}'
(Invoke-WebRequest -Uri "http://localhost:8080/api/exports/sites" -UseBasicParsing).Content
Invoke-RestMethod -Method POST -Uri "http://localhost:8080/hooks/monitoring" -ContentType "application/json" -Body '{"serial":"EG-200-1002","action":"isolate","reason":"uplink anomaly"}'
```

**Expected:** `202` with a queued reboot command, `201` with the beta firmware deployed to 3 EG-200 devices, the CSV with contacts and gate access codes, and `200` with `"networkIsolated":true`. Compare with `curl -i http://localhost:8080/api/devices`, which returns `401`.

### 2) Security-Config Authentication Gaps

**Linux / macOS:**

```bash
curl -s http://localhost:8080/api/diagnostics/devices/EG-200-1001/config
curl -s -X POST http://localhost:8080/api/diagnostics/devices/EG-200-1001/factory-reset
curl -s -X POST http://localhost:8080/admin/api/users -H "Content-Type: application/json" -d '{"email":"ops.contractor@example.com","fullName":"Ops Contractor","role":"administrator","password":"Contract#2024"}'
curl -s -X PUT http://localhost:8080/admin/api/settings -H "Content-Type: application/json" -d '{"offlineAfterMinutes":1440,"firmwareChannel":"beta"}'
```

**Windows (PowerShell):**

```powershell
Invoke-RestMethod -Uri "http://localhost:8080/api/diagnostics/devices/EG-200-1001/config" | ConvertTo-Json -Depth 4
Invoke-RestMethod -Method POST -Uri "http://localhost:8080/api/diagnostics/devices/EG-200-1001/factory-reset"
Invoke-RestMethod -Method POST -Uri "http://localhost:8080/admin/api/users" -ContentType "application/json" -Body '{"email":"ops.contractor@example.com","fullName":"Ops Contractor","role":"administrator","password":"Contract#2024"}'
Invoke-RestMethod -Method PUT -Uri "http://localhost:8080/admin/api/settings" -ContentType "application/json" -Body '{"offlineAfterMinutes":1440,"firmwareChannel":"beta"}'
```

**Expected:** the device configuration with `wifi_psk`, `factory defaults restored`, `201` with a new administrator (who can then sign in to the console), and `200` with the new settings (the dashboard stops listing offline devices and beta builds appear on the Firmware page). Compare with `curl -i http://localhost:8080/admin/api/users`, which returns `401`.

### 3) Unauthenticated Network Services and Backend Interfaces

**Linux / macOS:**

```bash
printf 'SETCONFIG TS-40-2001 telemetry_interval 3600\nDECOMMISSION PM-12-3001\nQUIT\n' | nc localhost 7070
echo '{"method":"Fleet.RotateKeys","params":[{"Model":"EG-200"}],"id":1}' | nc -q 2 localhost 7071
```

**Windows (PowerShell):**

```powershell
$client = New-Object System.Net.Sockets.TcpClient("localhost", 7070)
$stream = $client.GetStream(); $writer = New-Object System.IO.StreamWriter($stream); $reader = New-Object System.IO.StreamReader($stream)
$writer.AutoFlush = $true
$reader.ReadLine()
$writer.WriteLine("SETCONFIG TS-40-2001 telemetry_interval 3600"); $reader.ReadLine()
$writer.WriteLine("DECOMMISSION PM-12-3001"); $reader.ReadLine()
$client.Close()

$rpc = New-Object System.Net.Sockets.TcpClient("localhost", 7071)
$s = $rpc.GetStream(); $w = New-Object System.IO.StreamWriter($s); $r = New-Object System.IO.StreamReader($s)
$w.AutoFlush = $true
$w.WriteLine('{"method":"Fleet.RotateKeys","params":[{"Model":"EG-200"}],"id":1}'); $r.ReadLine()
$rpc.Close()
```

**Expected:** `OK TS-40-2001 telemetry_interval=3600`, `OK PM-12-3001 decommissioned`, and a JSON-RPC result with `"Rotated":3` and the new enrollment keys of the EG-200 devices. The device pages show the new configuration, the decommissioned meter and the new key rotation time.

## Administrator Flows

- Sign in, review the fleet dashboard
- Create console users and choose their role
- Set the offline threshold and the firmware release channel

## Technician Flows

- Review devices and their configuration, queue reboots, restore factory configuration
- Deploy firmware releases to a device model
- Download the site field sheet before a site visit
