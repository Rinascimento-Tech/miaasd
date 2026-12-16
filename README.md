<p align="center">
  <img src="web/public/logo.svg" alt="MiaASD" width="88" height="88" />
</p>

<h1 align="center">MiaASD</h1>

<p align="center">
  <strong>Open-source management software for Italian amateur sports clubs (ASD, SSD, gyms).</strong><br/>
  Single-binary self-hosting (Windows, Linux, macOS) with embedded SQLite — or Managed Cloud at <a href="https://miaasd.org">miaasd.org</a> with zero lock-in.
</p>

---

## Features

- **Single-file self-hosting:** Go backend + embedded React UI + pure-Go SQLite (`modernc.org/sqlite`). Zero Docker, zero external database required. Includes Windows system tray and Inno Setup installer.
- **Multi-season & multi-tenant ready:** every record is scoped to an organization and sport season, with a season renewal wizard and archive.
- **Athletes, Guardians & Groups:** full roster with guardian linkage (for Italian 730 tax deductions), federation cards, custom fields, and sports notes.
- **Medical certificates tracker:** automatic status (`valid`, `expiring`, `expired`, `missing`), dashboard alerts, and daily email reminders.
- **Public online enrollment forms:** shareable season links with versioned consents, digital signature, file uploads, and approval queue.
- **Fees, Installments, Receipts & ASD Accounting:** group fee plans, installments, packages, sibling discounts, payment receipts, Italian 730 fiscal certificates, and ASD accounting reports.
- **Calendar, Venues & QR Check-in:** recurring trainings/events, venue conflict detection, mobile attendance tracking, analytics, and QR code check-in.
- **Member PWA Portal & Bacheca:** installable web portal for athletes and parents (schedule, RSVP, notices, receipts, medical certificate status).
- **ASD Governance & Co.Co.Co.:** member registers, minutes, Italian ASD document templates, and Co.Co.Co. sports collaborator compensations.
- **Staff RBAC & Bulk Import/Export:** role-based access control (admin, secretariat, coaches) and CSV/XLSX bulk import/export.
- **Email Notifications:** SMTP or relay delivery with automated daily reminders for expiring certificates and overdue fees.
- **Attachments & Zero Lock-in Backups:** local or S3-compatible attachment storage, plus one-click consistent SQLite (`VACUUM INTO`) and ZIP backups.
- **Built-in HTTPS Reverse Tunnel Bridge (`miaasd-relay`):** expose local self-hosted enrollment forms and member portal over HTTPS without opening router ports.
- **Managed Cloud SaaS Mode (`-mode cloud`):** multi-tenant `<slug>.miaasd.org` hosting with isolated per-club SQLite databases, idle DB eviction, Caddy On-Demand TLS, self-service 30-day trial signup (with anti-bot PoW + honeypot), and optional Stripe billing.

## Quick Start

### Run from source

```bash
cd web && npm install && npm run build && cd ..
go run ./cmd/miaasd
```

### Build single binaries (Linux, Windows `.exe`, Relay)

```bash
make build-all
```

Outputs:
- `dist/miaasd` (Linux amd64)
- `dist/miaasd-windows-amd64.exe` (Windows amd64 — zero dependencies, double-click to run with system tray)
- `dist/miaasd-relay` (HTTPS reverse tunnel relay server)

### Run tests

```bash
go test ./...
```

### Self-hosted Cloud + Relay (Docker Compose)

See [`packaging/cloud/compose.yaml`](packaging/cloud/compose.yaml), [`packaging/cloud/Caddyfile`](packaging/cloud/Caddyfile), and [`packaging/cloud/litestream.yml`](packaging/cloud/litestream.yml) for multi-tenant Cloud + Relay deployment with Caddy On-Demand TLS and optional Litestream S3/R2 replication.

## Configuration

| Flag | Env var | Default | Description |
| :--- | :--- | :--- | :--- |
| `-mode` | `MIAASD_MODE` | `local` | `local` (single club) or `cloud` (multi-tenant SaaS) |
| `-addr` | `MIAASD_ADDR` | `127.0.0.1:8080` | HTTP listen address |
| `-db` | `MIAASD_DB` | `./data/miaasd.db` | Path to SQLite DB (or base data dir in `cloud` mode) |
| `-open` | `MIAASD_OPEN_BROWSER` | `true` | Automatically open browser on startup |
| `-cloud-domain` | `MIAASD_CLOUD_DOMAIN` | `miaasd.org` | Base domain for multi-tenant `cloud` mode |
| `-cloud-token` | `MIAASD_CLOUD_ADMIN_TOKEN` | *(empty)* | Bearer token for cloud admin provisioning API |
| — | `MIAASD_STORAGE_DRIVER` | `local` | Attachment storage driver (`local` or `s3`) |

## License

An open-source project by [Rinascimento Tech](https://rinascimento-tech.it) (*Tecnologia a misura d'uomo*).

Copyright (C) 2026 Lorenzo Farnararo.

Licensed under the GNU Affero General Public License v3.0 (AGPL-3.0-or-later). See [LICENSE](LICENSE).
