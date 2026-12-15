# MiaASD

Open-source management software for Italian amateur sports clubs (ASD, SSD, gyms).
Single-binary self-hosting (Windows `.exe`, Linux, macOS) with embedded SQLite — zero Docker, zero external database required.

## Features (v0.1)

- **Single-file deployment**: Go backend + embedded React UI + pure-Go SQLite (`modernc.org/sqlite`)
- **Multi-season & multi-tenant ready**: every record is scoped to an organization and sport season
- **First-run setup wizard**: launch the binary, open the browser, create your club in 30 seconds
- **Athletes, Guardians & Groups**: full roster with guardian linkage (for 730 tax deductions)
- **Medical certificates tracker**: automatic status (`valid`, `expiring`, `expired`, `missing`) and dashboard alerts
- **Public online enrollment forms**: shareable link for parents/athletes that populates the roster directly
- **Fees, Orders & Receipts**: track due vs collected amounts, record payments, print payment receipts & 730 summary
- **Calendar & Attendance**: schedule trainings/events and mark attendance from desktop or mobile
- **One-click SQLite backup**: download a consistent `VACUUM INTO` snapshot of your club database anytime (zero lock-in)

## Quick Start

### Run from source

```bash
cd web && npm install && npm run build && cd ..
go run ./cmd/miaasd
```

### Build single binaries (Linux + Windows `.exe`)

```bash
make build-all
```

Outputs:
- `dist/miaasd` (Linux amd64)
- `dist/miaasd-windows-amd64.exe` (Windows amd64 — zero dependencies, double-click to run)

## Configuration flags / environment variables

| Flag | Env var | Default | Description |
| :--- | :--- | :--- | :--- |
| `-addr` | `MIAASD_ADDR` | `127.0.0.1:8080` | HTTP listen address |
| `-db` | `MIAASD_DB` | `./data/miaasd.db` | Path to SQLite database file |
| `-open` | `MIAASD_OPEN_BROWSER` | `true` | Automatically open browser on startup |

## License

Copyright (C) 2026 Lorenzo Farnararo.

Licensed under the GNU Affero General Public License v3.0 (AGPL-3.0-or-later). See [LICENSE](LICENSE).
