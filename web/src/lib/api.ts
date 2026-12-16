export interface User {
  user_id: string
  org_id: string
  email: string
  name: string
  role: string
}

export interface Season {
  id: string
  name: string
  start_date: string
  end_date: string
  is_active: boolean
}

export interface MeResponse {
  user: User
  org_name: string
  active_season: { id: string; name: string }
}

export interface Affiliation {
  entity: string
  code: string
}

export interface Attachment {
  id: string
  entity_type: string
  entity_id: string
  filename: string
  content_type: string
  size_bytes: number
  label: string
  url: string
  created_at: string
}

export interface Club {
  id: string
  name: string
  legal_form: string
  foundation_year: number
  tax_code: string
  vat_number: string
  email: string
  pec: string
  phone: string
  address: string
  city: string
  accounting_regime: string
  fiscal_regime: string
  ateco_code: string
  sdi_code: string
  president_name: string
  president_tax_code: string
  bank_name: string
  iban: string
  federation: string
  sports: string[]
  affiliations: Affiliation[]
  brand_color: string
  logo_attachment_id: string
  signature_attachment_id: string
  logo_url: string
  signature_url: string
  notes: string
}

export interface Athlete {
  id: string
  first_name: string
  last_name: string
  tax_code: string
  birth_date: string
  email: string
  phone: string
  address: string
  guardian_name: string
  guardian_tax_code: string
  guardian_email: string
  guardian_phone: string
  notes: string
  status: string
  medical_cert_id: string
  medical_expires_at: string
  medical_type: string
  medical_status: 'valid' | 'expiring' | 'expired' | 'missing'
  medical_attachment_id: string
  medical_attachment_url: string
  group_ids: string[]
}

export interface Group {
  id: string
  season_id: string
  name: string
  sport: string
  coach_name: string
  schedule_note: string
  members_count: number
}

export interface Transaction {
  id: string
  order_id: string
  amount_cents: number
  method: string
  paid_at: string
  receipt_number: string
  external_provider?: string
  external_ref?: string
  fee_cents?: number
  fee_mode?: string
  notes: string
}

export interface StripePaymentSettings {
  enabled: boolean
  publishable_key: string
  secret_key?: string
  webhook_secret?: string
  has_secret_key: boolean
  has_webhook_secret: boolean
  secret_key_hint: string
  webhook_secret_hint: string
  fee_mode: 'club_absorbs' | 'member_pays'
  fee_percent_bps: number
  fee_fixed_cents: number
  default_wallet_id: string
  webhook_path: string
  updated_at: string
}

export function calculateStripeFee(
  baseCents: number,
  feeMode: string,
  feePercentBps: number,
  feeFixedCents: number
): { feeCents: number; totalCents: number } {
  if (baseCents <= 0) return { feeCents: 0, totalCents: 0 }
  if (feeMode !== 'member_pays') return { feeCents: 0, totalCents: baseCents }
  const bps = Math.max(0, Math.min(1500, Math.round(feePercentBps || 0)))
  const fixed = Math.max(0, Math.min(500, Math.round(feeFixedCents || 0)))
  if (bps === 0 && fixed === 0) return { feeCents: 0, totalCents: baseCents }
  const den = 10000 - bps
  const num = (baseCents + fixed) * 10000
  const total = Math.floor((num + den - 1) / den)
  return { feeCents: total - baseCents, totalCents: total }
}

export interface Order {
  id: string
  season_id: string
  athlete_id: string
  athlete_name: string
  athlete_phone?: string
  title: string
  amount_cents: number
  paid_cents: number
  status: 'unpaid' | 'partial' | 'paid'
  due_date: string
  notes: string
  transactions: Transaction[]
}

export interface Receipt {
  id: string
  receipt_number: string
  amount_cents: number
  method: string
  paid_at: string
  order_title: string
  season_name: string
  athlete_name: string
  athlete_tax_code: string
  athlete_birth_date: string
  guardian_name: string
  guardian_tax_code: string
  club: Club
}

export interface CalendarEvent {
  id: string
  season_id: string
  group_id: string
  group_name: string
  venue_id?: string
  venue_name?: string
  title: string
  location: string
  starts_at: string
  ends_at: string
  notes: string
  rsvp_open_days_before?: number
  rsvp_close_hours_before?: number
  credit_cost?: number
  present_count: number
}

export interface ICalLinksResponse {
  ical_token: string
  org_feed: string
  group_feeds: {
    group_id: string
    group_name: string
    feed_url: string
  }[]
}

export interface AttendanceEntry {
  athlete_id: string
  athlete_name: string
  athlete_phone?: string
  status: '' | 'present' | 'absent' | 'excused'
  credits_remaining?: number
  credits_charged?: number
}

export interface ConsentItem {
  key: string
  version: string
  title: string
  text: string
  required: boolean
}

export interface EnrollFieldsConfig {
  ask_kit_size: boolean
  ask_medical: boolean
  ask_guardian: boolean
  custom_questions: string[]
}

export interface EnrollForm {
  id: string
  season_id: string
  group_id: string
  group_name: string
  slug: string
  title: string
  description: string
  preset: 'annual' | 'summer_camp' | 'trial'
  default_fee_cents: number
  privacy_text: string
  require_approval: boolean
  allow_renewal: boolean
  require_signature: boolean
  fields_config: EnrollFieldsConfig
  consents_config: ConsentItem[]
  is_active: boolean
  pending_count: number
}

export interface EnrollSubmission {
  id: string
  form_id: string
  form_title: string
  status: 'pending' | 'approved' | 'rejected'
  athlete_id: string
  payload: {
    first_name: string
    last_name: string
    tax_code?: string
    birth_date?: string
    email?: string
    phone?: string
    guardian_name?: string
    kit_size?: string
    custom_answers?: Record<string, string>
  }
  consents: { key: string; version: string; accepted: boolean; accepted_at: string }[]
  signature_data: string
  notes: string
  reviewed_at: string
  created_at: string
}

export interface DashboardData {
  athletes_count: number
  groups_count: number
  medical: Record<'valid' | 'expiring' | 'expired' | 'missing', number>
  medical_alerts: {
    athlete_id: string
    athlete_name: string
    phone?: string
    expires_at: string
    status: 'expiring' | 'expired' | 'missing'
  }[]
  collected_cents: number
  outstanding_cents: number
  total_due_cents: number
  upcoming_events: {
    id: string
    title: string
    location: string
    starts_at: string
  }[]
}

export interface StaffMember {
  id: string
  category: 'technical' | 'managerial'
  first_name: string
  last_name: string
  tax_code: string
  email: string
  phone: string
  role_title: string
  qualification: string
  qualification_expires_at: string
  user_id: string
  notes: string
  group_ids: string[]
}

export interface UserAccount {
  id: string
  email: string
  name: string
  role: 'admin' | 'secretary' | 'coach'
  created_at: string
}

export interface UserInvite {
  token: string
  email: string
  name: string
  role: 'admin' | 'secretary' | 'coach'
  staff_id: string
  expires_at: string
  accepted_at: string
  invite_url: string
}

export interface ImportPreset {
  id: string
  name: string
  category: string
  description: string
  supported_formats: string[]
  entities: string[]
  export_steps: string[]
  export_tips?: string
  helper_script_title?: string
  helper_script?: string
}

export interface ImportFieldDiff {
  field: string
  label: string
  old: string
  new: string
}

export interface ImportDiffItem {
  row: number
  sheet?: string
  action: 'create' | 'update' | 'skip'
  athlete_name: string
  tax_code?: string
  reason?: string
  field_changes?: ImportFieldDiff[]
  groups_to_add?: string[]
  medical_action?: string
  medical_pdf?: string
  installments_to_add?: string[]
  receipt_pdfs?: string[]
}

export interface ImportDryRun {
  athletes_create: number
  athletes_update: number
  athletes_skip: number
  groups_create: number
  medical_certs_create: number
  medical_pdfs_attach: number
  seasons_create: number
  orders_create: number
  transactions_create: number
  receipt_pdfs_attach: number
  libro_soci_create: number
  diff_items: ImportDiffItem[]
  diff_total: number
}

export interface ImportPreview {
  filename: string
  headers: string[]
  sample_rows: string[][]
  total_rows: number
  suggested_mapping: Record<string, string>
  preset_id: string
  preset_name: string
  auto_detected: boolean
  confidence: number
  sheets: { name: string; headers: string[]; rows: number }[]
  warnings: string[]
  errors: { row: number; sheet?: string; message: string }[]
  dry_run: ImportDryRun
}

export interface ImportResult {
  created: number
  updated: number
  skipped: number
  groups_created: number
  medical_certs_created: number
  medical_pdfs_attached: number
  seasons_created: number
  orders_created: number
  transactions_created: number
  receipt_pdfs_attached: number
  libro_soci_created: number
  preset_id: string
  preset_name: string
  warnings: string[]
  errors: { row: number; sheet?: string; message: string }[]
}

export interface CloudPricing {
  currency: string
  monthly_cents: number
  yearly_cents: number
  yearly_monthly_cents: number
  yearly_savings_percent: number
  trial_days: number
  monthly_enabled: boolean
  yearly_enabled: boolean
  stripe_enabled: boolean
}

export interface CloudSubscription {
  mode: 'cloud'
  slug: string
  plan: string
  status: 'trial' | 'active' | 'expired' | 'suspended'
  billing_status?: string
  cancel_at_period_end?: boolean
  days_remaining: number
  trial_expires_at: string
  paid_until: string
  stripe_enabled: boolean
  has_customer: boolean
  pricing?: CloudPricing
}

export interface OnboardingStep {
  id: string
  title: string
  description: string
  completed: boolean
  target_tab: string
  target_subtab?: string
  action_label: string
  metric?: string
}

export interface OnboardingStatus {
  dismissed: boolean
  completed_count: number
  total_count: number
  progress_percent: number
  all_completed: boolean
  completed_at?: string
  steps: OnboardingStep[]
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

function parseJSONSafe(text: string): any {
  if (!text) return null
  try {
    return JSON.parse(text)
  } catch {
    return null
  }
}

function notifyHTTPStatus(status: number, message: string) {
  if (typeof window !== 'undefined' && (status === 401 || status === 402)) {
    window.dispatchEvent(new CustomEvent('miaasd:http-status', { detail: { status, message } }))
  }
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', ...(init?.headers ?? {}) },
  })
  const text = await res.text()
  const data = parseJSONSafe(text)
  if (!res.ok) {
    const msg = data?.error || (text && text.length < 200 ? text.trim() : '') || `Errore HTTP ${res.status}`
    if (path !== '/api/me' && path !== '/api/cloud/subscription') {
      notifyHTTPStatus(res.status, msg)
    }
    throw new ApiError(res.status, msg)
  }
  return data as T
}

export async function uploadAttachment(
  file: File,
  entityType: 'club_logo' | 'club_signature' | 'medical_certificate' | 'athlete_document',
  entityId: string,
  label = ''
): Promise<Attachment> {
  const fd = new FormData()
  fd.append('file', file)
  fd.append('entity_type', entityType)
  fd.append('entity_id', entityId)
  if (label) fd.append('label', label)
  const res = await fetch('/api/attachments', {
    method: 'POST',
    credentials: 'same-origin',
    body: fd,
  })
  const text = await res.text()
  const data = parseJSONSafe(text)
  if (!res.ok) {
    const msg = data?.error || `Errore upload HTTP ${res.status}`
    notifyHTTPStatus(res.status, msg)
    throw new ApiError(res.status, msg)
  }
  return data as Attachment
}

export function formatEuro(cents: number): string {
  return new Intl.NumberFormat('it-IT', {
    style: 'currency',
    currency: 'EUR',
  }).format((cents || 0) / 100)
}

export function formatDateIT(iso: string): string {
  if (!iso) return '—'
  const parts = iso.slice(0, 10).split('-')
  if (parts.length !== 3) return iso
  return `${parts[2]}/${parts[1]}/${parts[0]}`
}
