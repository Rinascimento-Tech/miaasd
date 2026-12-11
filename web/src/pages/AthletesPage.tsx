import { useEffect, useState, type FormEvent } from 'react'
import { Plus, Search, HeartPulse, Trash2, X, Paperclip, FileText, ExternalLink, Upload, Download, FileSpreadsheet } from 'lucide-react'
import {
  apiFetch,
  formatDateIT,
  uploadAttachment,
  type Athlete,
  type Attachment,
  type Group,
  type ImportPreview,
  type ImportResult,
} from '../lib/api'

const importFieldLabels: [string, string][] = [
  ['first_name', 'Nome *'],
  ['last_name', 'Cognome *'],
  ['tax_code', 'Codice Fiscale'],
  ['birth_date', 'Data di nascita'],
  ['email', 'Email'],
  ['phone', 'Telefono'],
  ['address', 'Indirizzo'],
  ['guardian_name', 'Genitore / Tutore'],
  ['guardian_tax_code', 'CF Genitore'],
  ['guardian_email', 'Email Genitore'],
  ['medical_expires_at', 'Scadenza visita medica'],
  ['medical_type', 'Tipo visita (agon./non agon.)'],
  ['group_name', 'Gruppo / Squadra'],
  ['notes', 'Note'],
]

const badgeMap = {
  valid: 'bg-emerald-100 text-emerald-700',
  expiring: 'bg-amber-100 text-amber-700',
  expired: 'bg-red-100 text-red-700',
  missing: 'bg-slate-100 text-slate-600',
}

export function AthletesPage() {
  const [athletes, setAthletes] = useState<Athlete[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [query, setQuery] = useState('')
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
  const [importFile, setImportFile] = useState<File | null>(null)
  const [importPreview, setImportPreview] = useState<ImportPreview | null>(null)
  const [importMapping, setImportMapping] = useState<Record<string, string>>({})
  const [duplicateMode, setDuplicateMode] = useState<'skip' | 'update'>('skip')
  const [importResult, setImportResult] = useState<ImportResult | null>(null)
  const [importError, setImportError] = useState('')
  const [importing, setImporting] = useState(false)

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

  async function handleSelectImportFile(file: File | null) {
    setImportFile(file)
    setImportPreview(null)
    setImportResult(null)
    setImportError('')
    if (!file) return
    const fd = new FormData()
    fd.append('file', file)
    try {
      const res = await fetch('/api/athletes/import/preview', { method: 'POST', credentials: 'same-origin', body: fd })
      const data = await res.json()
      if (!res.ok) throw new Error(data?.error || 'Errore lettura file')
      setImportPreview(data)
      setImportMapping(data.suggested_mapping || {})
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'Errore lettura file')
    }
  }

  async function commitImport(e: FormEvent) {
    e.preventDefault()
    if (!importFile) return
    setImporting(true)
    setImportError('')
    try {
      const fd = new FormData()
      fd.append('file', importFile)
      fd.append('mapping', JSON.stringify(importMapping))
      fd.append('duplicate_mode', duplicateMode)
      const res = await fetch('/api/athletes/import/commit', { method: 'POST', credentials: 'same-origin', body: fd })
      const data = await res.json()
      if (!res.ok) throw new Error(data?.error || 'Errore importazione')
      setImportResult(data)
      load()
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'Errore importazione')
    } finally {
      setImporting(false)
    }
  }

  async function archiveAthlete(id: string) {
    if (!confirm('Archiviare questo atleta?')) return
    await apiFetch(`/api/athletes/${id}`, { method: 'DELETE' })
    load()
  }

  const groupNames = Object.fromEntries(groups.map((g) => [g.id, g.name]))

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h2 className="text-2xl font-bold text-slate-900">Atleti</h2>
          <p className="text-sm text-slate-500">Anagrafiche, genitori/tutori per 730 e scadenzario visite mediche</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={() => {
              setShowImport(true)
              setImportFile(null)
              setImportPreview(null)
              setImportResult(null)
              setImportError('')
            }}
            className="inline-flex items-center gap-1.5 border border-slate-300 bg-white hover:bg-slate-50 text-slate-700 px-3 py-2 rounded-lg text-sm font-medium"
          >
            <FileSpreadsheet className="w-4 h-4" /> Importa CSV/Excel
          </button>
          <a
            href="/api/athletes/export?format=xlsx&scope=athletes"
            className="inline-flex items-center gap-1.5 border border-slate-300 bg-white hover:bg-slate-50 text-slate-700 px-3 py-2 rounded-lg text-sm font-medium"
            title="Esporta atleti in Excel (.xlsx)"
          >
            <Download className="w-4 h-4" /> Excel
          </a>
          <a
            href="/api/athletes/export?format=csv&scope=medical"
            className="inline-flex items-center gap-1.5 border border-slate-300 bg-white hover:bg-slate-50 text-slate-700 px-3 py-2 rounded-lg text-sm font-medium"
            title="Esporta scadenzario visite in CSV"
          >
            <Download className="w-4 h-4" /> CSV Visite
          </a>
          <button
            onClick={() => setShowNew(true)}
            className="inline-flex items-center gap-2 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium"
          >
            <Plus className="w-4 h-4" /> Nuovo atleta
          </button>
        </div>
      </div>

      <div className="relative max-w-sm">
        <Search className="w-4 h-4 text-slate-400 absolute left-3 top-2.5" />
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Cerca per nome, CF, email o genitore..."
          className="w-full pl-9 pr-3 py-2 bg-white border border-slate-300 rounded-lg text-sm"
        />
      </div>

      <div className="bg-white rounded-xl border border-slate-200 overflow-x-auto">
        <table className="w-full text-sm text-left">
          <thead className="bg-slate-50 text-slate-600 border-b border-slate-200">
            <tr>
              <th className="px-4 py-3 font-medium">Atleta</th>
              <th className="px-4 py-3 font-medium">Contatti / Genitore</th>
              <th className="px-4 py-3 font-medium">Gruppi</th>
              <th className="px-4 py-3 font-medium">Visita medica</th>
              <th className="px-4 py-3 font-medium text-right">Azioni</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {athletes.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-slate-500">
                  Nessun atleta trovato. Aggiungine uno o condividi un modulo di iscrizione online.
                </td>
              </tr>
            ) : (
              athletes.map((a) => (
                <tr key={a.id} className="hover:bg-slate-50/70">
                  <td className="px-4 py-3">
                    <div className="font-medium text-slate-900">
                      {a.last_name} {a.first_name}
                    </div>
                    <div className="text-xs text-slate-500">
                      {a.tax_code || 'CF non inserito'} {a.birth_date && `· Nato ${formatDateIT(a.birth_date)}`}
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <div className="text-slate-700">{a.email || a.guardian_email || '—'}</div>
                    {a.guardian_name && <div className="text-xs text-slate-500">Genitore: {a.guardian_name}</div>}
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex flex-wrap gap-1">
                      {a.group_ids.length === 0 ? (
                        <span className="text-xs text-slate-400">—</span>
                      ) : (
                        a.group_ids.map((gid) => (
                          <span key={gid} className="px-2 py-0.5 rounded bg-slate-100 text-slate-700 text-xs">
                            {groupNames[gid] || 'Gruppo'}
                          </span>
                        ))
                      )}
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <div className="inline-flex items-center gap-1.5">
                      <span className={`px-2 py-0.5 rounded-full text-xs font-medium ${badgeMap[a.medical_status]}`}>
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
                          className="text-slate-500 hover:text-emerald-700"
                        >
                          <Paperclip className="w-3.5 h-3.5" />
                        </a>
                      )}
                    </div>
                  </td>
                  <td className="px-4 py-3 text-right whitespace-nowrap">
                    <button
                      onClick={() => openDocs(a)}
                      title="Documenti atleta"
                      className="p-1.5 text-slate-500 hover:text-slate-900"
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
                      className="p-1.5 text-slate-500 hover:text-emerald-700"
                    >
                      <HeartPulse className="w-4 h-4" />
                    </button>
                    <button
                      onClick={() => archiveAthlete(a.id)}
                      title="Archivia"
                      className="p-1.5 text-slate-400 hover:text-red-600"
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
      {/* Import CSV / Excel Wizard Modal */}
      {showImport && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50">
          <div className="bg-white rounded-2xl max-w-2xl w-full p-6 space-y-4 max-h-[90vh] overflow-y-auto">
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-lg">Importa atleti da CSV o Excel (.xlsx)</h3>
              <button type="button" onClick={() => setShowImport(false)}>
                <X className="w-5 h-5 text-slate-400" />
              </button>
            </div>

            <div className="space-y-2">
              <label className="block text-xs font-medium text-slate-600">
                1. Seleziona file (.csv o .xlsx — es. export da Excel, Golee o portali federali)
              </label>
              <input
                type="file"
                accept=".csv,.xlsx,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
                onChange={(e) => handleSelectImportFile(e.target.files?.[0] || null)}
                className="w-full text-sm text-slate-600"
              />
            </div>

            {importError && (
              <div className="text-xs text-red-700 bg-red-50 border border-red-200 rounded-lg px-3 py-2">{importError}</div>
            )}

            {importPreview && !importResult && (
              <form onSubmit={commitImport} className="space-y-4 pt-2 border-t border-slate-100">
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-600">
                  <span>
                    Trovate <strong>{importPreview.total_rows}</strong> righe in <strong>{importPreview.filename}</strong>
                  </span>
                  <div className="flex items-center gap-2">
                    <span>Codice Fiscale duplicato:</span>
                    <select
                      value={duplicateMode}
                      onChange={(e) => setDuplicateMode(e.target.value as 'skip' | 'update')}
                      className="rounded border border-slate-300 px-2 py-1 text-xs"
                    >
                      <option value="skip">Salta riga</option>
                      <option value="update">Aggiorna atleta esistente</option>
                    </select>
                  </div>
                </div>

                <div>
                  <div className="text-xs font-semibold text-slate-700 mb-2">2. Verifica mappatura colonne</div>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                    {importFieldLabels.map(([field, label]) => (
                      <div key={field} className="flex items-center justify-between gap-2 text-xs">
                        <span className="text-slate-600 truncate">{label}</span>
                        <select
                          value={importMapping[field] || ''}
                          onChange={(e) => setImportMapping({ ...importMapping, [field]: e.target.value })}
                          className="w-40 rounded border border-slate-300 px-2 py-1 text-xs"
                        >
                          <option value="">— Ignora —</option>
                          {importPreview.headers.map((h) => (
                            <option key={h} value={h}>
                              {h}
                            </option>
                          ))}
                        </select>
                      </div>
                    ))}
                  </div>
                </div>

                {importPreview.sample_rows.length > 0 && (
                  <div className="overflow-x-auto border border-slate-200 rounded-lg">
                    <table className="w-full text-xs text-left">
                      <thead className="bg-slate-50 border-b border-slate-200">
                        <tr>
                          {importPreview.headers.map((h) => (
                            <th key={h} className="px-2 py-1.5 font-medium text-slate-600 whitespace-nowrap">
                              {h}
                            </th>
                          ))}
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-slate-100">
                        {importPreview.sample_rows.map((r, idx) => (
                          <tr key={idx}>
                            {r.map((cell, ci) => (
                              <td key={ci} className="px-2 py-1 text-slate-700 whitespace-nowrap">
                                {cell}
                              </td>
                            ))}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                <div className="flex justify-end gap-2">
                  <button
                    type="button"
                    onClick={() => setShowImport(false)}
                    className="px-3 py-2 text-sm text-slate-600"
                  >
                    Annulla
                  </button>
                  <button
                    disabled={importing}
                    className="bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium disabled:opacity-50"
                  >
                    {importing ? 'Importazione...' : `Importa ${importPreview.total_rows} righe`}
                  </button>
                </div>
              </form>
            )}

            {importResult && (
              <div className="space-y-3 pt-2 border-t border-slate-100">
                <div className="grid grid-cols-3 gap-2 text-center">
                  <div className="bg-emerald-50 rounded-lg p-3">
                    <div className="text-lg font-bold text-emerald-700">{importResult.created}</div>
                    <div className="text-xs text-emerald-800">Creati</div>
                  </div>
                  <div className="bg-blue-50 rounded-lg p-3">
                    <div className="text-lg font-bold text-blue-700">{importResult.updated}</div>
                    <div className="text-xs text-blue-800">Aggiornati</div>
                  </div>
                  <div className="bg-slate-100 rounded-lg p-3">
                    <div className="text-lg font-bold text-slate-700">{importResult.skipped}</div>
                    <div className="text-xs text-slate-600">Saltati</div>
                  </div>
                </div>
                {importResult.errors.length > 0 && (
                  <div className="bg-amber-50 border border-amber-200 rounded-lg p-3 text-xs text-amber-900 space-y-1 max-h-36 overflow-y-auto">
                    {importResult.errors.map((er, i) => (
                      <div key={i}>
                        Riga {er.row}: {er.message}
                      </div>
                    ))}
                  </div>
                )}
                <div className="flex justify-end">
                  <button
                    onClick={() => setShowImport(false)}
                    className="bg-slate-900 text-white px-4 py-2 rounded-lg text-sm font-medium"
                  >
                    Chiudi
                  </button>
                </div>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
