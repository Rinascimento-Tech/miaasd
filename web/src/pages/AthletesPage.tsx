import { useEffect, useState, type FormEvent } from 'react'
import { Plus, Search, HeartPulse, Trash2, X, Paperclip, FileText, ExternalLink, Upload, Download, FileSpreadsheet, MessageCircle } from 'lucide-react'
import {
  apiFetch,
  formatDateIT,
  uploadAttachment,
  type Athlete,
  type Attachment,
  type Group,
} from '../lib/api'
import {
  buildWaMeUrl,
  DEFAULT_WHATSAPP_TEMPLATES,
  fetchWhatsAppTemplates,
  renderWhatsAppTemplate,
  type WhatsAppTemplates,
} from '../lib/whatsapp'
import { ImportWizardModal } from '../components/ImportWizardModal'
import { AthleteProfileDrawer } from '../components/AthleteProfileDrawer'

const badgeMap = {
  valid: 'bg-emerald-100 text-emerald-700',
  expiring: 'bg-amber-100 text-amber-700',
  expired: 'bg-red-100 text-red-700',
  missing: 'bg-slate-100 text-slate-600',
}

function calcAge(birthDate?: string): string {
  if (!birthDate) return '—'
  const parts = birthDate.slice(0, 10).split('-').map(Number)
  if (parts.length !== 3 || parts.some(isNaN)) return '—'
  const today = new Date()
  let age = today.getFullYear() - parts[0]
  const m = today.getMonth() + 1 - parts[1]
  if (m < 0 || (m === 0 && today.getDate() < parts[2])) age--
  return age >= 0 && age < 130 ? `${age} anni` : '—'
}

function athleteInitials(a: Athlete): string {
  const f = (a.first_name || '').trim()[0] || ''
  const l = (a.last_name || '').trim()[0] || ''
  return (f + l).toUpperCase() || '?'
}

export function AthletesPage({
  seasonName,
  initialGroupFilter,
}: {
  seasonName?: string
  initialGroupFilter?: string
}) {
  const [athletes, setAthletes] = useState<Athlete[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [query, setQuery] = useState('')
  const [groupFilter, setGroupFilter] = useState(initialGroupFilter || '')
  const [medFilter, setMedFilter] = useState('')
  const [selectedAthleteId, setSelectedAthleteId] = useState<string | null>(null)
  const [waTpl, setWaTpl] = useState<WhatsAppTemplates>(DEFAULT_WHATSAPP_TEMPLATES)

  useEffect(() => {
    fetchWhatsAppTemplates().then(setWaTpl).catch(() => {})
  }, [])

  useEffect(() => {
    if (initialGroupFilter !== undefined) {
      setGroupFilter(initialGroupFilter)
    }
  }, [initialGroupFilter])
  const [showNew, setShowNew] = useState(false)
  const [medTarget, setMedTarget] = useState<Athlete | null>(null)
  const [medDate, setMedDate] = useState('')
  const [medType, setMedType] = useState('non_agonistico')
  const [medFile, setMedFile] = useState<File | null>(null)
  const [medError, setMedError] = useState('')

  const [docsTarget, setDocsTarget] = useState<Athlete | null>(null)
  const [docsList, setDocsList] = useState<Attachment[]>([])
  const [docLabel, setDocLabel] = useState('')
  const [docFile, setDocFile] = useState<File | null>(null)
  const [docInputKey, setDocInputKey] = useState(0)
  const [docError, setDocError] = useState('')

  const [showImport, setShowImport] = useState(false)

  const [form, setForm] = useState({
    first_name: '',
    last_name: '',
    tax_code: '',
    birth_date: '',
    email: '',
    phone: '',
    guardian_name: '',
    guardian_tax_code: '',
    guardian_email: '',
    medical_expires_at: '',
    medical_type: 'non_agonistico',
    group_ids: [] as string[],
  })

  function load() {
    apiFetch<Athlete[]>(`/api/athletes?q=${encodeURIComponent(query)}`).then(setAthletes).catch(() => {})
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
  }

  useEffect(load, [query])

  async function createAthlete(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/athletes', { method: 'POST', body: JSON.stringify(form) })
    setShowNew(false)
    setForm({
      first_name: '',
      last_name: '',
      tax_code: '',
      birth_date: '',
      email: '',
      phone: '',
      guardian_name: '',
      guardian_tax_code: '',
      guardian_email: '',
      medical_expires_at: '',
      medical_type: 'non_agonistico',
      group_ids: [],
    })
    load()
  }

  async function saveMedical(e: FormEvent) {
    e.preventDefault()
    if (!medTarget) return
    setMedError('')
    try {
      const created = await apiFetch<{ id: string }>(`/api/athletes/${medTarget.id}/medical`, {
        method: 'POST',
        body: JSON.stringify({ cert_type: medType, expires_at: medDate }),
      })
      if (medFile && created?.id) {
        await uploadAttachment(medFile, 'medical_certificate', created.id, 'Certificato medico')
      }
      setMedTarget(null)
      setMedDate('')
      setMedFile(null)
      load()
    } catch (err) {
      setMedError(err instanceof Error ? err.message : 'Errore salvataggio certificato')
    }
  }

  function openDocs(a: Athlete) {
    setDocsTarget(a)
    setDocsList([])
    setDocLabel('')
    setDocFile(null)
    setDocInputKey((k) => k + 1)
    setDocError('')
    apiFetch<Attachment[]>(`/api/attachments?entity_type=athlete_document&entity_id=${encodeURIComponent(a.id)}`)
      .then(setDocsList)
      .catch(() => setDocsList([]))
  }

  async function uploadAthleteDoc(e: FormEvent) {
    e.preventDefault()
    if (!docsTarget || !docFile) return
    setDocError('')
    try {
      await uploadAttachment(docFile, 'athlete_document', docsTarget.id, docLabel.trim())
      setDocLabel('')
      setDocFile(null)
      setDocInputKey((k) => k + 1)
      const updated = await apiFetch<Attachment[]>(
        `/api/attachments?entity_type=athlete_document&entity_id=${encodeURIComponent(docsTarget.id)}`
      )
      setDocsList(updated)
    } catch (err) {
      setDocError(err instanceof Error ? err.message : 'Errore caricamento documento')
    }
  }

  async function deleteAthleteDoc(id: string) {
    if (!docsTarget) return
    await apiFetch(`/api/attachments/${id}`, { method: 'DELETE' })
    setDocsList((prev) => prev.filter((d) => d.id !== id))
  }

  async function archiveAthlete(id: string) {
    if (!confirm('Archiviare questo atleta?')) return
    await apiFetch(`/api/athletes/${id}`, { method: 'DELETE' })
    load()
  }

  const groupNames = Object.fromEntries(groups.map((g) => [g.id, g.name]))
  const filteredAthletes = athletes.filter((a) => {
    if (groupFilter && !a.group_ids.includes(groupFilter)) return false
    if (medFilter && a.medical_status !== medFilter) return false
    return true
  })

  return (
    <div className="space-y-4">
      {/* Header + Primary Actions (Golee-style) */}
      <div className="space-y-3">
        <div className="flex items-baseline gap-2.5">
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">Atleti</h1>
          {seasonName && <span className="text-sm font-medium text-slate-400">{seasonName}</span>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={() => setShowNew(true)}
            className="inline-flex items-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-3.5 py-2 rounded-lg text-sm font-medium shadow-2xs transition"
          >
            <Plus className="w-4 h-4" /> Aggiungi
          </button>
          <button
            onClick={() => setShowImport(true)}
            className="inline-flex items-center gap-1.5 border border-slate-200 bg-white hover:bg-slate-50 text-slate-700 px-3.5 py-2 rounded-lg text-sm font-medium shadow-2xs transition"
          >
            <FileSpreadsheet className="w-4 h-4 text-slate-500" /> Importa
          </button>
        </div>
      </div>

      {/* Filter Pills + Search + Export bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
        <div className="flex flex-wrap items-center gap-2">
          <select
            value={groupFilter}
            onChange={(e) => setGroupFilter(e.target.value)}
            className="px-3 py-1.5 rounded-full border border-dashed border-slate-300 bg-white text-xs font-medium text-slate-700 hover:border-slate-400 focus:outline-none focus:border-emerald-500"
          >
            <option value="">+ Gruppo (tutti)</option>
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
          </select>

          <select
            value={medFilter}
            onChange={(e) => setMedFilter(e.target.value)}
            className="px-3 py-1.5 rounded-full border border-dashed border-slate-300 bg-white text-xs font-medium text-slate-700 hover:border-slate-400 focus:outline-none focus:border-emerald-500"
          >
            <option value="">+ Visita medica (tutte)</option>
            <option value="valid">Valida</option>
            <option value="expiring">In scadenza</option>
            <option value="expired">Scaduta</option>
            <option value="missing">Mancante</option>
          </select>

          {(groupFilter || medFilter) && (
            <button
              onClick={() => {
                setGroupFilter('')
                setMedFilter('')
              }}
              className="text-xs text-slate-500 hover:text-slate-800 px-2 py-1"
            >
              Azzera filtri
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="relative w-56 sm:w-64">
            <Search className="w-3.5 h-3.5 text-slate-400 absolute left-3 top-2.5" />
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Cerca..."
              className="w-full pl-8 pr-3 py-1.5 bg-white border border-slate-200 rounded-lg text-sm focus:outline-none focus:border-emerald-500"
            />
          </div>
          <a
            href="/api/athletes/export?format=xlsx&scope=athletes"
            className="inline-flex items-center gap-1.5 border border-slate-200 bg-white hover:bg-slate-50 text-slate-700 px-3 py-1.5 rounded-lg text-xs font-medium transition"
            title="Esporta atleti in Excel (.xlsx)"
          >
            <Download className="w-3.5 h-3.5" /> Esporta
          </a>
          <a
            href="/api/athletes/export?format=csv&scope=medical"
            className="inline-flex items-center gap-1.5 border border-slate-200 bg-white hover:bg-slate-50 text-slate-700 px-3 py-1.5 rounded-lg text-xs font-medium transition"
            title="Esporta scadenzario visite in CSV"
          >
            <Download className="w-3.5 h-3.5" /> CSV Visite
          </a>
        </div>
      </div>

      {/* Clean Data Table */}
      <div className="bg-white rounded-2xl border border-slate-200/80 shadow-2xs overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/70 text-slate-500 border-b border-slate-200/80 text-xs">
              <tr>
                <th className="px-4 py-3 font-medium">Nome</th>
                <th className="px-4 py-3 font-medium">Nascita / Età</th>
                <th className="px-4 py-3 font-medium">Email / Genitore</th>
                <th className="px-4 py-3 font-medium">Gruppi</th>
                <th className="px-4 py-3 font-medium">Visita medica</th>
                <th className="px-4 py-3 font-medium text-right">Azioni</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filteredAthletes.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-10 text-center text-slate-500 text-sm">
                    Nessun atleta trovato. Aggiungine uno o condividi un modulo di iscrizione online.
                  </td>
                </tr>
              ) : (
                filteredAthletes.map((a) => (
                  <tr key={a.id} className="hover:bg-slate-50/80 transition">
                    <td className="px-4 py-3">
                      <button
                        type="button"
                        onClick={() => setSelectedAthleteId(a.id)}
                        className="flex items-center gap-3 text-left group"
                      >
                        <span className="w-8 h-8 rounded-full bg-slate-100 text-slate-600 text-xs font-bold flex items-center justify-center shrink-0">
                          {athleteInitials(a)}
                        </span>
                        <div className="min-w-0">
                          <div className="font-semibold text-emerald-800 group-hover:underline truncate">
                            {a.last_name} {a.first_name}
                          </div>
                          <div className="text-[11px] text-slate-400 font-mono">
                            {a.tax_code || 'CF non inserito'}
                          </div>
                        </div>
                      </button>
                    </td>
                    <td className="px-4 py-3 whitespace-nowrap">
                      <div className="text-slate-700 text-xs font-medium">
                        {a.birth_date ? formatDateIT(a.birth_date) : '—'}
                      </div>
                      <div className="text-[11px] text-slate-400">{calcAge(a.birth_date)}</div>
                    </td>
                    <td className="px-4 py-3">
                      <div className="text-slate-700 text-xs">{a.email || a.guardian_email || '—'}</div>
                      {a.phone && <div className="text-[11px] text-slate-400">{a.phone}</div>}
                      {a.guardian_name && <div className="text-[11px] text-slate-400">Tutore: {a.guardian_name}</div>}
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex flex-wrap gap-1">
                        {a.group_ids.length === 0 ? (
                          <span className="text-xs text-slate-400">—</span>
                        ) : (
                          a.group_ids.map((gid) => (
                            <span key={gid} className="px-2 py-0.5 rounded-md bg-slate-100 text-slate-700 text-xs font-medium">
                              {groupNames[gid] || 'Gruppo'}
                            </span>
                          ))
                        )}
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      <div className="inline-flex items-center gap-1.5">
                        <span className={`px-2.5 py-0.5 rounded-full text-xs font-medium ${badgeMap[a.medical_status]}`}>
                          {a.medical_status === 'missing'
                            ? 'Mancante'
                            : `${a.medical_type === 'agonistico' ? 'Agon.' : 'Non agon.'} · ${formatDateIT(a.medical_expires_at)}`}
                        </span>
                        {a.medical_attachment_url && (
                          <a
                            href={a.medical_attachment_url}
                            target="_blank"
                            rel="noreferrer"
                            title="Apri scansione certificato medico"
                            className="text-slate-400 hover:text-emerald-700"
                          >
                            <Paperclip className="w-3.5 h-3.5" />
                          </a>
                        )}
                        {a.medical_status !== 'valid' &&
                          (() => {
                            const ph = a.guardian_phone || a.phone
                            const waMed = ph
                              ? buildWaMeUrl(
                                  ph,
                                  renderWhatsAppTemplate(waTpl.medical_body, {
                                    athlete_name: `${a.first_name} ${a.last_name}`.trim(),
                                    club_name: waTpl.club_name || 'la società',
                                    expires_at: a.medical_expires_at ? formatDateIT(a.medical_expires_at) : 'non presente',
                                  }),
                                  waTpl.default_country_code
                                )
                              : null
                            if (!waMed) return null
                            return (
                              <a
                                href={waMed}
                                target="_blank"
                                rel="noreferrer"
                                title="Invia promemoria visita medica su WhatsApp"
                                className="p-1 rounded-md bg-emerald-50 hover:bg-emerald-100 text-emerald-700 transition"
                              >
                                <MessageCircle className="w-3.5 h-3.5" />
                              </a>
                            )
                          })()}
                      </div>
                    </td>
                    <td className="px-4 py-3 text-right whitespace-nowrap">
                      <button
                        onClick={() => openDocs(a)}
                        title="Documenti atleta"
                        className="p-1.5 rounded-lg text-slate-500 hover:text-slate-900 hover:bg-slate-100 transition"
                      >
                        <FileText className="w-4 h-4" />
                      </button>
                      <button
                        onClick={() => {
                          setMedTarget(a)
                          setMedDate(a.medical_expires_at || '')
                          setMedType(a.medical_type || 'non_agonistico')
                          setMedFile(null)
                          setMedError('')
                        }}
                        title="Aggiorna certificato medico"
                        className="p-1.5 rounded-lg text-slate-500 hover:text-emerald-700 hover:bg-emerald-50 transition"
                      >
                        <HeartPulse className="w-4 h-4" />
                      </button>
                      <button
                        onClick={() => archiveAthlete(a.id)}
                        title="Archivia"
                        className="p-1.5 rounded-lg text-slate-400 hover:text-red-600 hover:bg-red-50 transition"
                      >
                        <Trash2 className="w-4 h-4" />
                      </button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <div className="px-4 py-2.5 border-t border-slate-100 bg-slate-50/40 flex items-center justify-between text-xs text-slate-500">
          <span>
            {filteredAthletes.length === 0
              ? '0 atleti'
              : `1-${filteredAthletes.length} di ${filteredAthletes.length} ${filteredAthletes.length === 1 ? 'atleta' : 'atleti'}`}
          </span>
          {athletes.length !== filteredAthletes.length && (
            <span className="text-slate-400">Filtrati da {athletes.length} totali</span>
          )}
        </div>
      </div>

      {/* Unified Athlete Profile Drawer */}
      {selectedAthleteId && (() => {
        const selected = athletes.find((x) => x.id === selectedAthleteId)
        if (!selected) return null
        return (
          <AthleteProfileDrawer
            athlete={selected}
            groups={groups}
            seasonName={seasonName}
            onClose={() => setSelectedAthleteId(null)}
            onUpdated={load}
          />
        )
      })()}

      {/* New Athlete Modal */}
      {showNew && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50">
          <form
            onSubmit={createAthlete}
            className="bg-white rounded-2xl max-w-lg w-full p-6 space-y-4 max-h-[90vh] overflow-y-auto"
          >
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-lg">Nuovo atleta</h3>
              <button type="button" onClick={() => setShowNew(false)}>
                <X className="w-5 h-5 text-slate-400" />
              </button>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <input
                required
                placeholder="Nome *"
                value={form.first_name}
                onChange={(e) => setForm({ ...form, first_name: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                required
                placeholder="Cognome *"
                value={form.last_name}
                onChange={(e) => setForm({ ...form, last_name: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                placeholder="Codice Fiscale"
                value={form.tax_code}
                onChange={(e) => setForm({ ...form, tax_code: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
              />
              <input
                type="date"
                value={form.birth_date}
                onChange={(e) => setForm({ ...form, birth_date: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                type="email"
                placeholder="Email atleta"
                value={form.email}
                onChange={(e) => setForm({ ...form, email: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                placeholder="Telefono"
                value={form.phone}
                onChange={(e) => setForm({ ...form, phone: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>

            <div className="pt-2 border-t border-slate-100">
              <p className="text-xs font-semibold text-slate-500 uppercase mb-2">Genitore / Tutore (per ricevute 730)</p>
              <div className="grid grid-cols-2 gap-3">
                <input
                  placeholder="Nome e cognome genitore"
                  value={form.guardian_name}
                  onChange={(e) => setForm({ ...form, guardian_name: e.target.value })}
                  className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
                />
                <input
                  placeholder="CF genitore"
                  value={form.guardian_tax_code}
                  onChange={(e) => setForm({ ...form, guardian_tax_code: e.target.value })}
                  className="rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
                />
              </div>
            </div>

            <div className="pt-2 border-t border-slate-100">
              <p className="text-xs font-semibold text-slate-500 uppercase mb-2">Certificato medico</p>
              <div className="grid grid-cols-2 gap-3">
                <select
                  value={form.medical_type}
                  onChange={(e) => setForm({ ...form, medical_type: e.target.value })}
                  className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
                >
                  <option value="non_agonistico">Non agonistico</option>
                  <option value="agonistico">Agonistico</option>
                </select>
                <input
                  type="date"
                  value={form.medical_expires_at}
                  onChange={(e) => setForm({ ...form, medical_expires_at: e.target.value })}
                  className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
                />
              </div>
            </div>

            {groups.length > 0 && (
              <div className="pt-2 border-t border-slate-100">
                <p className="text-xs font-semibold text-slate-500 uppercase mb-2">Gruppi</p>
                <div className="flex flex-wrap gap-2">
                  {groups.map((g) => {
                    const active = form.group_ids.includes(g.id)
                    return (
                      <button
                        type="button"
                        key={g.id}
                        onClick={() =>
                          setForm({
                            ...form,
                            group_ids: active
                              ? form.group_ids.filter((id) => id !== g.id)
                              : [...form.group_ids, g.id],
                          })
                        }
                        className={`px-2.5 py-1 rounded-lg text-xs border ${
                          active
                            ? 'bg-emerald-50 border-emerald-500 text-emerald-800 font-medium'
                            : 'border-slate-200 text-slate-600'
                        }`}
                      >
                        {g.name}
                      </button>
                    )
                  })}
                </div>
              </div>
            )}

            <div className="flex justify-end gap-2 pt-2">
              <button type="button" onClick={() => setShowNew(false)} className="px-4 py-2 text-sm text-slate-600">
                Annulla
              </button>
              <button className="bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
                Salva atleta
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Medical Certificate Modal */}
      {medTarget && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50">
          <form onSubmit={saveMedical} className="bg-white rounded-2xl max-w-sm w-full p-6 space-y-4">
            <h3 className="font-bold text-lg">
              Certificato medico · {medTarget.first_name} {medTarget.last_name}
            </h3>
            <select
              value={medType}
              onChange={(e) => setMedType(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              <option value="non_agonistico">Non agonistico</option>
              <option value="agonistico">Agonistico</option>
            </select>
            <div>
              <label className="block text-xs text-slate-600 mb-1">Data scadenza *</label>
              <input
                type="date"
                required
                value={medDate}
                onChange={(e) => setMedDate(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-600 mb-1">Scansione PDF o immagine (opzionale)</label>
              <input
                type="file"
                accept="application/pdf,image/png,image/jpeg,image/webp"
                onChange={(e) => setMedFile(e.target.files?.[0] || null)}
                className="w-full text-xs text-slate-600"
              />
            </div>
            {medError && <div className="text-xs text-red-600">{medError}</div>}
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setMedTarget(null)} className="px-3 py-2 text-sm text-slate-600">
                Annulla
              </button>
              <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Salva</button>
            </div>
          </form>
        </div>
      )}

      {/* Athlete Documents Modal */}
      {docsTarget && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50">
          <div className="bg-white rounded-2xl max-w-md w-full p-6 space-y-4 max-h-[90vh] overflow-y-auto">
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-lg">
                Documenti · {docsTarget.first_name} {docsTarget.last_name}
              </h3>
              <button type="button" onClick={() => setDocsTarget(null)}>
                <X className="w-5 h-5 text-slate-400" />
              </button>
            </div>

            <form onSubmit={uploadAthleteDoc} className="space-y-3 border-b border-slate-100 pb-4">
              <input
                value={docLabel}
                onChange={(e) => setDocLabel(e.target.value)}
                placeholder="Etichetta (es. Carta d'identità, Modulo firmato)"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                key={docInputKey}
                type="file"
                required
                accept="application/pdf,image/png,image/jpeg,image/webp"
                onChange={(e) => setDocFile(e.target.files?.[0] || null)}
                className="w-full text-xs text-slate-600"
              />
              {docError && <div className="text-xs text-red-600">{docError}</div>}
              <button className="inline-flex items-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-3 py-1.5 rounded-lg text-xs font-medium">
                <Upload className="w-3.5 h-3.5" /> Carica documento
              </button>
            </form>

            <div className="space-y-2">
              {docsList.length === 0 ? (
                <p className="text-xs text-slate-500 text-center py-4">Nessun documento caricato per questo atleta.</p>
              ) : (
                docsList.map((d) => (
                  <div
                    key={d.id}
                    className="flex items-center justify-between gap-2 bg-slate-50 border border-slate-200 rounded-lg px-3 py-2 text-xs"
                  >
                    <div className="min-w-0">
                      <div className="font-medium text-slate-900 truncate">{d.label || d.filename}</div>
                      <div className="text-slate-500 truncate">
                        {d.filename} · {Math.max(1, Math.round(d.size_bytes / 1024))} KB
                      </div>
                    </div>
                    <div className="flex items-center gap-1 shrink-0">
                      <a
                        href={d.url}
                        target="_blank"
                        rel="noreferrer"
                        className="p-1 text-slate-500 hover:text-emerald-700"
                        title="Apri"
                      >
                        <ExternalLink className="w-4 h-4" />
                      </a>
                      <button
                        type="button"
                        onClick={() => deleteAthleteDoc(d.id)}
                        className="p-1 text-slate-400 hover:text-red-600"
                        title="Elimina"
                      >
                        <Trash2 className="w-4 h-4" />
                      </button>
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>
        </div>
      )}
      {/* Import / Competitor Migration Wizard Modal */}
      {showImport && (
        <ImportWizardModal onClose={() => setShowImport(false)} onImported={load} />
      )}
    </div>
  )
}
