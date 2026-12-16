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

CREATE TABLE IF NOT EXISTS attachments (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	entity_type TEXT NOT NULL,
	entity_id TEXT NOT NULL,
	filename TEXT NOT NULL,
	content_type TEXT NOT NULL,
	size_bytes INTEGER NOT NULL DEFAULT 0,
	storage_key TEXT NOT NULL,
	label TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS staff_members (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	category TEXT NOT NULL DEFAULT 'technical',
	first_name TEXT NOT NULL,
	last_name TEXT NOT NULL,
	tax_code TEXT NOT NULL DEFAULT '',
	email TEXT NOT NULL DEFAULT '',
	phone TEXT NOT NULL DEFAULT '',
	role_title TEXT NOT NULL DEFAULT '',
	qualification TEXT NOT NULL DEFAULT '',
	qualification_expires_at TEXT NOT NULL DEFAULT '',
	user_id TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS staff_groups (
	staff_id TEXT NOT NULL REFERENCES staff_members(id) ON DELETE CASCADE,
	group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
	PRIMARY KEY (staff_id, group_id)
);

CREATE TABLE IF NOT EXISTS user_invites (
	token TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	email TEXT NOT NULL,
	name TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'coach',
	staff_id TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL,
	accepted_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS enrollment_submissions (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	form_id TEXT NOT NULL REFERENCES enrollment_forms(id) ON DELETE CASCADE,
	season_id TEXT NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
	group_id TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'pending',
	athlete_id TEXT NOT NULL DEFAULT '',
	payload_json TEXT NOT NULL DEFAULT '{}',
	consents_json TEXT NOT NULL DEFAULT '[]',
	signature_data TEXT NOT NULL DEFAULT '',
	ip_address TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	reviewed_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS consent_logs (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
	submission_id TEXT NOT NULL DEFAULT '',
	consent_key TEXT NOT NULL,
	consent_version TEXT NOT NULL,
	accepted INTEGER NOT NULL DEFAULT 1,
	accepted_at TEXT NOT NULL,
	ip_address TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS fee_templates (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	season_id TEXT NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
	group_id TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	total_cents INTEGER NOT NULL DEFAULT 0,
	installments_json TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS packages (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'entries',
	duration_days INTEGER NOT NULL DEFAULT 0,
	total_entries INTEGER NOT NULL DEFAULT 0,
	price_cents INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS athlete_packages (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
	package_id TEXT NOT NULL REFERENCES packages(id) ON DELETE CASCADE,
	remaining_entries INTEGER NOT NULL DEFAULT 0,
	starts_at TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS discounts (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'fixed',
	value INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS wallets (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'bank',
	initial_balance_cents INTEGER NOT NULL DEFAULT 0,
	iban TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS partners (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'supplier',
	tax_code TEXT NOT NULL DEFAULT '',
	vat_number TEXT NOT NULL DEFAULT '',
	email TEXT NOT NULL DEFAULT '',
	phone TEXT NOT NULL DEFAULT '',
	iban TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS ledger_entries (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	wallet_id TEXT NOT NULL DEFAULT '',
	transfer_wallet_id TEXT NOT NULL DEFAULT '',
	partner_id TEXT NOT NULL DEFAULT '',
	transaction_id TEXT NOT NULL DEFAULT '',
	entry_type TEXT NOT NULL DEFAULT 'income',
	category TEXT NOT NULL DEFAULT 'A.01',
	description TEXT NOT NULL,
	amount_cents INTEGER NOT NULL DEFAULT 0,
	vat_rate INTEGER NOT NULL DEFAULT 0,
	vat_cents INTEGER NOT NULL DEFAULT 0,
	entry_date TEXT NOT NULL,
	method TEXT NOT NULL DEFAULT 'bonifico',
	receipt_number TEXT NOT NULL DEFAULT '',
	deductible_730 INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS notification_settings (
	org_id TEXT PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
	enabled INTEGER NOT NULL DEFAULT 0,
	provider TEXT NOT NULL DEFAULT 'smtp',
	smtp_host TEXT NOT NULL DEFAULT '',
	smtp_port INTEGER NOT NULL DEFAULT 587,
	smtp_user TEXT NOT NULL DEFAULT '',
	smtp_password TEXT NOT NULL DEFAULT '',
	from_name TEXT NOT NULL DEFAULT '',
	from_email TEXT NOT NULL DEFAULT '',
	relay_url TEXT NOT NULL DEFAULT '',
	relay_token TEXT NOT NULL DEFAULT '',
	medical_lead_days TEXT NOT NULL DEFAULT '30,15,7,0',
	fee_overdue_days TEXT NOT NULL DEFAULT '1,7,15',
	medical_subject TEXT NOT NULL DEFAULT 'Promemoria scadenza certificato medico — {{club_name}}',
	medical_body TEXT NOT NULL DEFAULT 'Gentile {{athlete_name}}, ti ricordiamo che il certificato medico sportivo scade il {{expires_at}}. Ti preghiamo di consegnare il rinnovo in segreteria.',
	fee_subject TEXT NOT NULL DEFAULT 'Promemoria quota in scadenza — {{club_name}}',
	fee_body TEXT NOT NULL DEFAULT 'Gentile {{athlete_name}}, risulta ancora aperta la quota "{{order_title}}" di {{amount}} (scadenza {{due_date}}).',
	updated_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS notification_logs (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	kind TEXT NOT NULL,
	target_id TEXT NOT NULL DEFAULT '',
	dedup_key TEXT NOT NULL DEFAULT '',
	recipient_email TEXT NOT NULL,
	subject TEXT NOT NULL,
	status TEXT NOT NULL,
	error_msg TEXT NOT NULL DEFAULT '',
	sent_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS document_templates (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	code TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT 'generale',
	body_text TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS custom_field_defs (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	field_key TEXT NOT NULL,
	label TEXT NOT NULL,
	field_type TEXT NOT NULL DEFAULT 'text',
	options_json TEXT NOT NULL DEFAULT '[]',
	show_in_table INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS membership_cards (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	season_id TEXT NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
	federation TEXT NOT NULL,
	card_number TEXT NOT NULL DEFAULT '',
	issued_at TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS venues (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	space_name TEXT NOT NULL DEFAULT '',
	address TEXT NOT NULL DEFAULT '',
	capacity INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS announcements (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	group_id TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL,
	body TEXT NOT NULL,
	attachment_id TEXT NOT NULL DEFAULT '',
	created_by TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS member_magic_links (
	token TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
	email TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS libro_soci (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	member_number INTEGER NOT NULL DEFAULT 0,
	athlete_id TEXT NOT NULL DEFAULT '',
	staff_id TEXT NOT NULL DEFAULT '',
	full_name TEXT NOT NULL,
	tax_code TEXT NOT NULL DEFAULT '',
	member_type TEXT NOT NULL DEFAULT 'ordinario',
	admitted_at TEXT NOT NULL DEFAULT '',
	resigned_at TEXT NOT NULL DEFAULT '',
	fee_paid INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS volunteers (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL DEFAULT '',
	staff_id TEXT NOT NULL DEFAULT '',
	full_name TEXT NOT NULL,
	tax_code TEXT NOT NULL DEFAULT '',
	role_desc TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL DEFAULT '',
	ended_at TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS assemblies (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	kind TEXT NOT NULL DEFAULT 'ordinaria',
	title TEXT NOT NULL,
	held_at TEXT NOT NULL,
	location TEXT NOT NULL DEFAULT '',
	attendees_count INTEGER NOT NULL DEFAULT 0,
	quorum_met INTEGER NOT NULL DEFAULT 1,
	agenda TEXT NOT NULL DEFAULT '',
	minutes_text TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS staff_compensations (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	staff_id TEXT NOT NULL REFERENCES staff_members(id) ON DELETE CASCADE,
	kind TEXT NOT NULL DEFAULT 'cococo',
	period_label TEXT NOT NULL DEFAULT '',
	amount_cents INTEGER NOT NULL DEFAULT 0,
	paid_at TEXT NOT NULL,
	signed INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS club_payment_settings (
	org_id TEXT PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
	enabled INTEGER NOT NULL DEFAULT 0,
	publishable_key TEXT NOT NULL DEFAULT '',
	secret_key TEXT NOT NULL DEFAULT '',
	webhook_secret TEXT NOT NULL DEFAULT '',
	fee_mode TEXT NOT NULL DEFAULT 'club_absorbs',
	fee_percent_bps INTEGER NOT NULL DEFAULT 150,
	fee_fixed_cents INTEGER NOT NULL DEFAULT 25,
	default_wallet_id TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS payment_links (
	token TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	order_id TEXT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
	expires_at TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS stripe_webhook_events (
	event_id TEXT NOT NULL,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	event_type TEXT NOT NULL,
	checkout_session_id TEXT NOT NULL DEFAULT '',
	payment_intent_id TEXT NOT NULL DEFAULT '',
	order_id TEXT NOT NULL DEFAULT '',
	transaction_id TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'processed',
	processed_at TEXT NOT NULL,
	PRIMARY KEY (org_id, event_id)
);

CREATE TABLE IF NOT EXISTS package_credit_ledger (
	id TEXT PRIMARY KEY,
	org_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	athlete_package_id TEXT NOT NULL REFERENCES athlete_packages(id) ON DELETE CASCADE,
	athlete_id TEXT NOT NULL REFERENCES athletes(id) ON DELETE CASCADE,
	event_id TEXT NOT NULL DEFAULT '',
	delta INTEGER NOT NULL,
	reason TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_seasons_org ON seasons(org_id);
CREATE INDEX IF NOT EXISTS idx_groups_org_season ON groups(org_id, season_id);
CREATE INDEX IF NOT EXISTS idx_athletes_org ON athletes(org_id);
CREATE INDEX IF NOT EXISTS idx_medcerts_athlete ON medical_certificates(athlete_id, expires_at);
CREATE INDEX IF NOT EXISTS idx_orders_org_season ON orders(org_id, season_id);
CREATE INDEX IF NOT EXISTS idx_transactions_order ON transactions(order_id);
CREATE INDEX IF NOT EXISTS idx_events_org_season ON events(org_id, season_id, starts_at);
CREATE INDEX IF NOT EXISTS idx_attachments_entity ON attachments(org_id, entity_type, entity_id);
CREATE INDEX IF NOT EXISTS idx_staff_org ON staff_members(org_id, category);
CREATE INDEX IF NOT EXISTS idx_invites_org ON user_invites(org_id);
CREATE INDEX IF NOT EXISTS idx_enroll_sub_org ON enrollment_submissions(org_id, status, created_at);
CREATE INDEX IF NOT EXISTS idx_consent_logs_athlete ON consent_logs(athlete_id);
CREATE INDEX IF NOT EXISTS idx_ledger_org_date ON ledger_entries(org_id, entry_date);
CREATE INDEX IF NOT EXISTS idx_notif_logs_org ON notification_logs(org_id, sent_at);
CREATE INDEX IF NOT EXISTS idx_notif_logs_dedup ON notification_logs(org_id, dedup_key);
CREATE INDEX IF NOT EXISTS idx_cards_org_season ON membership_cards(org_id, season_id, athlete_id);
CREATE INDEX IF NOT EXISTS idx_payment_links_org_order ON payment_links(org_id, order_id);
CREATE INDEX IF NOT EXISTS idx_stripe_events_org_order ON stripe_webhook_events(org_id, order_id);
CREATE INDEX IF NOT EXISTS idx_credit_ledger_event_athlete ON package_credit_ledger(org_id, event_id, athlete_id);
CREATE INDEX IF NOT EXISTS idx_credit_ledger_pkg ON package_credit_ledger(athlete_package_id, created_at);
`

type columnMigration struct {
	table string
	col   string
	def   string
}

var columnMigrations = []columnMigration{
	// Issue #3: medical certificate attachment reference
	{"medical_certificates", "attachment_id", "TEXT NOT NULL DEFAULT ''"},

	// Issue #4: complete Italian ASD/SSD fiscal profile, logo, brand color & president signature
	{"organizations", "legal_form", "TEXT NOT NULL DEFAULT 'ASD'"},
	{"organizations", "foundation_year", "INTEGER NOT NULL DEFAULT 0"},
	{"organizations", "pec", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "accounting_regime", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "fiscal_regime", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "ateco_code", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "sdi_code", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "president_tax_code", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "bank_name", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "sports", "TEXT NOT NULL DEFAULT '[]'"},
	{"organizations", "affiliations", "TEXT NOT NULL DEFAULT '[]'"},
	{"organizations", "brand_color", "TEXT NOT NULL DEFAULT '#059669'"},
	{"organizations", "logo_attachment_id", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "signature_attachment_id", "TEXT NOT NULL DEFAULT ''"},

	// Issue #7: advanced enrollment forms, versioned consents & approval queue
	{"enrollment_forms", "preset", "TEXT NOT NULL DEFAULT 'annual'"},
	{"enrollment_forms", "require_approval", "INTEGER NOT NULL DEFAULT 0"},
	{"enrollment_forms", "allow_renewal", "INTEGER NOT NULL DEFAULT 1"},
	{"enrollment_forms", "fields_config", "TEXT NOT NULL DEFAULT '{}'"},
	{"enrollment_forms", "consents_config", "TEXT NOT NULL DEFAULT '[]'"},
	{"enrollment_forms", "require_signature", "INTEGER NOT NULL DEFAULT 0"},

	// Issues #9, #10, #11: receipt numbering, discounts, wallets, 730 flag
	{"organizations", "receipt_prefix", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "receipt_start_number", "INTEGER NOT NULL DEFAULT 1"},
	{"organizations", "receipt_yearly_reset", "INTEGER NOT NULL DEFAULT 1"},
	{"orders", "discount_id", "TEXT NOT NULL DEFAULT ''"},
	{"orders", "discount_cents", "INTEGER NOT NULL DEFAULT 0"},
	{"orders", "deductible_730", "INTEGER NOT NULL DEFAULT 1"},
	{"transactions", "wallet_id", "TEXT NOT NULL DEFAULT ''"},
	{"transactions", "deductible_730", "INTEGER NOT NULL DEFAULT 1"},

	// Issues #19 & #20: custom athlete fields & sports profile
	{"athletes", "custom_fields_json", "TEXT NOT NULL DEFAULT '{}'"},
	{"athletes", "sports_notes", "TEXT NOT NULL DEFAULT ''"},
	{"athletes", "sports_evaluations", "TEXT NOT NULL DEFAULT ''"},

	// Issues #13 & #14: venues, recurring events & QR signing secret
	{"events", "venue_id", "TEXT NOT NULL DEFAULT ''"},
	{"events", "recurrence_id", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "qr_secret", "TEXT NOT NULL DEFAULT ''"},

	// Issue #2: built-in HTTPS reverse tunnel bridge settings
	{"organizations", "bridge_enabled", "INTEGER NOT NULL DEFAULT 0"},
	{"organizations", "bridge_relay_addr", "TEXT NOT NULL DEFAULT 'https://relay.miaasd.org'"},
	{"organizations", "bridge_slug", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "bridge_token", "TEXT NOT NULL DEFAULT ''"},
	{"organizations", "bridge_domain", "TEXT NOT NULL DEFAULT 'relay.miaasd.org'"},

	// MIAASD-27: external payment provider reference and fee breakdown on transactions
	{"transactions", "external_provider", "TEXT NOT NULL DEFAULT ''"},
	{"transactions", "external_ref", "TEXT NOT NULL DEFAULT ''"},
	{"transactions", "fee_cents", "INTEGER NOT NULL DEFAULT 0"},
	{"transactions", "fee_mode", "TEXT NOT NULL DEFAULT ''"},

	// MIAASD-30: WhatsApp alerts, customizable templates, and optional Meta Business Cloud API
	{"notification_settings", "whatsapp_enabled", "INTEGER NOT NULL DEFAULT 0"},
	{"notification_settings", "whatsapp_default_country_code", "TEXT NOT NULL DEFAULT '39'"},
	{"notification_settings", "whatsapp_phone_number_id", "TEXT NOT NULL DEFAULT ''"},
	{"notification_settings", "whatsapp_access_token", "TEXT NOT NULL DEFAULT ''"},
	{"notification_settings", "whatsapp_api_version", "TEXT NOT NULL DEFAULT 'v21.0'"},
	{"notification_settings", "whatsapp_template_lang", "TEXT NOT NULL DEFAULT 'it'"},
	{"notification_settings", "whatsapp_medical_template_name", "TEXT NOT NULL DEFAULT ''"},
	{"notification_settings", "whatsapp_fee_template_name", "TEXT NOT NULL DEFAULT ''"},
	{"notification_settings", "whatsapp_medical_body", "TEXT NOT NULL DEFAULT ''"},
	{"notification_settings", "whatsapp_fee_body", "TEXT NOT NULL DEFAULT ''"},
	{"notification_settings", "whatsapp_convocation_body", "TEXT NOT NULL DEFAULT ''"},
	{"notification_settings", "whatsapp_enrollment_body", "TEXT NOT NULL DEFAULT ''"},
	{"notification_logs", "channel", "TEXT NOT NULL DEFAULT 'email'"},

	// MIAASD-32: iCal feed token, RSVP open-window rules, and per-event carnet credit cost
	{"organizations", "ical_token", "TEXT NOT NULL DEFAULT ''"},
	{"events", "rsvp_open_days_before", "INTEGER NOT NULL DEFAULT 0"},
	{"events", "rsvp_close_hours_before", "INTEGER NOT NULL DEFAULT 0"},
	{"events", "credit_cost", "INTEGER NOT NULL DEFAULT 0"},

	// MIAASD-37: Self-service zero-touch onboarding checklist state
	{"organizations", "onboarding_dismissed", "INTEGER NOT NULL DEFAULT 0"},
	{"organizations", "onboarding_completed_at", "TEXT NOT NULL DEFAULT ''"},
}

func migrate(conn *sql.DB) error {
	if _, err := conn.Exec(schemaSQL); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	for _, m := range columnMigrations {
		if err := addColumnIfNotExists(conn, m.table, m.col, m.def); err != nil {
			return fmt.Errorf("migrate %s.%s: %w", m.table, m.col, err)
		}
	}
	return nil
}

func addColumnIfNotExists(conn *sql.DB, table, col, def string) error {
	rows, err := conn.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	exists := false
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err == nil && name == col {
			exists = true
		}
	}
	rows.Close()
	if exists {
		return nil
	}
	_, err = conn.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, col, def))
	return err
}
