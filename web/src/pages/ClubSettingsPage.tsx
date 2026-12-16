import { useEffect, useState, type ChangeEvent, type FormEvent } from 'react'
import { Download, Plus, CheckCircle2, Upload, Trash2, X, Mail, Play, Globe, CreditCard, Copy, Check, MessageCircle, Send, ExternalLink, ShieldCheck } from 'lucide-react'
import { apiFetch, calculateStripeFee, formatDateIT, formatEuro, uploadAttachment, type CloudSubscription, type Club, type Season, type StripePaymentSettings } from '../lib/api'

interface BridgeSettings {
  enabled: boolean
  relay_url: string
  slug: string
  token: string
  domain: string
  state: string
  public_url: string
  last_error: string
}

interface NotifySettings {
  enabled: boolean
  provider: 'smtp' | 'relay'
  smtp_host: string
  smtp_port: number
  smtp_user: string
  smtp_password: string
  from_name: string
  from_email: string
  relay_url: string
  relay_token: string
  medical_lead_days: string
  fee_overdue_days: string
  medical_subject: string
  medical_body: string
  fee_subject: string
  fee_body: string
  whatsapp_enabled: boolean
  whatsapp_default_country_code: string
  whatsapp_phone_number_id: string
  whatsapp_access_token: string
  has_whatsapp_access_token: boolean
  whatsapp_access_token_hint: string
  whatsapp_api_version: string
  whatsapp_template_lang: string
  whatsapp_medical_template_name: string
  whatsapp_fee_template_name: string
  whatsapp_medical_body: string
  whatsapp_fee_body: string
  whatsapp_convocation_body: string
  whatsapp_enrollment_body: string
}

export type ClubTab = 'fiscal' | 'brand' | 'seasons' | 'notifications' | 'payments' | 'bridge' | 'billing'

export function ClubSettingsPage({
  onSeasonChanged,
  initialTab,
  cloudSub,
  billingBusy = false,
  onStartStripeCheckout,
  onOpenStripePortal,
}: {
  onSeasonChanged: () => void
  initialTab?: ClubTab
  cloudSub?: CloudSubscription | null
  billingBusy?: boolean
  onStartStripeCheckout?: (plan: 'monthly' | 'yearly') => void
  onOpenStripePortal?: () => void
}) {
  const [clubTab, setClubTab] = useState<ClubTab>(initialTab || 'fiscal')
  const [club, setClub] = useState<Club | null>(null)
  const [seasons, setSeasons] = useState<Season[]>([])
  const [newSeason, setNewSeason] = useState('')
  const [newSport, setNewSport] = useState('')
  const [newAffEntity, setNewAffEntity] = useState('')
  const [newAffCode, setNewAffCode] = useState('')
  const [saved, setSaved] = useState(false)
  const [uploadError, setUploadError] = useState('')
  const [uploading, setUploading] = useState<'logo' | 'signature' | null>(null)
  const [notif, setNotif] = useState<NotifySettings | null>(null)
  const [notifMsg, setNotifMsg] = useState('')
  const [waTestPhone, setWaTestPhone] = useState('')
  const [waTestMsg, setWaTestMsg] = useState('')
  const [waTestErr, setWaTestErr] = useState('')
  const [waTesting, setWaTesting] = useState(false)
  const [bridge, setBridge] = useState<BridgeSettings | null>(null)
  const [stripeCfg, setStripeCfg] = useState<StripePaymentSettings | null>(null)
  const [stripeSecretInput, setStripeSecretInput] = useState('')
  const [stripeWebhookInput, setStripeWebhookInput] = useState('')
  const [stripeMsg, setStripeMsg] = useState('')
  const [stripeErr, setStripeErr] = useState('')
  const [stripeTesting, setStripeTesting] = useState(false)
  const [webhookCopied, setWebhookCopied] = useState(false)
  const [wallets, setWallets] = useState<{ id: string; name: string }[]>([])

  function load() {
    apiFetch<Club>('/api/club').then(setClub).catch(() => {})
    apiFetch<Season[]>('/api/seasons').then(setSeasons).catch(() => {})
    apiFetch<NotifySettings>('/api/notifications/settings').then(setNotif).catch(() => {})
    apiFetch<BridgeSettings>('/api/bridge/settings').then(setBridge).catch(() => {})
    apiFetch<StripePaymentSettings>('/api/payments/stripe/settings').then(setStripeCfg).catch(() => {})
    apiFetch<{ id: string; name: string }[]>('/api/wallets').then(setWallets).catch(() => {})
  }

  useEffect(load, [])

  useEffect(() => {
    if (initialTab) {
      setClubTab(initialTab)
    }
  }, [initialTab])

  async function saveClub(e: FormEvent) {
    e.preventDefault()
    if (!club) return
    const updated = await apiFetch<Club>('/api/club', { method: 'PUT', body: JSON.stringify(club) })
    setClub(updated)
    setSaved(true)
    setTimeout(() => setSaved(false), 2500)
    onSeasonChanged()
  }

  async function handleAssetUpload(kind: 'logo' | 'signature', e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file || !club) return
    setUploadError('')
    setUploading(kind)
    try {
      const att = await uploadAttachment(file, kind === 'logo' ? 'club_logo' : 'club_signature', club.id)
      setClub((prev) =>
        prev
          ? kind === 'logo'
            ? { ...prev, logo_attachment_id: att.id, logo_url: att.url }
            : { ...prev, signature_attachment_id: att.id, signature_url: att.url }
          : prev
      )
    } catch (err) {
      setUploadError(err instanceof Error ? err.message : 'Errore caricamento file')
    } finally {
      setUploading(null)
    }
  }

  async function removeAsset(kind: 'logo' | 'signature', attachmentId: string) {
    if (!attachmentId) return
    await apiFetch(`/api/attachments/${attachmentId}`, { method: 'DELETE' })
    setClub((prev) =>
      prev
        ? kind === 'logo'
          ? { ...prev, logo_attachment_id: '', logo_url: '' }
          : { ...prev, signature_attachment_id: '', signature_url: '' }
        : prev
    )
  }

  function addSport() {
    if (!club) return
    const s = newSport.trim()
    if (!s || club.sports.includes(s)) return
    setClub({ ...club, sports: [...club.sports, s] })
    setNewSport('')
  }

  function addAffiliation() {
    if (!club) return
    const entity = newAffEntity.trim()
    if (!entity) return
    setClub({
      ...club,
      affiliations: [...club.affiliations, { entity, code: newAffCode.trim() }],
    })
    setNewAffEntity('')
    setNewAffCode('')
  }

  async function addSeason(e: FormEvent) {
    e.preventDefault()
    if (!newSeason.trim()) return
    await apiFetch('/api/seasons', { method: 'POST', body: JSON.stringify({ name: newSeason.trim() }) })
    setNewSeason('')
    load()
  }

  async function activateSeason(id: string) {
    await apiFetch(`/api/seasons/${id}/activate`, { method: 'POST' })
    load()
    onSeasonChanged()
  }

  async function saveNotif(e: FormEvent) {
    e.preventDefault()
    if (!notif) return
    const updated = await apiFetch<NotifySettings>('/api/notifications/settings', {
      method: 'PUT',
      body: JSON.stringify(notif),
    })
    setNotif(updated)
    setNotifMsg('Impostazioni notifiche (Email & WhatsApp) salvate')
    setTimeout(() => setNotifMsg(''), 3000)
  }

  async function testWhatsApp() {
    if (!waTestPhone.trim()) {
      setWaTestErr('Inserisci un numero di telefono per il test (es. +39 333 1234567)')
      return
    }
    setWaTesting(true)
    setWaTestMsg('')
    setWaTestErr('')
    try {
      const res = await apiFetch<{ status: string; to: string }>('/api/notifications/whatsapp/test', {
        method: 'POST',
        body: JSON.stringify({ to: waTestPhone.trim() }),
      })
      setWaTestMsg(`Messaggio WhatsApp inviato a ${res.to}`)
    } catch (err) {
      setWaTestErr(err instanceof Error ? err.message : 'Errore invio WhatsApp')
    } finally {
      setWaTesting(false)
    }
  }

  async function saveBridge(e: FormEvent) {
    e.preventDefault()
    if (!bridge) return
    const updated = await apiFetch<BridgeSettings>('/api/bridge/settings', { method: 'PUT', body: JSON.stringify(bridge) })
    setBridge(updated)
  }

  async function startBridgeTrial() {
    if (!bridge) return
    try {
      await apiFetch('/api/bridge/start-trial', {
        method: 'POST',
        body: JSON.stringify({ relay_url: bridge.relay_url, slug: bridge.slug }),
      })
      const updated = await apiFetch<BridgeSettings>('/api/bridge/settings')
      setBridge(updated)
    } catch (err) {
      setBridge({ ...bridge, last_error: err instanceof Error ? err.message : 'Errore attivazione prova' })
    }
  }

  async function runNotifCheck(dryRun: boolean) {
    const res = await apiFetch<{
      medical_checked: number
      fee_checked: number
      sent: number
      failed: number
      dry_run: number
      whatsapp_sent?: number
      whatsapp_failed?: number
      whatsapp_dry_run?: number
    }>('/api/notifications/run-now', { method: 'POST', body: JSON.stringify({ dry_run: dryRun }) })
    setNotifMsg(
      dryRun
        ? `Simulazione: ${res.dry_run} promemoria da inviare (di cui WhatsApp: ${res.whatsapp_dry_run || 0}; visite: ${res.medical_checked}, quote: ${res.fee_checked})`
        : `Inviati: ${res.sent} (WhatsApp: ${res.whatsapp_sent || 0}), falliti: ${res.failed}`
    )
  }

  async function saveStripe(e: FormEvent) {
    e.preventDefault()
    if (!stripeCfg) return
    setStripeMsg('')
    setStripeErr('')
    try {
      const updated = await apiFetch<StripePaymentSettings>('/api/payments/stripe/settings', {
        method: 'PUT',
        body: JSON.stringify({
          enabled: stripeCfg.enabled,
          publishable_key: stripeCfg.publishable_key,
          secret_key: stripeSecretInput.trim(),
          webhook_secret: stripeWebhookInput.trim(),
          fee_mode: stripeCfg.fee_mode,
          fee_percent_bps: stripeCfg.fee_percent_bps,
          fee_fixed_cents: stripeCfg.fee_fixed_cents,
          default_wallet_id: stripeCfg.default_wallet_id,
        }),
      })
      setStripeCfg(updated)
      setStripeSecretInput('')
      setStripeWebhookInput('')
      setStripeMsg('Impostazioni Stripe salvate.')
    } catch (err: any) {
      setStripeErr(err.message || 'Errore salvataggio impostazioni Stripe')
    }
  }

  async function testStripeConnection() {
    setStripeMsg('')
    setStripeErr('')
    setStripeTesting(true)
    try {
      const res = await apiFetch<{
        ok: boolean
        account_id: string
        email: string
        business_name: string
        charges_enabled: boolean
        live_mode: boolean
      }>('/api/payments/stripe/test', {
        method: 'POST',
        body: JSON.stringify({ secret_key: stripeSecretInput.trim() }),
      })
      const modeLabel = res.live_mode ? 'LIVE' : 'TEST'
      const namePart = res.business_name || res.email || res.account_id
      setStripeMsg(
        `Connessione Stripe riuscita (${modeLabel}): ${namePart} · ID ${res.account_id} · Addebiti ${
          res.charges_enabled ? 'attivi' : 'non ancora attivi'
        }`
      )
    } catch (err: any) {
      setStripeErr(err.message || 'Test connessione Stripe fallito')
    } finally {
      setStripeTesting(false)
    }
  }

  if (!club) return <div className="text-sm text-slate-500">Caricamento dati società...</div>

  const clubTabs: { id: ClubTab; label: string }[] = [
    { id: 'fiscal', label: 'Generale & Dati fiscali' },
    { id: 'brand', label: 'Logo & Firma presidente' },
    { id: 'seasons', label: 'Stagioni sportive' },
    { id: 'notifications', label: 'Email, WhatsApp & Promemoria' },
    { id: 'payments', label: 'Pagamenti Stripe' },
    { id: 'bridge', label: 'Bridge HTTPS & Backup' },
    ...(cloudSub ? [{ id: 'billing' as ClubTab, label: 'Abbonamento Cloud' }] : []),
  ]

  return (
    <div className="space-y-6 max-w-5xl">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">Club</h1>
          <p className="text-sm text-slate-500">
            Da questa sezione gestisci profilo fiscale ASD/SSD, logo, firma presidente, stagioni e backup.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <a
            href="/api/club/backup"
            className="inline-flex items-center gap-2 bg-slate-900 hover:bg-slate-800 text-white px-3.5 py-2 rounded-lg text-xs font-medium"
          >
            <Download className="w-3.5 h-3.5" />
            Backup completo (.zip)
          </a>
          <a
            href="/api/club/backup?format=db"
            className="inline-flex items-center gap-1.5 border border-slate-200 bg-white hover:bg-slate-50 text-slate-700 px-3 py-2 rounded-lg text-xs font-medium"
            title="Solo database SQLite senza allegati"
          >
            Solo .db
          </a>
        </div>
      </div>

      {/* Horizontal Underline Tabs (Golee-style) */}
      <div className="border-b border-slate-200 flex items-center gap-1 overflow-x-auto">
        {clubTabs.map((t) => {
          const active = clubTab === t.id
          return (
            <button
              key={t.id}
              type="button"
              onClick={() => setClubTab(t.id)}
              className={`px-3.5 py-2.5 text-sm font-medium whitespace-nowrap border-b-2 transition -mb-px ${
                active
                  ? 'border-emerald-600 text-emerald-700 font-semibold'
                  : 'border-transparent text-slate-500 hover:text-slate-800 hover:border-slate-300'
              }`}
            >
              {t.label}
            </button>
          )
        })}
      </div>

      {/* Identity & Branding */}
      {clubTab === 'brand' && (
      <div className="bg-white rounded-2xl border border-slate-200/80 p-6 space-y-4 shadow-2xs">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="font-semibold text-slate-900">Logo, firma presidente e colore</h3>
            <p className="text-xs text-slate-500">
              Vengono inclusi automaticamente nelle ricevute e nei documenti stampabili
            </p>
          </div>
          <div className="flex items-center gap-2">
            <label className="text-xs font-medium text-slate-600">Colore brand</label>
            <input
              type="color"
              value={club.brand_color || '#059669'}
              onChange={(e) => setClub({ ...club, brand_color: e.target.value })}
              className="h-8 w-10 rounded border border-slate-300 cursor-pointer"
            />
            <span className="text-xs font-mono text-slate-500">{club.brand_color || '#059669'}</span>
          </div>
        </div>

        {uploadError && (
          <div className="text-xs text-red-700 bg-red-50 border border-red-200 rounded-lg px-3 py-2">{uploadError}</div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {/* Club Logo */}
          <div className="border border-slate-200 rounded-xl p-4 flex flex-col justify-between gap-3">
            <div className="text-xs font-semibold text-slate-600 uppercase">Logo società</div>
            <div className="h-24 rounded-lg bg-slate-50 border border-dashed border-slate-200 flex items-center justify-center overflow-hidden p-2">
              {club.logo_url ? (
                <img src={club.logo_url} alt="Logo società" className="max-h-full max-w-full object-contain" />
              ) : (
                <span className="text-xs text-slate-400">Nessun logo caricato</span>
              )}
            </div>
            <div className="flex items-center gap-2">
              <label className="inline-flex items-center gap-1.5 bg-slate-900 hover:bg-slate-800 text-white px-3 py-1.5 rounded-lg text-xs font-medium cursor-pointer">
                <Upload className="w-3.5 h-3.5" />
                {uploading === 'logo' ? 'Caricamento...' : 'Carica logo'}
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp,image/gif"
                  onChange={(e) => handleAssetUpload('logo', e)}
                  className="hidden"
                />
              </label>
              {club.logo_attachment_id && (
                <button
                  type="button"
                  onClick={() => removeAsset('logo', club.logo_attachment_id)}
                  className="inline-flex items-center gap-1 text-xs text-red-600 hover:text-red-700 px-2 py-1.5"
                >
                  <Trash2 className="w-3.5 h-3.5" /> Rimuovi
                </button>
              )}
            </div>
          </div>

          {/* President Signature / Stamp */}
          <div className="border border-slate-200 rounded-xl p-4 flex flex-col justify-between gap-3">
            <div className="text-xs font-semibold text-slate-600 uppercase">Firma / Timbro Presidente</div>
            <div className="h-24 rounded-lg bg-slate-50 border border-dashed border-slate-200 flex items-center justify-center overflow-hidden p-2">
              {club.signature_url ? (
                <img
                  src={club.signature_url}
                  alt="Firma presidente"
                  className="max-h-full max-w-full object-contain"
                />
              ) : (
                <span className="text-xs text-slate-400">Nessuna firma caricata</span>
              )}
            </div>
            <div className="flex items-center gap-2">
              <label className="inline-flex items-center gap-1.5 bg-slate-900 hover:bg-slate-800 text-white px-3 py-1.5 rounded-lg text-xs font-medium cursor-pointer">
                <Upload className="w-3.5 h-3.5" />
                {uploading === 'signature' ? 'Caricamento...' : 'Carica firma'}
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp,image/gif"
                  onChange={(e) => handleAssetUpload('signature', e)}
                  className="hidden"
                />
              </label>
              {club.signature_attachment_id && (
                <button
                  type="button"
                  onClick={() => removeAsset('signature', club.signature_attachment_id)}
                  className="inline-flex items-center gap-1 text-xs text-red-600 hover:text-red-700 px-2 py-1.5"
                >
                  <Trash2 className="w-3.5 h-3.5" /> Rimuovi
                </button>
              )}
            </div>
          </div>
        </div>
      </div>
      )}

      {/* Main Fiscal Profile Form */}
      {clubTab === 'fiscal' && (
      <form onSubmit={saveClub} className="bg-white rounded-2xl border border-slate-200/80 p-6 space-y-6 shadow-2xs">
        <div className="space-y-4">
          <h3 className="font-semibold text-slate-900">Dati anagrafici e fiscali</h3>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="sm:col-span-2">
              <label className="block text-xs font-medium text-slate-600 mb-1">Denominazione *</label>
              <input
                required
                value={club.name}
                onChange={(e) => setClub({ ...club, name: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Forma giuridica</label>
              <select
                value={club.legal_form || 'ASD'}
                onChange={(e) => setClub({ ...club, legal_form: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="ASD">ASD — Associazione Sportiva Dilettantistica</option>
                <option value="SSD">SSD — Società Sportiva Dilettantistica a r.l.</option>
                <option value="APS">APS — Associazione di Promozione Sociale</option>
                <option value="ETS">ETS — Ente del Terzo Settore</option>
                <option value="Altro">Altro</option>
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Anno di fondazione</label>
              <input
                type="number"
                min={1850}
                max={2100}
                placeholder="es. 2012"
                value={club.foundation_year || ''}
                onChange={(e) => setClub({ ...club, foundation_year: parseInt(e.target.value, 10) || 0 })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Codice Fiscale</label>
              <input
                value={club.tax_code}
                onChange={(e) => setClub({ ...club, tax_code: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Partita IVA (opzionale)</label>
              <input
                value={club.vat_number}
                onChange={(e) => setClub({ ...club, vat_number: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Regime fiscale</label>
              <select
                value={club.fiscal_regime}
                onChange={(e) => setClub({ ...club, fiscal_regime: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Non specificato</option>
                <option value="l398_1991">Legge 398/1991 (forfettario ASD/SSD)</option>
                <option value="istituzionale">Solo attività istituzionale (no P.IVA)</option>
                <option value="ordinario">Regime ordinario</option>
                <option value="ets_forfettario">Regime forfettario ETS</option>
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Regime contabile</label>
              <select
                value={club.accounting_regime}
                onChange={(e) => setClub({ ...club, accounting_regime: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Non specificato</option>
                <option value="cassa">Rendiconto per cassa</option>
                <option value="competenza">Bilancio per competenza (partita doppia)</option>
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Codice ATECO</label>
              <input
                placeholder="es. 93.12.00"
                value={club.ateco_code}
                onChange={(e) => setClub({ ...club, ateco_code: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Codice destinatario SDI</label>
              <input
                maxLength={7}
                placeholder="es. 0000000"
                value={club.sdi_code}
                onChange={(e) => setClub({ ...club, sdi_code: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Indirizzo sede legale</label>
              <input
                value={club.address}
                onChange={(e) => setClub({ ...club, address: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Città (CAP / Prov.)</label>
              <input
                value={club.city}
                onChange={(e) => setClub({ ...club, city: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Email</label>
              <input
                type="email"
                value={club.email}
                onChange={(e) => setClub({ ...club, email: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">PEC</label>
              <input
                type="email"
                placeholder="es. asd@pec.it"
                value={club.pec}
                onChange={(e) => setClub({ ...club, pec: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Telefono</label>
              <input
                value={club.phone}
                onChange={(e) => setClub({ ...club, phone: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
          </div>
        </div>

        <div className="pt-4 border-t border-slate-100 space-y-4">
          <h3 className="font-semibold text-slate-900">Legale rappresentante e conto bancario</h3>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Presidente / Legale Rapp.</label>
              <input
                value={club.president_name}
                onChange={(e) => setClub({ ...club, president_name: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">C.F. Legale Rappresentante</label>
              <input
                value={club.president_tax_code}
                onChange={(e) => setClub({ ...club, president_tax_code: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">Istituto bancario</label>
              <input
                placeholder="es. Banca Etica / Intesa Sanpaolo"
                value={club.bank_name}
                onChange={(e) => setClub({ ...club, bank_name: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-600 mb-1">IBAN</label>
              <input
                value={club.iban}
                onChange={(e) => setClub({ ...club, iban: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
              />
            </div>
          </div>
        </div>

        <div className="pt-4 border-t border-slate-100 space-y-4">
          <h3 className="font-semibold text-slate-900">Discipline sportive e affiliazioni (FSN / EPS)</h3>
          {/* Sports */}
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Sport praticati</label>
            <div className="flex flex-wrap gap-1.5 mb-2">
              {club.sports.map((sp) => (
                <span
                  key={sp}
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-emerald-50 text-emerald-800 text-xs font-medium"
                >
                  {sp}
                  <button
                    type="button"
                    onClick={() => setClub({ ...club, sports: club.sports.filter((x) => x !== sp) })}
                    className="hover:text-red-600"
                  >
                    <X className="w-3 h-3" />
                  </button>
                </span>
              ))}
            </div>
            <div className="flex gap-2 max-w-md">
              <input
                value={newSport}
                onChange={(e) => setNewSport(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault()
                    addSport()
                  }
                }}
                placeholder="es. Pallavolo, Judo, Calcio..."
                className="flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
              <button
                type="button"
                onClick={addSport}
                className="inline-flex items-center gap-1 border border-slate-300 hover:bg-slate-50 px-3 py-1.5 rounded-lg text-xs font-medium"
              >
                <Plus className="w-3.5 h-3.5" /> Aggiungi
              </button>
            </div>
          </div>

          {/* Affiliations */}
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">
              Affiliazioni Federazioni / Enti di Promozione (CSI, UISP, FIPAV, CONI...)
            </label>
            <div className="space-y-1.5 mb-2">
              {club.affiliations.map((af, idx) => (
                <div
                  key={`${af.entity}-${idx}`}
                  className="flex items-center justify-between bg-slate-50 border border-slate-200 rounded-lg px-3 py-1.5 text-xs"
                >
                  <span>
                    <strong className="text-slate-900">{af.entity}</strong>
                    {af.code && <span className="text-slate-500"> · Codice: {af.code}</span>}
                  </span>
                  <button
                    type="button"
                    onClick={() =>
                      setClub({ ...club, affiliations: club.affiliations.filter((_, i) => i !== idx) })
                    }
                    className="text-slate-400 hover:text-red-600"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              ))}
            </div>
            <div className="flex flex-wrap gap-2">
              <input
                value={newAffEntity}
                onChange={(e) => setNewAffEntity(e.target.value)}
                placeholder="Ente / Federazione (es. CSI)"
                className="flex-1 min-w-[180px] rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
              <input
                value={newAffCode}
                onChange={(e) => setNewAffCode(e.target.value)}
                placeholder="Codice affiliazione (opz.)"
                className="w-48 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
              <button
                type="button"
                onClick={addAffiliation}
                className="inline-flex items-center gap-1 border border-slate-300 hover:bg-slate-50 px-3 py-1.5 rounded-lg text-xs font-medium"
              >
                <Plus className="w-3.5 h-3.5" /> Aggiungi affiliazione
              </button>
            </div>
          </div>
        </div>

        <div className="flex items-center gap-3 pt-2">
          <button className="bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
            Salva dati società
          </button>
          {saved && (
            <span className="text-sm text-emerald-700 inline-flex items-center gap-1">
              <CheckCircle2 className="w-4 h-4" /> Salvato
            </span>
          )}
        </div>
      </form>
      )}

      {clubTab === 'seasons' && (
      <div className="bg-white rounded-2xl border border-slate-200/80 p-6 space-y-4 shadow-2xs">
        <h3 className="font-semibold text-slate-900">Stagioni sportive</h3>
        <form onSubmit={addSeason} className="flex gap-2 max-w-md">
          <input
            value={newSeason}
            onChange={(e) => setNewSeason(e.target.value)}
            placeholder="es. 2027/28"
            className="flex-1 rounded-lg border border-slate-300 px-3 py-2 text-sm"
          />
          <button className="inline-flex items-center gap-1 bg-slate-900 text-white px-3 py-2 rounded-lg text-sm">
            <Plus className="w-4 h-4" /> Aggiungi
          </button>
        </form>
        <div className="flex flex-wrap gap-2">
          {seasons.map((s) => (
            <button
              key={s.id}
              onClick={() => !s.is_active && activateSeason(s.id)}
              className={`px-3 py-1.5 rounded-lg text-sm border transition ${
                s.is_active
                  ? 'bg-emerald-50 border-emerald-500 text-emerald-800 font-semibold'
                  : 'bg-white border-slate-200 text-slate-700 hover:border-slate-400'
              }`}
            >
              {s.name} {s.is_active && '· Attiva'}
            </button>
          ))}
        </div>
      </div>
      )}

      {/* Automated Email Notifications (#8) */}
      {clubTab === 'notifications' && notif && (
        <form onSubmit={saveNotif} className="bg-white rounded-2xl border border-slate-200/80 p-6 space-y-4 shadow-2xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="font-semibold text-slate-900 inline-flex items-center gap-1.5">
                <Mail className="w-4 h-4 text-emerald-600" /> Promemoria Email Automatici (Visite & Quote)
              </h3>
              <p className="text-xs text-slate-500">
                Controllo giornaliero automatico con SMTP personalizzato o Bridge Relay gestito
              </p>
            </div>
            <label className="inline-flex items-center gap-2 text-xs font-medium text-slate-700">
              <input
                type="checkbox"
                checked={notif.enabled}
                onChange={(e) => setNotif({ ...notif, enabled: e.target.checked })}
              />
              Attiva scheduler giornaliero
            </label>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <select
              value={notif.provider}
              onChange={(e) => setNotif({ ...notif, provider: e.target.value as 'smtp' | 'relay' })}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              <option value="smtp">SMTP personalizzato (gratuito)</option>
              <option value="relay">Bridge / Cloud Managed Relay</option>
            </select>
            <input
              placeholder="Nome mittente"
              value={notif.from_name}
              onChange={(e) => setNotif({ ...notif, from_name: e.target.value })}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              type="email"
              placeholder="Email mittente"
              value={notif.from_email}
              onChange={(e) => setNotif({ ...notif, from_email: e.target.value })}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>

          {notif.provider === 'smtp' ? (
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
              <input
                placeholder="Host SMTP (es. smtp.aruba.it)"
                value={notif.smtp_host}
                onChange={(e) => setNotif({ ...notif, smtp_host: e.target.value })}
                className="sm:col-span-2 rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                type="number"
                placeholder="Porta (587)"
                value={notif.smtp_port}
                onChange={(e) => setNotif({ ...notif, smtp_port: parseInt(e.target.value, 10) || 587 })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                placeholder="Utente SMTP"
                value={notif.smtp_user}
                onChange={(e) => setNotif({ ...notif, smtp_user: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                type="password"
                placeholder="Password SMTP"
                value={notif.smtp_password}
                onChange={(e) => setNotif({ ...notif, smtp_password: e.target.value })}
                className="sm:col-span-2 rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
          ) : (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <input
                placeholder="URL Relay (es. https://relay.miaasd.org)"
                value={notif.relay_url}
                onChange={(e) => setNotif({ ...notif, relay_url: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                type="password"
                placeholder="Token Relay"
                value={notif.relay_token}
                onChange={(e) => setNotif({ ...notif, relay_token: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block text-xs text-slate-600 mb-1">Giorni preavviso visite (es. 30,15,7,0)</label>
              <input
                value={notif.medical_lead_days}
                onChange={(e) => setNotif({ ...notif, medical_lead_days: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-600 mb-1">Giorni ritardo quote (es. 1,7,15)</label>
              <input
                value={notif.fee_overdue_days}
                onChange={(e) => setNotif({ ...notif, fee_overdue_days: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>
          </div>

          {notifMsg && <div className="text-xs text-emerald-700 bg-emerald-50 px-3 py-2 rounded-lg">{notifMsg}</div>}

          {/* WhatsApp Customizable Templates (1-tap wa.me + Cloud API) */}
          <div className="border-t border-slate-200 pt-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h4 className="font-semibold text-slate-900 inline-flex items-center gap-1.5">
                  <MessageCircle className="w-4 h-4 text-emerald-600" /> WhatsApp — Template Messaggi (1-tap wa.me)
                </h4>
                <p className="text-xs text-slate-500">
                  Personalizza i testi precompilati usati nei pulsanti WhatsApp rapidi (a costo zero) su visite, quote,
                  convocazioni e iscrizioni
                </p>
              </div>
              <div className="flex items-center gap-2">
                <label className="text-xs text-slate-600">Prefisso predefinito</label>
                <input
                  value={notif.whatsapp_default_country_code}
                  onChange={(e) => setNotif({ ...notif, whatsapp_default_country_code: e.target.value })}
                  placeholder="39"
                  className="w-20 rounded-lg border border-slate-300 px-2.5 py-1 text-xs font-mono"
                />
              </div>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              <div>
                <label className="block text-xs font-medium text-slate-700 mb-1">
                  Scadenza certificato medico
                  <span className="block font-normal text-[11px] text-slate-400">
                    Variabili: {'{{athlete_name}}'}, {'{{club_name}}'}, {'{{expires_at}}'}
                  </span>
                </label>
                <textarea
                  rows={3}
                  value={notif.whatsapp_medical_body}
                  onChange={(e) => setNotif({ ...notif, whatsapp_medical_body: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700 mb-1">
                  Promemoria quota scaduta / aperta
                  <span className="block font-normal text-[11px] text-slate-400">
                    Variabili: {'{{athlete_name}}'}, {'{{club_name}}'}, {'{{order_title}}'}, {'{{amount}}'}, {'{{due_date}}'}
                  </span>
                </label>
                <textarea
                  rows={3}
                  value={notif.whatsapp_fee_body}
                  onChange={(e) => setNotif({ ...notif, whatsapp_fee_body: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700 mb-1">
                  Convocazione evento / partita
                  <span className="block font-normal text-[11px] text-slate-400">
                    Variabili: {'{{athlete_name}}'}, {'{{club_name}}'}, {'{{event_title}}'}, {'{{event_date}}'}, {'{{event_location}}'}
                  </span>
                </label>
                <textarea
                  rows={3}
                  value={notif.whatsapp_convocation_body}
                  onChange={(e) => setNotif({ ...notif, whatsapp_convocation_body: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700 mb-1">
                  Condivisione link iscrizione online
                  <span className="block font-normal text-[11px] text-slate-400">
                    Variabili: {'{{club_name}}'}, {'{{form_title}}'}, {'{{enroll_url}}'}
                  </span>
                </label>
                <textarea
                  rows={3}
                  value={notif.whatsapp_enrollment_body}
                  onChange={(e) => setNotif({ ...notif, whatsapp_enrollment_body: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>
            </div>
          </div>

          {/* Optional Club-Owned Meta WhatsApp Business Cloud API */}
          <div className="border-t border-slate-200 pt-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h4 className="font-semibold text-slate-900 inline-flex items-center gap-1.5">
                  <MessageCircle className="w-4 h-4 text-emerald-600" /> Meta WhatsApp Business Cloud API (Opzionale)
                </h4>
                <p className="text-xs text-slate-500">
                  Collega il tuo account Meta Business per inviare automaticamente i promemoria programmati via API
                </p>
              </div>
              <label className="inline-flex items-center gap-2 text-xs font-medium text-slate-700">
                <input
                  type="checkbox"
                  checked={notif.whatsapp_enabled}
                  onChange={(e) => setNotif({ ...notif, whatsapp_enabled: e.target.checked })}
                />
                Attiva invii automatici WhatsApp
              </label>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
              <div>
                <label className="block text-xs text-slate-600 mb-1">Phone Number ID</label>
                <input
                  placeholder="es. 109876543210987"
                  value={notif.whatsapp_phone_number_id}
                  onChange={(e) => setNotif({ ...notif, whatsapp_phone_number_id: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-600 mb-1">
                  Access Token Meta {notif.has_whatsapp_access_token && <span className="text-emerald-700">({notif.whatsapp_access_token_hint})</span>}
                </label>
                <input
                  type="password"
                  placeholder={notif.has_whatsapp_access_token ? 'Lascia vuoto per mantenere il token' : 'EAAG...'}
                  value={notif.whatsapp_access_token}
                  onChange={(e) => setNotif({ ...notif, whatsapp_access_token: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-600 mb-1">Versione Graph API</label>
                <input
                  placeholder="v21.0"
                  value={notif.whatsapp_api_version}
                  onChange={(e) => setNotif({ ...notif, whatsapp_api_version: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-600 mb-1">Lingua template Meta</label>
                <input
                  placeholder="it"
                  value={notif.whatsapp_template_lang}
                  onChange={(e) => setNotif({ ...notif, whatsapp_template_lang: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                />
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="block text-xs text-slate-600 mb-1">
                  Nome template Meta per visite mediche (opzionale)
                </label>
                <input
                  placeholder="es. promemoria_visita_medica (vuoto = testo libero)"
                  value={notif.whatsapp_medical_template_name}
                  onChange={(e) => setNotif({ ...notif, whatsapp_medical_template_name: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-slate-600 mb-1">
                  Nome template Meta per quote scadute (opzionale)
                </label>
                <input
                  placeholder="es. promemoria_quota_scaduta (vuoto = testo libero)"
                  value={notif.whatsapp_fee_template_name}
                  onChange={(e) => setNotif({ ...notif, whatsapp_fee_template_name: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                />
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2 bg-slate-50 border border-slate-200 rounded-xl p-3">
              <input
                placeholder="Numero di test (es. +39 333 1234567)"
                value={waTestPhone}
                onChange={(e) => setWaTestPhone(e.target.value)}
                className="flex-1 min-w-[200px] rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs"
              />
              <button
                type="button"
                disabled={waTesting}
                onClick={testWhatsApp}
                className="inline-flex items-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white px-3 py-1.5 rounded-lg text-xs font-medium"
              >
                <Send className="w-3.5 h-3.5" /> {waTesting ? 'Invio...' : 'Testa WhatsApp API'}
              </button>
            </div>
            {waTestMsg && <div className="text-xs text-emerald-700 bg-emerald-50 px-3 py-2 rounded-lg">{waTestMsg}</div>}
            {waTestErr && <div className="text-xs text-rose-700 bg-rose-50 px-3 py-2 rounded-lg">{waTestErr}</div>}
          </div>

          <div className="flex flex-wrap items-center gap-2 pt-2">
            <button className="bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
              Salva impostazioni notifiche
            </button>
            <button
              type="button"
              onClick={() => runNotifCheck(true)}
              className="inline-flex items-center gap-1 border border-slate-300 bg-white hover:bg-slate-50 text-slate-700 px-3 py-2 rounded-lg text-xs font-medium"
            >
              <Play className="w-3.5 h-3.5" /> Simula controllo scadenze
            </button>
          </div>
        </form>
      )}

      {/* Built-in HTTPS Reverse Tunnel Bridge (#2) */}
      {clubTab === 'bridge' && bridge && (
        <form onSubmit={saveBridge} className="bg-white rounded-2xl border border-slate-200/80 p-6 space-y-4 shadow-2xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="font-semibold text-slate-900 inline-flex items-center gap-1.5">
                <Globe className="w-4 h-4 text-emerald-600" /> Accesso HTTPS pubblico (Reverse Tunnel Bridge)
              </h3>
              <p className="text-xs text-slate-500">
                Raggiungi i moduli di iscrizione e il portale soci da internet senza aprire porte sul router
              </p>
            </div>
            <span
              className={`px-2.5 py-1 rounded-full text-xs font-semibold ${
                bridge.state === 'connected'
                  ? 'bg-emerald-100 text-emerald-800'
                  : bridge.state === 'connecting'
                  ? 'bg-amber-100 text-amber-800'
                  : 'bg-slate-100 text-slate-600'
              }`}
            >
              {bridge.state}
            </span>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2">
            <label className="inline-flex items-center gap-2 text-xs font-medium text-slate-700">
              <input
                type="checkbox"
                checked={bridge.enabled}
                onChange={(e) => setBridge({ ...bridge, enabled: e.target.checked })}
              />
              Attiva tunnel HTTPS su porta 443 ({bridge.relay_url || 'https://relay.miaasd.org'})
            </label>
            {!bridge.token && (
              <button
                type="button"
                onClick={startBridgeTrial}
                className="bg-emerald-600 hover:bg-emerald-700 text-white px-3 py-1.5 rounded-lg text-xs font-medium"
              >
                Attiva prova gratuita 30 giorni (1 click)
              </button>
            )}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <input
              placeholder="Sottodominio società (es. volley-milano)"
              value={bridge.slug}
              onChange={(e) => setBridge({ ...bridge, slug: e.target.value })}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              type="password"
              placeholder="Token Relay (auto con prova 1-click)"
              value={bridge.token}
              onChange={(e) => setBridge({ ...bridge, token: e.target.value })}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              placeholder="URL Relay (https://relay.miaasd.org)"
              value={bridge.relay_url}
              onChange={(e) => setBridge({ ...bridge, relay_url: e.target.value })}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>

          {bridge.public_url && (
            <div className="text-xs text-emerald-800 bg-emerald-50 px-3 py-2 rounded-lg font-mono">
              URL pubblico: {bridge.public_url}
            </div>
          )}
          {bridge.last_error && (
            <div className="text-xs text-red-700 bg-red-50 px-3 py-2 rounded-lg">{bridge.last_error}</div>
          )}

          <button className="bg-slate-900 hover:bg-slate-800 text-white px-4 py-2 rounded-lg text-sm font-medium">
            Salva e applica Bridge
          </button>
        </form>
      )}

      {/* Direct Club Stripe Checkout Settings (MIAASD-27) */}
      {clubTab === 'payments' && stripeCfg && (() => {
        const webhookFullURL = `${window.location.origin}${stripeCfg.webhook_path}`
        const sample = calculateStripeFee(10000, stripeCfg.fee_mode, stripeCfg.fee_percent_bps, stripeCfg.fee_fixed_cents)
        return (
          <form onSubmit={saveStripe} className="bg-white rounded-2xl border border-slate-200/80 p-6 space-y-5 shadow-2xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <CreditCard className="w-5 h-5 text-emerald-600" />
                <div>
                  <h3 className="font-semibold text-slate-900">Incasso Quote Online con Stripe (0% commissioni MiaASD)</h3>
                  <p className="text-xs text-slate-500">
                    Collega il conto Stripe della tua società: i soci pagano dal Portale o da Link diretto, le rate si riconciliano e le ricevute vengono emesse in automatico.
                  </p>
                </div>
              </div>
              <label className="inline-flex items-center gap-2 text-sm font-medium text-slate-700">
                <input
                  type="checkbox"
                  checked={stripeCfg.enabled}
                  onChange={(e) => setStripeCfg({ ...stripeCfg, enabled: e.target.checked })}
                />
                Attivo
              </label>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <label className="block text-xs font-medium text-slate-600">
                Publishable Key (pk_live_... o pk_test_...)
                <input
                  placeholder="pk_live_..."
                  value={stripeCfg.publishable_key}
                  onChange={(e) => setStripeCfg({ ...stripeCfg, publishable_key: e.target.value })}
                  className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                />
              </label>
              <label className="block text-xs font-medium text-slate-600">
                Secret Key {stripeCfg.has_secret_key && <span className="text-emerald-700 font-normal">(salvata {stripeCfg.secret_key_hint})</span>}
                <input
                  type="password"
                  placeholder={stripeCfg.has_secret_key ? 'Lascia vuoto per mantenere quella salvata' : 'sk_live_... o sk_test_...'}
                  value={stripeSecretInput}
                  onChange={(e) => setStripeSecretInput(e.target.value)}
                  className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                />
              </label>
              <label className="block text-xs font-medium text-slate-600">
                Webhook Signing Secret {stripeCfg.has_webhook_secret && <span className="text-emerald-700 font-normal">(salvato {stripeCfg.webhook_secret_hint})</span>}
                <input
                  type="password"
                  placeholder={stripeCfg.has_webhook_secret ? 'Lascia vuoto per mantenere quello salvato' : 'whsec_...'}
                  value={stripeWebhookInput}
                  onChange={(e) => setStripeWebhookInput(e.target.value)}
                  className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
                />
              </label>
              <label className="block text-xs font-medium text-slate-600">
                Conto / Cassa di accredito automatico
                <select
                  value={stripeCfg.default_wallet_id}
                  onChange={(e) => setStripeCfg({ ...stripeCfg, default_wallet_id: e.target.value })}
                  className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm bg-white"
                >
                  <option value="">Conto principale predefinito</option>
                  {wallets.map((w) => (
                    <option key={w.id} value={w.id}>
                      {w.name}
                    </option>
                  ))}
                </select>
              </label>
            </div>

            <div className="rounded-xl bg-slate-50 border border-slate-200 p-4 space-y-2">
              <div className="text-xs font-semibold text-slate-700">Endpoint Webhook da configurare su Stripe Dashboard</div>
              <div className="flex items-center gap-2">
                <code className="flex-1 text-xs bg-white border border-slate-200 rounded-lg px-3 py-2 font-mono text-slate-800 break-all">
                  {webhookFullURL}
                </code>
                <button
                  type="button"
                  onClick={() => {
                    navigator.clipboard?.writeText(webhookFullURL)
                    setWebhookCopied(true)
                    setTimeout(() => setWebhookCopied(false), 2000)
                  }}
                  className="inline-flex items-center gap-1 border border-slate-300 bg-white hover:bg-slate-100 text-slate-700 px-3 py-2 rounded-lg text-xs font-medium"
                >
                  {webhookCopied ? <Check className="w-3.5 h-3.5 text-emerald-600" /> : <Copy className="w-3.5 h-3.5" />}
                  {webhookCopied ? 'Copiato' : 'Copia'}
                </button>
              </div>
              <p className="text-[11px] text-slate-500">
                Eventi consigliati: <code className="font-mono">checkout.session.completed</code> e <code className="font-mono">checkout.session.async_payment_succeeded</code>.
              </p>
            </div>

            <div className="rounded-xl border border-slate-200 p-4 space-y-3">
              <div className="text-sm font-semibold text-slate-900">Gestione commissioni Stripe</div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <label className={`flex items-start gap-2.5 p-3 rounded-xl border cursor-pointer ${stripeCfg.fee_mode === 'club_absorbs' ? 'border-emerald-500 bg-emerald-50/40' : 'border-slate-200'}`}>
                  <input
                    type="radio"
                    name="fee_mode"
                    checked={stripeCfg.fee_mode === 'club_absorbs'}
                    onChange={() => setStripeCfg({ ...stripeCfg, fee_mode: 'club_absorbs' })}
                    className="mt-0.5"
                  />
                  <div>
                    <div className="text-xs font-semibold text-slate-900">La società assorbe le commissioni</div>
                    <div className="text-[11px] text-slate-500">Il socio paga esattamente l’importo della quota.</div>
                  </div>
                </label>
                <label className={`flex items-start gap-2.5 p-3 rounded-xl border cursor-pointer ${stripeCfg.fee_mode === 'member_pays' ? 'border-emerald-500 bg-emerald-50/40' : 'border-slate-200'}`}>
                  <input
                    type="radio"
                    name="fee_mode"
                    checked={stripeCfg.fee_mode === 'member_pays'}
                    onChange={() => setStripeCfg({ ...stripeCfg, fee_mode: 'member_pays' })}
                    className="mt-0.5"
                  />
                  <div>
                    <div className="text-xs font-semibold text-slate-900">Il socio copre le commissioni Stripe</div>
                    <div className="text-[11px] text-slate-500">La commissione viene aggiunta al checkout così la società incassa il 100% netto.</div>
                  </div>
                </label>
              </div>

              {stripeCfg.fee_mode === 'member_pays' && (
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
                  <label className="block text-xs font-medium text-slate-600">
                    Percentuale Stripe (punti base: 150 = 1,50%)
                    <input
                      type="number"
                      min={0}
                      max={1500}
                      value={stripeCfg.fee_percent_bps}
                      onChange={(e) => setStripeCfg({ ...stripeCfg, fee_percent_bps: parseInt(e.target.value, 10) || 0 })}
                      className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                    />
                  </label>
                  <label className="block text-xs font-medium text-slate-600">
                    Quota fissa Stripe (centesimi: 25 = 0,25 €)
                    <input
                      type="number"
                      min={0}
                      max={500}
                      value={stripeCfg.fee_fixed_cents}
                      onChange={(e) => setStripeCfg({ ...stripeCfg, fee_fixed_cents: parseInt(e.target.value, 10) || 0 })}
                      className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                    />
                  </label>
                </div>
              )}

              <div className="text-xs text-slate-600 bg-slate-50 rounded-lg px-3 py-2">
                Esempio su quota <strong>€100,00</strong>: il socio paga <strong>{formatEuro(sample.totalCents)}</strong>
                {sample.feeCents > 0 ? ` (di cui ${formatEuro(sample.feeCents)} commissioni Stripe)` : ' (nessun sovrapprezzo)'} · quota accreditata <strong>€100,00</strong>.
              </div>
            </div>

            {stripeMsg && <div className="text-xs text-emerald-800 bg-emerald-50 border border-emerald-200 px-3 py-2 rounded-lg">{stripeMsg}</div>}
            {stripeErr && <div className="text-xs text-red-700 bg-red-50 border border-red-200 px-3 py-2 rounded-lg">{stripeErr}</div>}

            <div className="flex flex-wrap gap-2">
              <button className="bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
                Salva impostazioni Stripe
              </button>
              <button
                type="button"
                disabled={stripeTesting}
                onClick={testStripeConnection}
                className="inline-flex items-center gap-1.5 border border-slate-300 bg-white hover:bg-slate-50 disabled:opacity-50 text-slate-800 px-4 py-2 rounded-lg text-sm font-medium"
              >
                <CheckCircle2 className="w-4 h-4 text-emerald-600" />
                {stripeTesting ? 'Verifica in corso...' : 'Testa connessione Stripe'}
              </button>
            </div>
          </form>
        )
      })()}

      {/* Cloud Subscription & Automated Billing */}
      {clubTab === 'billing' && cloudSub && (() => {
        const pricing = cloudSub.pricing || {
          currency: 'EUR',
          monthly_cents: 700,
          yearly_cents: 6900,
          yearly_monthly_cents: 575,
          yearly_savings_percent: 18,
          trial_days: 30,
          monthly_enabled: cloudSub.stripe_enabled,
          yearly_enabled: cloudSub.stripe_enabled,
          stripe_enabled: cloudSub.stripe_enabled,
        }
        const planLabel =
          cloudSub.plan === 'saas_yearly'
            ? 'MiaASD Cloud Annuale'
            : cloudSub.plan === 'saas_monthly'
              ? 'MiaASD Cloud Mensile'
              : 'Prova gratuita MiaASD Cloud'
        const isPastDue = cloudSub.billing_status === 'past_due'
        const statusBadge = isPastDue
          ? { label: 'Pagamento in sospeso', cls: 'bg-amber-100 text-amber-800 border-amber-200' }
          : cloudSub.status === 'active'
            ? { label: 'Attivo', cls: 'bg-emerald-100 text-emerald-800 border-emerald-200' }
            : cloudSub.status === 'trial'
              ? { label: `Prova gratuita (${cloudSub.days_remaining} gg rimasti)`, cls: 'bg-sky-100 text-sky-800 border-sky-200' }
              : { label: cloudSub.status === 'suspended' ? 'Sospeso' : 'Scaduto', cls: 'bg-rose-100 text-rose-800 border-rose-200' }
        const renewalDate = cloudSub.status === 'active' ? cloudSub.paid_until : cloudSub.trial_expires_at

        return (
          <div className="space-y-5">
            {/* Current Plan Summary */}
            <div className="bg-white rounded-2xl border border-slate-200/80 p-6 shadow-2xs space-y-4">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div>
                  <div className="flex items-center gap-2.5">
                    <h2 className="text-base font-semibold text-slate-900">{planLabel}</h2>
                    <span className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-semibold border ${statusBadge.cls}`}>
                      {statusBadge.label}
                    </span>
                  </div>
                  <p className="text-xs text-slate-500 mt-1">
                    Spazio Cloud: <strong className="text-slate-700 font-mono">{cloudSub.slug}</strong>
                    {renewalDate && !renewalDate.startsWith('0001-') && (
                      <> · {cloudSub.status === 'active' ? 'Prossimo rinnovo / copertura fino al' : 'Scadenza prova'}: <strong className="text-slate-700">{formatDateIT(renewalDate)}</strong></>
                    )}
                  </p>
                </div>
                {cloudSub.has_customer && onOpenStripePortal && (
                  <button
                    type="button"
                    disabled={billingBusy}
                    onClick={onOpenStripePortal}
                    className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 hover:bg-slate-800 text-white text-xs font-medium disabled:opacity-50 transition"
                  >
                    <ExternalLink className="w-3.5 h-3.5" />
                    Gestisci fatture e carta (Stripe)
                  </button>
                )}
              </div>

              {isPastDue && (
                <div className="rounded-xl bg-amber-50 border border-amber-200 p-3.5 text-xs text-amber-900">
                  <strong>Attenzione:</strong> l&apos;ultimo addebito automatico non è andato a buon fine. Aggiorna il metodo di pagamento dal portale Stripe per evitare la sospensione dello spazio Cloud.
                </div>
              )}

              {cloudSub.cancel_at_period_end && (
                <div className="rounded-xl bg-slate-50 border border-slate-200 p-3.5 text-xs text-slate-700">
                  L&apos;abbonamento è impostato per non rinnovarsi al termine del periodo corrente. Puoi riattivarlo in qualsiasi momento dal portale Stripe.
                </div>
              )}
            </div>

            {/* Near-Cost Plan Cards */}
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              {/* Monthly Plan */}
              <div className={`bg-white rounded-2xl border p-6 shadow-2xs flex flex-col justify-between gap-4 ${cloudSub.plan === 'saas_monthly' && cloudSub.status === 'active' ? 'border-emerald-500 ring-1 ring-emerald-500/30' : 'border-slate-200/80'}`}>
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-semibold uppercase tracking-wider text-slate-500">Cloud Mensile</span>
                    {cloudSub.plan === 'saas_monthly' && cloudSub.status === 'active' && (
                      <span className="px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-100 text-emerald-800">Piano attuale</span>
                    )}
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    <span className="text-3xl font-extrabold text-slate-900">{formatEuro(pricing.monthly_cents)}</span>
                    <span className="text-sm text-slate-500">/ mese</span>
                  </div>
                  <p className="text-xs text-slate-500 mt-1">Zero vincoli annuali, disdici in 1 click dal portale Stripe.</p>
                  <ul className="mt-4 space-y-2 text-xs text-slate-700">
                    <li className="flex items-center gap-2"><CheckCircle2 className="w-3.5 h-3.5 text-emerald-600 shrink-0" /> Atleti, staff, gruppi e stagioni illimitati</li>
                    <li className="flex items-center gap-2"><CheckCircle2 className="w-3.5 h-3.5 text-emerald-600 shrink-0" /> Iscrizioni online, portale soci e ricevute 730</li>
                    <li className="flex items-center gap-2"><CheckCircle2 className="w-3.5 h-3.5 text-emerald-600 shrink-0" /> Fatturazione automatica Stripe</li>
                  </ul>
                </div>
                {onStartStripeCheckout && pricing.monthly_enabled ? (
                  <button
                    type="button"
                    disabled={billingBusy || (cloudSub.plan === 'saas_monthly' && cloudSub.status === 'active' && !cloudSub.cancel_at_period_end)}
                    onClick={() => onStartStripeCheckout('monthly')}
                    className="w-full py-2.5 px-4 rounded-xl border border-slate-300 bg-white hover:bg-slate-50 text-slate-900 text-sm font-semibold disabled:opacity-50 transition"
                  >
                    {cloudSub.plan === 'saas_monthly' && cloudSub.status === 'active' ? 'Piano attivo' : 'Attiva piano Mensile'}
                  </button>
                ) : (
                  <div className="text-xs text-slate-400">Checkout Stripe mensile non ancora configurato sul server.</div>
                )}
              </div>

              {/* Yearly Plan */}
              <div className={`bg-white rounded-2xl border-2 p-6 shadow-2xs flex flex-col justify-between gap-4 ${cloudSub.plan === 'saas_yearly' && cloudSub.status === 'active' ? 'border-emerald-600 ring-1 ring-emerald-500/30' : 'border-emerald-500'}`}>
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-semibold uppercase tracking-wider text-emerald-700">Cloud Annuale</span>
                    <span className="px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-600 text-white">
                      {cloudSub.plan === 'saas_yearly' && cloudSub.status === 'active'
                        ? 'Piano attuale'
                        : `Risparmi ${pricing.yearly_savings_percent}%`}
                    </span>
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    <span className="text-3xl font-extrabold text-slate-900">{formatEuro(pricing.yearly_cents)}</span>
                    <span className="text-sm text-slate-500">/ anno</span>
                  </div>
                  <p className="text-xs text-emerald-700 font-medium mt-1">
                    Solo {formatEuro(pricing.yearly_monthly_cents)}/mese · Oltre l&apos;85% in meno rispetto ai gestionali da €400–600/anno
                  </p>
                  <ul className="mt-4 space-y-2 text-xs text-slate-700">
                    <li className="flex items-center gap-2"><CheckCircle2 className="w-3.5 h-3.5 text-emerald-600 shrink-0" /> Tutto incluso nel piano Mensile, per 12 mesi</li>
                    <li className="flex items-center gap-2"><CheckCircle2 className="w-3.5 h-3.5 text-emerald-600 shrink-0" /> Un&apos;unica fattura annuale scaricabile da Stripe</li>
                    <li className="flex items-center gap-2"><CheckCircle2 className="w-3.5 h-3.5 text-emerald-600 shrink-0" /> Zero lock-in: esporta SQLite quando vuoi</li>
                  </ul>
                </div>
                {onStartStripeCheckout && pricing.yearly_enabled ? (
                  <button
                    type="button"
                    disabled={billingBusy || (cloudSub.plan === 'saas_yearly' && cloudSub.status === 'active' && !cloudSub.cancel_at_period_end)}
                    onClick={() => onStartStripeCheckout('yearly')}
                    className="w-full py-2.5 px-4 rounded-xl bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-semibold disabled:opacity-50 transition"
                  >
                    {cloudSub.plan === 'saas_yearly' && cloudSub.status === 'active' ? 'Piano attivo' : 'Attiva piano Annuale'}
                  </button>
                ) : (
                  <div className="text-xs text-slate-400">Checkout Stripe annuale non ancora configurato sul server.</div>
                )}
              </div>
            </div>

            {/* Zero Lock-In Guarantee */}
            <div className="bg-slate-50 rounded-2xl border border-slate-200/80 p-5 flex flex-wrap items-center justify-between gap-4">
              <div className="flex items-start gap-3">
                <ShieldCheck className="w-5 h-5 text-emerald-600 shrink-0 mt-0.5" />
                <div>
                  <div className="text-sm font-semibold text-slate-900">Garanzia Zero Lock-In (Open Source AGPL-3.0)</div>
                  <p className="text-xs text-slate-600 mt-0.5">
                    Anche se decidi di non rinnovare il Cloud, puoi sempre scaricare il backup completo (.zip con database SQLite e allegati) e continuare gratis sul tuo PC con la versione self-hosted.
                  </p>
                </div>
              </div>
              <a
                href="/api/club/backup"
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-slate-300 bg-white hover:bg-slate-100 text-slate-800 text-xs font-semibold shrink-0"
              >
                <Download className="w-3.5 h-3.5" />
                Scarica backup (.zip)
              </a>
            </div>
          </div>
        )
      })()}
    </div>
  )
}
