import { useEffect, useState, type FormEvent } from 'react'
import {
  CreditCard,
  ExternalLink,
  FileText,
  HeartPulse,
  LayoutGrid,
  Mail,
  MessageCircle,
  Paperclip,
  Phone,
  Save,
  Trash2,
  Upload,
  User,
  Users,
  X,
} from 'lucide-react'
import {
  apiFetch,
  formatDateIT,
  formatEuro,
  uploadAttachment,
  type Athlete,
  type Attachment,
  type Group,
  type Order,
} from '../lib/api'
import {
  buildWaMeUrl,
  DEFAULT_WHATSAPP_TEMPLATES,
  fetchWhatsAppTemplates,
  renderWhatsAppTemplate,
  type WhatsAppTemplates,
} from '../lib/whatsapp'

type DrawerTab = 'overview' | 'profile' | 'medical' | 'payments' | 'documents'

const medBadgeMap = {
  valid: 'bg-emerald-100 text-emerald-700',
  expiring: 'bg-amber-100 text-amber-700',
  expired: 'bg-rose-100 text-rose-700',
  missing: 'bg-slate-100 text-slate-600',
}

const medLabelMap = {
  valid: 'Valida',
  expiring: 'In scadenza',
  expired: 'Scaduta',
  missing: 'Mancante',
}

function calcAge(birthDate?: string): string {
  if (!birthDate) return ''
  const parts = birthDate.slice(0, 10).split('-').map(Number)
  if (parts.length !== 3 || parts.some(isNaN)) return ''
  const today = new Date()
  let age = today.getFullYear() - parts[0]
  const m = today.getMonth() + 1 - parts[1]
  if (m < 0 || (m === 0 && today.getDate() < parts[2])) age--
  return age >= 0 && age < 130 ? `${age} anni` : ''
}

function initials(a: Athlete): string {
  const f = (a.first_name || '').trim()[0] || ''
  const l = (a.last_name || '').trim()[0] || ''
  return (f + l).toUpperCase() || '?'
}

export function AthleteProfileDrawer({
  athlete,
  groups,
  seasonName,
  onClose,
  onUpdated,
}: {
  athlete: Athlete
  groups: Group[]
  seasonName?: string
  onClose: () => void
  onUpdated: () => void
}) {
  const [tab, setTab] = useState<DrawerTab>('overview')
  const [orders, setOrders] = useState<Order[]>([])
  const [docs, setDocs] = useState<Attachment[]>([])
  const [waTpl, setWaTpl] = useState<WhatsAppTemplates>(DEFAULT_WHATSAPP_TEMPLATES)
  const [saving, setSaving] = useState(false)
  const [feedback, setFeedback] = useState('')
  const [error, setError] = useState('')

  // Editable profile state
  const [form, setForm] = useState({
    first_name: athlete.first_name || '',
    last_name: athlete.last_name || '',
    tax_code: athlete.tax_code || '',
    birth_date: athlete.birth_date || '',
    email: athlete.email || '',
    phone: athlete.phone || '',
    address: athlete.address || '',
    guardian_name: athlete.guardian_name || '',
    guardian_tax_code: athlete.guardian_tax_code || '',
    guardian_email: athlete.guardian_email || '',
    guardian_phone: athlete.guardian_phone || '',
    notes: athlete.notes || '',
    group_ids: athlete.group_ids || [],
  })

  // Medical state
  const [medDate, setMedDate] = useState(athlete.medical_expires_at || '')
  const [medType, setMedType] = useState(athlete.medical_type || 'non_agonistico')
  const [medFile, setMedFile] = useState<File | null>(null)

  // Document upload state
  const [docLabel, setDocLabel] = useState('')
  const [docFile, setDocFile] = useState<File | null>(null)
  const [docKey, setDocKey] = useState(0)

  useEffect(() => {
    setForm({
      first_name: athlete.first_name || '',
      last_name: athlete.last_name || '',
      tax_code: athlete.tax_code || '',
      birth_date: athlete.birth_date || '',
      email: athlete.email || '',
      phone: athlete.phone || '',
      address: athlete.address || '',
      guardian_name: athlete.guardian_name || '',
      guardian_tax_code: athlete.guardian_tax_code || '',
      guardian_email: athlete.guardian_email || '',
      guardian_phone: athlete.guardian_phone || '',
      notes: athlete.notes || '',
      group_ids: athlete.group_ids || [],
    })
    setMedDate(athlete.medical_expires_at || '')
    setMedType(athlete.medical_type || 'non_agonistico')
    setMedFile(null)
    setFeedback('')
    setError('')
  }, [athlete])

  useEffect(() => {
    apiFetch<Order[]>('/api/orders')
      .then((all) => setOrders(all.filter((o) => o.athlete_id === athlete.id)))
      .catch(() => setOrders([]))
    apiFetch<Attachment[]>(`/api/attachments?entity_type=athlete_document&entity_id=${athlete.id}`)
      .then(setDocs)
      .catch(() => setDocs([]))
    fetchWhatsAppTemplates().then(setWaTpl).catch(() => {})
  }, [athlete.id])

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  async function saveProfile(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setFeedback('')
    setError('')
    try {
      await apiFetch(`/api/athletes/${athlete.id}`, {
        method: 'PUT',
        body: JSON.stringify(form),
      })
      setFeedback('Anagrafica salvata.')
      onUpdated()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Errore salvataggio')
    } finally {
      setSaving(false)
    }
  }

  async function saveMedical(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setFeedback('')
    setError('')
    try {
      let attachmentID = athlete.medical_attachment_id || ''
      if (medFile) {
        const up = await uploadAttachment(medFile, 'medical_certificate', athlete.id, 'Certificato medico')
        attachmentID = up.id
      }
      await apiFetch(`/api/athletes/${athlete.id}/medical`, {
        method: 'POST',
        body: JSON.stringify({
          cert_type: medType,
          expires_at: medDate,
          attachment_id: attachmentID,
        }),
      })
      setMedFile(null)
      setFeedback('Certificato medico aggiornato.')
      onUpdated()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Errore salvataggio certificato')
    } finally {
      setSaving(false)
    }
  }

  async function uploadDoc(e: FormEvent) {
    e.preventDefault()
    if (!docFile) return
    setSaving(true)
    setFeedback('')
    setError('')
    try {
      await uploadAttachment(docFile, 'athlete_document', athlete.id, docLabel || docFile.name)
      setDocLabel('')
      setDocFile(null)
      setDocKey((k) => k + 1)
      const list = await apiFetch<Attachment[]>(`/api/attachments?entity_type=athlete_document&entity_id=${athlete.id}`)
      setDocs(list)
      setFeedback('Documento caricato.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Errore caricamento file')
    } finally {
      setSaving(false)
    }
  }

  async function deleteDoc(id: string) {
    if (!confirm('Eliminare questo documento?')) return
    await apiFetch(`/api/attachments/${id}`, { method: 'DELETE' })
    setDocs((prev) => prev.filter((d) => d.id !== id))
  }

  const groupNames = Object.fromEntries(groups.map((g) => [g.id, g.name]))
  const totalDue = orders.reduce((s, o) => s + o.amount_cents, 0)
  const totalPaid = orders.reduce((s, o) => s + o.paid_cents, 0)
  const unpaidOrders = orders.filter((o) => o.status !== 'paid')
  const hasOverdue = unpaidOrders.length > 0
  const ageStr = calcAge(athlete.birth_date)
  const contactPhone = athlete.guardian_phone || athlete.phone
  const fullName = `${athlete.first_name} ${athlete.last_name}`.trim()
  const waChatUrl = contactPhone ? buildWaMeUrl(contactPhone, '', waTpl.default_country_code) : null
  const waMedicalUrl = contactPhone
    ? buildWaMeUrl(
        contactPhone,
        renderWhatsAppTemplate(waTpl.medical_body, {
          athlete_name: fullName,
          club_name: waTpl.club_name || 'la società',
          expires_at: athlete.medical_expires_at ? formatDateIT(athlete.medical_expires_at) : 'non presente',
        }),
        waTpl.default_country_code
      )
    : null
  const firstUnpaid = unpaidOrders[0]
  const waFirstFeeUrl =
    contactPhone && firstUnpaid
      ? buildWaMeUrl(
          contactPhone,
          renderWhatsAppTemplate(waTpl.fee_body, {
            athlete_name: fullName,
            club_name: waTpl.club_name || 'la società',
            order_title: firstUnpaid.title,
            amount: formatEuro(Math.max(0, firstUnpaid.amount_cents - firstUnpaid.paid_cents)),
            due_date: firstUnpaid.due_date ? formatDateIT(firstUnpaid.due_date) : 'da definire',
          }),
          waTpl.default_country_code
        )
      : null

  const nav: { id: DrawerTab; label: string; icon: typeof LayoutGrid }[] = [
    { id: 'overview', label: 'Panoramica', icon: LayoutGrid },
    { id: 'profile', label: 'Anagrafica e contatti', icon: User },
    { id: 'medical', label: 'Dati medici', icon: HeartPulse },
    { id: 'payments', label: 'Pagamenti', icon: CreditCard },
    { id: 'documents', label: 'Documenti', icon: FileText },
  ]

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-slate-900/35 backdrop-blur-[1px] flex justify-end no-print"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-5xl bg-white h-full shadow-2xl flex flex-col border-l border-slate-200 overflow-hidden"
      >
        {/* Sticky Drawer Header (Golee-style) */}
        <div className="px-6 py-4 border-b border-slate-200 flex items-center justify-between gap-4 bg-white shrink-0">
          <div className="flex items-center gap-3.5 min-w-0">
            <span className="w-11 h-11 rounded-full bg-slate-100 text-slate-700 font-bold text-sm flex items-center justify-center shrink-0">
              {initials(athlete)}
            </span>
            <div className="min-w-0">
              <h2 className="text-lg font-bold text-slate-900 truncate">
                {athlete.first_name} {athlete.last_name}
              </h2>
              <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-slate-500 mt-0.5">
                {ageStr && <span>{ageStr}</span>}
                {(athlete.phone || athlete.guardian_phone) && (
                  <span className="inline-flex items-center gap-1">
                    <Phone className="w-3 h-3 text-slate-400" />
                    {athlete.phone || athlete.guardian_phone}
                  </span>
                )}
                {(athlete.email || athlete.guardian_email) && (
                  <span className="inline-flex items-center gap-1">
                    <Mail className="w-3 h-3 text-slate-400" />
                    {athlete.email || athlete.guardian_email}
                  </span>
                )}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            {waChatUrl && (
              <a
                href={waChatUrl}
                target="_blank"
                rel="noreferrer"
                title="Apri chat WhatsApp"
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-50 hover:bg-emerald-100 text-emerald-800 text-xs font-medium transition"
              >
                <MessageCircle className="w-4 h-4" /> WhatsApp
              </a>
            )}
            <button
              onClick={onClose}
              className="p-2 rounded-lg text-slate-400 hover:text-slate-700 hover:bg-slate-100 transition"
              title="Chiudi (Esc)"
            >
              <X className="w-5 h-5" />
            </button>
          </div>
        </div>

        {/* Body: Left Mini-Sidebar + Content */}
        <div className="flex-1 flex flex-col md:flex-row min-h-0 overflow-hidden">
          <aside className="md:w-52 border-b md:border-b-0 md:border-r border-slate-200/80 bg-[#fafbfc] p-3 shrink-0 overflow-x-auto md:overflow-y-auto">
            {seasonName && (
              <div className="hidden md:block px-2.5 pb-2.5 mb-2 border-b border-slate-200/70 text-xs font-semibold text-slate-500">
                Stagione {seasonName}
              </div>
            )}
            <nav className="flex md:flex-col gap-1">
              {nav.map((item) => {
                const Icon = item.icon
                const active = tab === item.id
                return (
                  <button
                    key={item.id}
                    onClick={() => {
                      setTab(item.id)
                      setFeedback('')
                      setError('')
                    }}
                    className={`flex items-center gap-2.5 px-2.5 py-2 rounded-lg text-xs font-medium whitespace-nowrap transition text-left ${
                      active
                        ? 'bg-emerald-50 text-emerald-800 font-semibold'
                        : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900'
                    }`}
                  >
                    <Icon className={`w-4 h-4 shrink-0 ${active ? 'text-emerald-700' : 'text-slate-400'}`} />
                    {item.label}
                  </button>
                )
              })}
            </nav>
          </aside>

          <div className="flex-1 overflow-y-auto p-6 space-y-5 bg-white">
            {feedback && (
              <div className="text-xs text-emerald-800 bg-emerald-50 border border-emerald-200 px-3.5 py-2.5 rounded-xl">
                {feedback}
              </div>
            )}
            {error && (
              <div className="text-xs text-rose-800 bg-rose-50 border border-rose-200 px-3.5 py-2.5 rounded-xl">
                {error}
              </div>
            )}

            {/* TAB: PANORAMICA */}
            {tab === 'overview' && (
              <div className="space-y-5">
                <h3 className="text-base font-bold text-slate-900">Panoramica</h3>
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  {/* Visita medica card */}
                  <button
                    onClick={() => setTab('medical')}
                    className="text-left rounded-2xl border border-slate-200/90 p-4 hover:border-emerald-300 transition space-y-3"
                  >
                    <div className="flex items-center gap-2 text-xs font-semibold text-slate-700">
                      <HeartPulse className="w-4 h-4 text-slate-400" /> Visita medica
                    </div>
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-slate-500">Stato</span>
                      <span className={`px-2 py-0.5 rounded-full font-semibold ${medBadgeMap[athlete.medical_status]}`}>
                        {medLabelMap[athlete.medical_status]}
                      </span>
                    </div>
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-slate-500">Scadenza</span>
                      <span className="font-semibold text-slate-800">
                        {athlete.medical_expires_at ? formatDateIT(athlete.medical_expires_at) : '—'}
                      </span>
                    </div>
                  </button>

                  {/* Pagamenti card */}
                  <button
                    onClick={() => setTab('payments')}
                    className="text-left rounded-2xl border border-slate-200/90 p-4 hover:border-emerald-300 transition space-y-3"
                  >
                    <div className="flex items-center gap-2 text-xs font-semibold text-slate-700">
                      <CreditCard className="w-4 h-4 text-slate-400" /> Pagamenti
                    </div>
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-slate-500">Stato</span>
                      <span
                        className={`px-2 py-0.5 rounded-full font-semibold ${
                          totalDue === 0
                            ? 'bg-slate-100 text-slate-600'
                            : hasOverdue
                              ? 'bg-amber-100 text-amber-800'
                              : 'bg-emerald-100 text-emerald-700'
                        }`}
                      >
                        {totalDue === 0 ? 'Nessuna quota' : hasOverdue ? 'Da saldare' : 'In regola'}
                      </span>
                    </div>
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-slate-500">Incassato</span>
                      <span className="font-semibold text-slate-800">
                        {formatEuro(totalPaid)} <span className="text-slate-400 font-normal">/ {formatEuro(totalDue)}</span>
                      </span>
                    </div>
                  </button>

                  {/* Gruppi card */}
                  <button
                    onClick={() => setTab('profile')}
                    className="text-left rounded-2xl border border-slate-200/90 p-4 hover:border-emerald-300 transition space-y-3"
                  >
                    <div className="flex items-center gap-2 text-xs font-semibold text-slate-700">
                      <Users className="w-4 h-4 text-slate-400" /> Gruppi ({athlete.group_ids.length})
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                      {athlete.group_ids.length === 0 ? (
                        <span className="text-xs text-slate-400">Nessun gruppo assegnato</span>
                      ) : (
                        athlete.group_ids.map((gid) => (
                          <span key={gid} className="px-2.5 py-0.5 rounded-md bg-slate-100 text-slate-700 text-xs font-medium">
                            {groupNames[gid] || 'Gruppo'}
                          </span>
                        ))
                      )}
                    </div>
                  </button>
                </div>

                {/* Quick WhatsApp Reminders */}
                {(waMedicalUrl || waFirstFeeUrl) && (
                  <div className="flex flex-wrap items-center gap-2">
                    {waMedicalUrl && athlete.medical_status !== 'valid' && (
                      <a
                        href={waMedicalUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-emerald-50 hover:bg-emerald-100 border border-emerald-200 text-emerald-800 text-xs font-medium transition"
                      >
                        <MessageCircle className="w-3.5 h-3.5" /> Sollecita visita medica su WhatsApp
                      </a>
                    )}
                    {waFirstFeeUrl && (
                      <a
                        href={waFirstFeeUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-emerald-50 hover:bg-emerald-100 border border-emerald-200 text-emerald-800 text-xs font-medium transition"
                      >
                        <MessageCircle className="w-3.5 h-3.5" /> Sollecita quota su WhatsApp
                      </a>
                    )}
                  </div>
                )}

                {/* Note & Tutore */}
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <div className="rounded-2xl border border-slate-200/90 p-4 space-y-2">
                    <div className="text-xs font-semibold text-slate-700">Genitore / Tutore (730)</div>
                    {athlete.guardian_name ? (
                      <div className="text-xs text-slate-600 space-y-1">
                        <div className="font-semibold text-slate-800">{athlete.guardian_name}</div>
                        {athlete.guardian_tax_code && <div className="font-mono text-slate-500">CF: {athlete.guardian_tax_code}</div>}
                        {athlete.guardian_email && <div>{athlete.guardian_email}</div>}
                        {athlete.guardian_phone && <div>{athlete.guardian_phone}</div>}
                      </div>
                    ) : (
                      <div className="text-xs text-slate-400">Nessun tutore inserito.</div>
                    )}
                  </div>

                  <div className="rounded-2xl border border-slate-200/90 p-4 space-y-2">
                    <div className="text-xs font-semibold text-slate-700">Note personali</div>
                    <div className="text-xs text-slate-600 whitespace-pre-wrap">
                      {athlete.notes || <span className="text-slate-400">Nessuna nota disponibile.</span>}
                    </div>
                  </div>
                </div>
              </div>
            )}

            {/* TAB: ANAGRAFICA E CONTATTI */}
            {tab === 'profile' && (
              <form onSubmit={saveProfile} className="space-y-4 max-w-2xl">
                <h3 className="text-base font-bold text-slate-900">Anagrafica e contatti</h3>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-slate-600 mb-1">Nome *</label>
                    <input
                      required
                      value={form.first_name}
                      onChange={(e) => setForm({ ...form, first_name: e.target.value })}
                      className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-600 mb-1">Cognome *</label>
                    <input
                      required
                      value={form.last_name}
                      onChange={(e) => setForm({ ...form, last_name: e.target.value })}
                      className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-600 mb-1">Codice Fiscale</label>
                    <input
                      value={form.tax_code}
                      onChange={(e) => setForm({ ...form, tax_code: e.target.value.toUpperCase() })}
                      className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm uppercase font-mono"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-600 mb-1">Data di nascita</label>
                    <input
                      type="date"
                      value={form.birth_date}
                      onChange={(e) => setForm({ ...form, birth_date: e.target.value })}
                      className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-600 mb-1">Email</label>
                    <input
                      type="email"
                      value={form.email}
                      onChange={(e) => setForm({ ...form, email: e.target.value })}
                      className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-600 mb-1">Telefono</label>
                    <input
                      value={form.phone}
                      onChange={(e) => setForm({ ...form, phone: e.target.value })}
                      className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                    />
                  </div>
                  <div className="sm:col-span-2">
                    <label className="block text-xs font-medium text-slate-600 mb-1">Indirizzo</label>
                    <input
                      value={form.address}
                      onChange={(e) => setForm({ ...form, address: e.target.value })}
                      className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                    />
                  </div>
                </div>

                <div className="border-t border-slate-100 pt-4">
                  <div className="text-xs font-semibold uppercase tracking-wider text-slate-400 mb-3">
                    Genitore / Tutore (per ricevute 730)
                  </div>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <input
                      placeholder="Nome e cognome tutore"
                      value={form.guardian_name}
                      onChange={(e) => setForm({ ...form, guardian_name: e.target.value })}
                      className="rounded-lg border border-slate-200 px-3 py-2 text-sm"
                    />
                    <input
                      placeholder="CF tutore"
                      value={form.guardian_tax_code}
                      onChange={(e) => setForm({ ...form, guardian_tax_code: e.target.value.toUpperCase() })}
                      className="rounded-lg border border-slate-200 px-3 py-2 text-sm uppercase font-mono"
                    />
                    <input
                      type="email"
                      placeholder="Email tutore"
                      value={form.guardian_email}
                      onChange={(e) => setForm({ ...form, guardian_email: e.target.value })}
                      className="rounded-lg border border-slate-200 px-3 py-2 text-sm"
                    />
                    <input
                      placeholder="Telefono tutore"
                      value={form.guardian_phone}
                      onChange={(e) => setForm({ ...form, guardian_phone: e.target.value })}
                      className="rounded-lg border border-slate-200 px-3 py-2 text-sm"
                    />
                  </div>
                </div>

                {groups.length > 0 && (
                  <div className="border-t border-slate-100 pt-4">
                    <div className="text-xs font-semibold uppercase tracking-wider text-slate-400 mb-2">Gruppi</div>
                    <div className="flex flex-wrap gap-2">
                      {groups.map((g) => {
                        const checked = form.group_ids.includes(g.id)
                        return (
                          <label
                            key={g.id}
                            className={`px-3 py-1.5 rounded-lg border text-xs font-medium cursor-pointer transition ${
                              checked
                                ? 'bg-emerald-50 border-emerald-400 text-emerald-800'
                                : 'bg-white border-slate-200 text-slate-600 hover:bg-slate-50'
                            }`}
                          >
                            <input
                              type="checkbox"
                              className="hidden"
                              checked={checked}
                              onChange={() =>
                                setForm({
                                  ...form,
                                  group_ids: checked
                                    ? form.group_ids.filter((id) => id !== g.id)
                                    : [...form.group_ids, g.id],
                                })
                              }
                            />
                            {g.name}
                          </label>
                        )
                      })}
                    </div>
                  </div>
                )}

                <div className="border-t border-slate-100 pt-4">
                  <label className="block text-xs font-medium text-slate-600 mb-1">Note</label>
                  <textarea
                    rows={3}
                    value={form.notes}
                    onChange={(e) => setForm({ ...form, notes: e.target.value })}
                    className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                  />
                </div>

                <button
                  disabled={saving}
                  className="inline-flex items-center gap-2 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium disabled:opacity-50"
                >
                  <Save className="w-4 h-4" /> {saving ? 'Salvataggio...' : 'Salva modifiche'}
                </button>
              </form>
            )}

            {/* TAB: DATI MEDICI */}
            {tab === 'medical' && (
              <form onSubmit={saveMedical} className="space-y-4 max-w-lg">
                <div className="flex items-center justify-between">
                  <h3 className="text-base font-bold text-slate-900">Certificato medico</h3>
                  <span className={`px-2.5 py-0.5 rounded-full text-xs font-semibold ${medBadgeMap[athlete.medical_status]}`}>
                    {medLabelMap[athlete.medical_status]}
                  </span>
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-600 mb-1">Tipologia</label>
                  <select
                    value={medType}
                    onChange={(e) => setMedType(e.target.value)}
                    className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                  >
                    <option value="non_agonistico">Non agonistico</option>
                    <option value="agonistico">Agonistico</option>
                  </select>
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-600 mb-1">Data di scadenza *</label>
                  <input
                    required
                    type="date"
                    value={medDate}
                    onChange={(e) => setMedDate(e.target.value)}
                    className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-600 mb-1">Scansione PDF / Immagine</label>
                  <input
                    type="file"
                    accept=".pdf,.jpg,.jpeg,.png,.webp"
                    onChange={(e) => setMedFile(e.target.files?.[0] || null)}
                    className="w-full text-xs text-slate-600 file:mr-2 file:py-1.5 file:px-3 file:rounded-lg file:border-0 file:bg-slate-100 file:text-slate-700 hover:file:bg-slate-200"
                  />
                  {athlete.medical_attachment_url && !medFile && (
                    <a
                      href={athlete.medical_attachment_url}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1.5 text-xs text-emerald-700 hover:underline mt-2"
                    >
                      <Paperclip className="w-3.5 h-3.5" /> Apri scansione attuale
                    </a>
                  )}
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <button
                    disabled={saving}
                    className="inline-flex items-center gap-2 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium disabled:opacity-50"
                  >
                    <Save className="w-4 h-4" /> {saving ? 'Salvataggio...' : 'Aggiorna certificato'}
                  </button>
                  {waMedicalUrl && (
                    <a
                      href={waMedicalUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1.5 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-3.5 py-2 rounded-lg text-xs font-medium transition"
                    >
                      <MessageCircle className="w-4 h-4" /> Invia promemoria su WhatsApp
                    </a>
                  )}
                </div>
              </form>
            )}

            {/* TAB: PAGAMENTI */}
            {tab === 'payments' && (
              <div className="space-y-4">
                <div className="flex items-center justify-between">
                  <h3 className="text-base font-bold text-slate-900">Quote e pagamenti</h3>
                  <div className="text-xs text-slate-500">
                    Incassato <strong className="text-emerald-700">{formatEuro(totalPaid)}</strong> / {formatEuro(totalDue)}
                  </div>
                </div>
                {orders.length === 0 ? (
                  <p className="text-sm text-slate-400 py-6 text-center">Nessuna quota assegnata in questa stagione.</p>
                ) : (
                  <div className="border border-slate-200/80 rounded-xl overflow-hidden">
                    <table className="w-full text-xs text-left">
                      <thead className="bg-slate-50 text-slate-500 border-b border-slate-200/80">
                        <tr>
                          <th className="px-4 py-2.5 font-medium">Quota</th>
                          <th className="px-4 py-2.5 font-medium">Scadenza</th>
                          <th className="px-4 py-2.5 font-medium">Importo</th>
                          <th className="px-4 py-2.5 font-medium">Stato</th>
                          <th className="px-4 py-2.5 font-medium text-right">Promemoria</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-slate-100">
                        {orders.map((o) => {
                          const rem = Math.max(0, o.amount_cents - o.paid_cents)
                          const orderWa =
                            o.status !== 'paid' && contactPhone
                              ? buildWaMeUrl(
                                  contactPhone,
                                  renderWhatsAppTemplate(waTpl.fee_body, {
                                    athlete_name: fullName,
                                    club_name: waTpl.club_name || 'la società',
                                    order_title: o.title,
                                    amount: formatEuro(rem),
                                    due_date: o.due_date ? formatDateIT(o.due_date) : 'da definire',
                                  }),
                                  waTpl.default_country_code
                                )
                              : null
                          return (
                            <tr key={o.id}>
                              <td className="px-4 py-3 font-medium text-slate-800">{o.title}</td>
                              <td className="px-4 py-3 text-slate-500">{o.due_date ? formatDateIT(o.due_date) : '—'}</td>
                              <td className="px-4 py-3 text-slate-700">
                                <strong>{formatEuro(o.paid_cents)}</strong> / {formatEuro(o.amount_cents)}
                              </td>
                              <td className="px-4 py-3">
                                <span
                                  className={`px-2 py-0.5 rounded-full font-semibold ${
                                    o.status === 'paid'
                                      ? 'bg-emerald-100 text-emerald-700'
                                      : o.status === 'partial'
                                        ? 'bg-amber-100 text-amber-800'
                                        : 'bg-rose-100 text-rose-700'
                                  }`}
                                >
                                  {o.status === 'paid' ? 'Saldata' : o.status === 'partial' ? 'Parziale' : 'Da pagare'}
                                </span>
                              </td>
                              <td className="px-4 py-3 text-right">
                                {orderWa ? (
                                  <a
                                    href={orderWa}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="inline-flex items-center gap-1 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-2.5 py-1 rounded-lg text-xs font-medium"
                                  >
                                    <MessageCircle className="w-3.5 h-3.5" /> WhatsApp
                                  </a>
                                ) : (
                                  <span className="text-slate-300">—</span>
                                )}
                              </td>
                            </tr>
                          )
                        })}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            )}

            {/* TAB: DOCUMENTI */}
            {tab === 'documents' && (
              <div className="space-y-4 max-w-2xl">
                <h3 className="text-base font-bold text-slate-900">Documenti allegati</h3>
                <form onSubmit={uploadDoc} className="bg-slate-50 border border-slate-200/80 rounded-xl p-4 space-y-3">
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <input
                      placeholder="Descrizione (es. Carta identità, Liberatoria)"
                      value={docLabel}
                      onChange={(e) => setDocLabel(e.target.value)}
                      className="rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm"
                    />
                    <input
                      key={docKey}
                      type="file"
                      required
                      accept=".pdf,.jpg,.jpeg,.png,.webp"
                      onChange={(e) => setDocFile(e.target.files?.[0] || null)}
                      className="text-xs text-slate-600 file:mr-2 file:py-1.5 file:px-3 file:rounded-lg file:border-0 file:bg-white file:border file:border-slate-200"
                    />
                  </div>
                  <button
                    disabled={saving || !docFile}
                    className="inline-flex items-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-3.5 py-1.5 rounded-lg text-xs font-medium disabled:opacity-50"
                  >
                    <Upload className="w-3.5 h-3.5" /> Carica documento
                  </button>
                </form>

                {docs.length === 0 ? (
                  <p className="text-xs text-slate-400 py-4 text-center">Nessun documento caricato per questo atleta.</p>
                ) : (
                  <ul className="divide-y divide-slate-100 border border-slate-200/80 rounded-xl overflow-hidden">
                    {docs.map((d) => (
                      <li key={d.id} className="px-4 py-3 flex items-center justify-between gap-2 text-xs">
                        <div className="min-w-0">
                          <div className="font-medium text-slate-800 truncate">{d.label || d.filename}</div>
                          <div className="text-[11px] text-slate-400">{d.filename}</div>
                        </div>
                        <div className="flex items-center gap-1 shrink-0">
                          <a
                            href={d.url}
                            target="_blank"
                            rel="noreferrer"
                            className="p-1.5 rounded-lg text-slate-500 hover:text-emerald-700 hover:bg-emerald-50"
                            title="Apri"
                          >
                            <ExternalLink className="w-4 h-4" />
                          </a>
                          <button
                            onClick={() => deleteDoc(d.id)}
                            className="p-1.5 rounded-lg text-slate-400 hover:text-rose-600 hover:bg-rose-50"
                            title="Elimina"
                          >
                            <Trash2 className="w-4 h-4" />
                          </button>
                        </div>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}
