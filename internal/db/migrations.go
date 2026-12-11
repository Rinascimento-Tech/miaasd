package db

import (
	"database/sql"
	"fmt"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS organizations (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	tax_code TEXT NOT NULL DEFAULT '',
	vat_number TEXT NOT NULL DEFAULT '',
	email TEXT NOT NULL DEFAULT '',
	phone TEXT NOT NULL DEFAULT '',
	address TEXT NOT NULL DEFAULT '',
	city TEXT NOT NULL DEFAULT '',
	president_name TEXT NOT NULL DEFAULT '',
	federation TEXT NOT NULL DEFAULT '',
	iban TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	email TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'admin',
	password_hash TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
	token TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	expires_at TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS seasons (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	start_date TEXT NOT NULL DEFAULT '',
	end_date TEXT NOT NULL DEFAULT '',
	is_active INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS groups (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	season_id TEXT NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	sport TEXT NOT NULL DEFAULT '',
	coach_name TEXT NOT NULL DEFAULT '',
	schedule_note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS athletes (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	first_name TEXT NOT NULL,
	last_name TEXT NOT NULL,
	tax_code TEXT NOT NULL DEFAULT '',
	birth_date TEXT NOT NULL DEFAULT '',
	email TEXT NOT NULL DEFAULT '',
	phone TEXT NOT NULL DEFAULT '',
	address TEXT NOT NULL DEFAULT '',
	guardian_name TEXT NOT NULL DEFAULT '',
	guardian_tax_code TEXT NOT NULL DEFAULT '',
	guardian_email TEXT NOT NULL DEFAULT '',
	guardian_phone TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS group_members (
	group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
	joined_at TEXT NOT NULL,
	PRIMARY KEY (group_id, athlete_id)
);

CREATE TABLE IF NOT EXISTS medical_certificates (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
	cert_type TEXT NOT NULL DEFAULT 'non_agonistico',
	issued_at TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS enrollment_forms (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	season_id TEXT NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
	group_id TEXT REFERENCES groups(id) ON DELETE SET NULL,
	slug TEXT NOT NULL UNIQUE,
	title TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	default_fee_cents INTEGER NOT NULL DEFAULT 0,
	privacy_text TEXT NOT NULL DEFAULT '',
	is_active INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS orders (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	season_id TEXT NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	amount_cents INTEGER NOT NULL,
	due_date TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS transactions (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	order_id TEXT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
	amount_cents INTEGER NOT NULL,
	method TEXT NOT NULL DEFAULT 'bonifico',
	paid_at TEXT NOT NULL,
	receipt_number TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS events (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	season_id TEXT NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
	group_id TEXT REFERENCES groups(id) ON DELETE SET NULL,
	title TEXT NOT NULL,
	location TEXT NOT NULL DEFAULT '',
	starts_at TEXT NOT NULL,
	ends_at TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS attendances (
	event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
	status TEXT NOT NULL DEFAULT 'present',
	updated_at TEXT NOT NULL,
	PRIMARY KEY (event_id, athlete_id)
);

CREATE INDEX IF NOT EXISTS idx_seasons_org ON seasons(org_id);
CREATE INDEX IF NOT EXISTS idx_groups_org_season ON groups(org_id, season_id);
CREATE INDEX IF NOT EXISTS idx_athletes_org ON athletes(org_id);
CREATE INDEX IF NOT EXISTS idx_medcerts_athlete ON medical_certificates(athlete_id, expires_at);
CREATE INDEX IF NOT EXISTS idx_orders_org_season ON orders(org_id, season_id);
CREATE INDEX IF NOT EXISTS idx_transactions_order ON transactions(order_id);
CREATE INDEX IF NOT EXISTS idx_events_org_season ON events(org_id, season_id, starts_at);
`

func migrate(conn *sql.DB) error {
	if _, err := conn.Exec(schemaSQL); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}
