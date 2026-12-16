import { FormEvent, useEffect, useRef, useState } from 'react'
import { apiFetch, ImportPreset, ImportPreview, ImportResult } from '../lib/api'
import {
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Code2,
  Copy,
  FileSpreadsheet,
  FileText,
  Sparkles,
  X,
} from 'lucide-react'

const importFieldLabels: [string, string][] = [
  ['first_name', 'Nome *'],
  ['last_name', 'Cognome *'],
  ['full_name', 'Nominativo (alternativo)'],
  ['tax_code', 'Codice Fiscale'],
  ['birth_date', 'Data di nascita'],
  ['email', 'Email atleta'],
  ['phone', 'Telefono / Cellulare'],
  ['address', 'Indirizzo'],
  ['guardian_name', 'Genitore / Tutore'],
  ['guardian_tax_code', 'CF Genitore'],
  ['guardian_email', 'Email Genitore'],
  ['guardian_phone', 'Telefono Genitore'],
  ['medical_issued_at', 'Data visita medica'],
  ['medical_expires_at', 'Scadenza visita medica'],
  ['medical_type', 'Tipo certificato'],
  ['medical_file', 'File PDF visita medica'],
  ['group_name', 'Gruppo / Squadra / Corso'],
  ['season_name', 'Stagione sportiva'],
  ['fee_title', 'Titolo quota / abbonamento'],
  ['installment_label', 'Rata / Numero rata'],
  ['fee_amount', 'Importo quota / rata'],
  ['fee_paid', 'Importo pagato'],
  ['fee_status', 'Stato pagamento'],
  ['fee_due_date', 'Scadenza rata'],
  ['fee_paid_at', 'Data pagamento'],
  ['fee_method', 'Metodo pagamento'],
  ['receipt_number', 'Numero ricevuta'],
  ['receipt_file', 'File PDF ricevuta'],
  ['member_number', 'Numero Libro Soci'],
  ['admitted_at', 'Data ammissione socio'],
  ['notes', 'Note'],
]

const entityLabels: Record<string, string> = {
  athletes: 'Atleti',
  guardians: 'Genitori/Tutori',
  medical_certificates: 'Visite mediche',
  medical_pdfs: 'PDF Certificati',
  groups: 'Gruppi/Corsi',
  fees: 'Quote e ricevute',
  installments: 'Rate storiche',
  receipts: 'Ricevute',
  libro_soci: 'Libro Soci',
}

interface Props {
  onClose: () => void
  onImported: () => void
}

export function ImportWizardModal({ onClose, onImported }: Props) {
  const [presets, setPresets] = useState<ImportPreset[]>([])
  const [selectedPreset, setSelectedPreset] = useState<string>('auto')
  const [file, setFile] = useState<File | null>(null)
  const [preview, setPreview] = useState<ImportPreview | null>(null)
  const [mapping, setMapping] = useState<Record<string, string>>({})
  const [duplicateMode, setDuplicateMode] = useState<'skip' | 'update'>('skip')
  const [importFees, setImportFees] = useState(true)
  const [importLibroSoci, setImportLibroSoci] = useState(true)
  const [showMapping, setShowMapping] = useState(false)
  const [showHelper, setShowHelper] = useState(false)
  const [diffFilter, setDiffFilter] = useState<'all' | 'create' | 'update' | 'skip'>('all')
  const [copiedHelper, setCopiedHelper] = useState(false)
  const [loadingPreview, setLoadingPreview] = useState(false)
  const [importing, setImporting] = useState(false)
  const [result, setResult] = useState<ImportResult | null>(null)
  const [error, setError] = useState('')
  const previewSeqRef = useRef(0)

  useEffect(() => {
    apiFetch<ImportPreset[]>('/api/import/presets')
      .then(setPresets)
      .catch(() => {})
  }, [])

  const activePresetInfo =
    selectedPreset === 'auto'
      ? presets.find((p) => p.id === preview?.preset_id) || null
      : presets.find((p) => p.id === selectedPreset) || null

  async function runPreview(
    targetFile: File,
    preset: string,
    dupMode: 'skip' | 'update',
    fees: boolean,
    libro: boolean,
    customMap?: Record<string, string>
  ) {
    const reqId = ++previewSeqRef.current
    setLoadingPreview(true)
    setError('')
    setResult(null)
    try {
      const fd = new FormData()
      fd.append('file', targetFile)
      fd.append('preset', preset)
      fd.append('duplicate_mode', dupMode)
      fd.append('import_fees', fees ? 'true' : 'false')
      fd.append('import_libro_soci', libro ? 'true' : 'false')
      if (customMap && Object.keys(customMap).length > 0) {
        fd.append('mapping', JSON.stringify(customMap))
      }
      const res = await fetch('/api/import/preview', {
        method: 'POST',
        credentials: 'same-origin',
        body: fd,
      })
      const data = await res.json().catch(() => ({}))
      if (reqId !== previewSeqRef.current) return
      if (!res.ok) throw new Error(data?.error || `Errore lettura file (HTTP ${res.status})`)
      setPreview(data)
      if (!customMap) {
        setMapping(data.suggested_mapping || {})
      }
    } catch (err) {
      if (reqId !== previewSeqRef.current) return
      setPreview(null)
      setError(err instanceof Error ? err.message : 'Errore lettura file')
    } finally {
      if (reqId === previewSeqRef.current) {
        setLoadingPreview(false)
      }
    }
  }

  function handleSelectFile(nextFile: File | null) {
    previewSeqRef.current++
    setFile(nextFile)
    setPreview(null)
    setResult(null)
    setError('')
    setLoadingPreview(false)
    if (nextFile) {
      runPreview(nextFile, selectedPreset, duplicateMode, importFees, importLibroSoci)
    }
  }

  function handlePresetChange(nextPreset: string) {
    setSelectedPreset(nextPreset)
    setShowHelper(false)
    if (file) {
      runPreview(file, nextPreset, duplicateMode, importFees, importLibroSoci)
    }
  }

  function handleDuplicateModeChange(next: 'skip' | 'update') {
    setDuplicateMode(next)
    if (file) {
      runPreview(file, selectedPreset, next, importFees, importLibroSoci, mapping)
    }
  }

  function handleToggleFees(next: boolean) {
    setImportFees(next)
    if (file) {
      runPreview(file, selectedPreset, duplicateMode, next, importLibroSoci, mapping)
    }
  }

  function handleToggleLibroSoci(next: boolean) {
    setImportLibroSoci(next)
    if (file) {
      runPreview(file, selectedPreset, duplicateMode, importFees, next, mapping)
    }
  }

  async function commitImport(e: FormEvent) {
    e.preventDefault()
    if (!file) return
    setImporting(true)
    setError('')
    try {
      const fd = new FormData()
      fd.append('file', file)
      fd.append('preset', selectedPreset)
      fd.append('mapping', JSON.stringify(mapping))
      fd.append('duplicate_mode', duplicateMode)
      fd.append('import_fees', importFees ? 'true' : 'false')
      fd.append('import_libro_soci', importLibroSoci ? 'true' : 'false')
      const res = await fetch('/api/import/commit', {
        method: 'POST',
        credentials: 'same-origin',
        body: fd,
      })
      const data = await res.json().catch(() => ({}))
      if (!res.ok) throw new Error(data?.error || `Errore importazione (HTTP ${res.status})`)
      setResult(data)
      onImported()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Errore importazione')
    } finally {
      setImporting(false)
    }
  }

  function copyHelperScript() {
    if (!activePresetInfo?.helper_script || !navigator.clipboard) return
    navigator.clipboard
      .writeText(activePresetInfo.helper_script)
      .then(() => {
        setCopiedHelper(true)
        setTimeout(() => setCopiedHelper(false), 2000)
      })
      .catch(() => {})
  }

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50">
      <div className="bg-white rounded-2xl max-w-3xl w-full p-6 space-y-4 max-h-[92vh] overflow-y-auto">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <FileSpreadsheet className="w-5 h-5 text-emerald-600" />
            <div>
              <h3 className="font-bold text-lg text-slate-900">Importa & Migra dati in MiaASD</h3>
              <p className="text-xs text-slate-500">
                Migrazione guidata da Golee, AssoFacile, Sportclubby, TeamSystem, TeamArtist, Geplass, SportEasy, Sportrick, BookyWay o CSV/Excel
              </p>
            </div>
          </div>
          <button type="button" onClick={onClose}>
            <X className="w-5 h-5 text-slate-400 hover:text-slate-700" />
          </button>
        </div>

        {/* Step 1: Competitor / Preset selector */}
        {!result && (
          <div className="space-y-3">
            <div>
              <label className="block text-xs font-semibold text-slate-700 mb-1.5">
                1. Gestionale di origine (o rilevamento automatico)
              </label>
              <div className="flex flex-wrap gap-1.5">
                <button
                  type="button"
                  onClick={() => handlePresetChange('auto')}
                  className={`inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg text-xs font-medium border transition ${
                    selectedPreset === 'auto'
                      ? 'bg-emerald-600 text-white border-emerald-600'
                      : 'bg-white text-slate-700 border-slate-200 hover:bg-slate-50'
                  }`}
                >
                  <Sparkles className="w-3.5 h-3.5" /> Rilevamento automatico
                </button>
                {presets.map((p) => (
                  <button
                    key={p.id}
                    type="button"
                    onClick={() => handlePresetChange(p.id)}
                    className={`px-2.5 py-1.5 rounded-lg text-xs font-medium border transition ${
                      selectedPreset === p.id
                        ? 'bg-emerald-50 text-emerald-800 border-emerald-500'
                        : 'bg-white text-slate-700 border-slate-200 hover:bg-slate-50'
                    }`}
                  >
                    {p.name}
                  </button>
                ))}
              </div>
            </div>

            {/* Export Instructions Panel */}
            {activePresetInfo && (
              <div className="bg-slate-50 border border-slate-200 rounded-xl p-3.5 space-y-2.5 text-xs">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <span className="font-semibold text-slate-900">{activePresetInfo.name}</span>
                    <span className="ml-2 text-slate-500">{activePresetInfo.description}</span>
                  </div>
                  <div className="flex flex-wrap gap-1">
                    {activePresetInfo.entities.map((ent) => (
                      <span
                        key={ent}
                        className="px-1.5 py-0.5 rounded bg-emerald-100/70 text-emerald-800 text-[11px] font-medium"
                      >
                        {entityLabels[ent] || ent}
                      </span>
                    ))}
                  </div>
                </div>
                <ol className="list-decimal pl-4 space-y-1 text-slate-700">
                  {activePresetInfo.export_steps.map((step, idx) => (
                    <li key={idx}>{step}</li>
                  ))}
                </ol>
                {activePresetInfo.export_tips && (
                  <p className="text-slate-600 bg-white border border-slate-200/80 rounded-lg px-2.5 py-1.5">
                    <strong>Suggerimento:</strong> {activePresetInfo.export_tips}
                  </p>
                )}
                {activePresetInfo.helper_script && (
                  <div className="pt-1">
                    <button
                      type="button"
                      onClick={() => setShowHelper((v) => !v)}
                      className="inline-flex items-center gap-1 text-emerald-700 hover:text-emerald-800 font-medium"
                    >
                      <Code2 className="w-3.5 h-3.5" />
                      {activePresetInfo.helper_script_title || 'Mostra script helper browser'}
                      {showHelper ? <ChevronUp className="w-3.5 h-3.5" /> : <ChevronDown className="w-3.5 h-3.5" />}
                    </button>
                    {showHelper && (
                      <div className="mt-2 relative">
                        <pre className="bg-slate-900 text-slate-100 rounded-lg p-3 text-[11px] overflow-x-auto leading-relaxed">
                          {activePresetInfo.helper_script}
                        </pre>
                        <button
                          type="button"
                          onClick={copyHelperScript}
                          className="absolute top-2 right-2 inline-flex items-center gap-1 bg-slate-800 hover:bg-slate-700 text-white px-2 py-1 rounded text-[11px]"
                        >
                          <Copy className="w-3 h-3" /> {copiedHelper ? 'Copiato!' : 'Copia'}
                        </button>
                      </div>
                    )}
                  </div>
                )}
              </div>
            )}

            {/* File Input */}
            <div className="space-y-1.5">
              <label className="block text-xs font-semibold text-slate-700">
                2. Carica il file esportato (.csv, .xlsx multi-foglio o .zip)
              </label>
              <input
                type="file"
                accept=".csv,.xlsx,.zip,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/zip"
                onChange={(e) => handleSelectFile(e.target.files?.[0] || null)}
                className="w-full text-sm text-slate-600 file:mr-3 file:py-1.5 file:px-3 file:rounded-lg file:border-0 file:text-xs file:font-medium file:bg-emerald-50 file:text-emerald-700 hover:file:bg-emerald-100"
              />
              {loadingPreview && <p className="text-xs text-slate-500">Analisi del file e simulazione importazione in corso...</p>}
            </div>
          </div>
        )}

        {error && (
          <div className="text-xs text-red-700 bg-red-50 border border-red-200 rounded-lg px-3 py-2">{error}</div>
        )}

        {/* Step 2: Dry-Run Preview */}
        {preview && !result && (
          <form onSubmit={commitImport} className="space-y-4 pt-3 border-t border-slate-100">
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-slate-700">
                  File: <strong>{preview.filename}</strong> ({preview.total_rows} righe
                  {preview.sheets.length > 1 ? `, ${preview.sheets.length} fogli` : ''})
                </span>
                <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-50 text-emerald-800 border border-emerald-200 font-medium">
                  {preview.auto_detected ? `Rilevato: ${preview.preset_name}` : `Preset: ${preview.preset_name}`}
                </span>
              </div>
              <div className="flex items-center gap-2">
                <span className="text-slate-600">CF duplicato:</span>
                <select
                  value={duplicateMode}
                  onChange={(e) => handleDuplicateModeChange(e.target.value as 'skip' | 'update')}
                  className="rounded border border-slate-300 px-2 py-1 text-xs"
                >
                  <option value="skip">Salta riga</option>
                  <option value="update">Aggiorna atleta esistente</option>
                </select>
              </div>
            </div>

            {/* Dry-run summary cards */}
            <div className="space-y-2">
              <div className="text-xs font-semibold text-slate-700">3. Anteprima migrazione (simulazione prima del salvataggio)</div>
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-center">
                <div className="bg-emerald-50 border border-emerald-100 rounded-lg p-2.5">
                  <div className="text-lg font-bold text-emerald-700">{preview.dry_run.athletes_create}</div>
                  <div className="text-[11px] text-emerald-800">Atleti da creare</div>
                </div>
                <div className="bg-blue-50 border border-blue-100 rounded-lg p-2.5">
                  <div className="text-lg font-bold text-blue-700">{preview.dry_run.athletes_update}</div>
                  <div className="text-[11px] text-blue-800">
                    Da aggiornare{preview.dry_run.athletes_skip > 0 ? ` (${preview.dry_run.athletes_skip} saltati)` : ''}
                  </div>
                </div>
                <div className="bg-slate-50 border border-slate-200 rounded-lg p-2.5">
                  <div className="text-lg font-bold text-slate-700">
                    {preview.dry_run.groups_create} / {preview.dry_run.medical_certs_create}
                  </div>
                  <div className="text-[11px] text-slate-600">
                    Gruppi / Visite{preview.dry_run.medical_pdfs_attach > 0 ? ` (+${preview.dry_run.medical_pdfs_attach} PDF)` : ''}
                  </div>
                </div>
                <div className="bg-amber-50 border border-amber-100 rounded-lg p-2.5">
                  <div className="text-lg font-bold text-amber-800">
                    {preview.dry_run.orders_create} / {preview.dry_run.transactions_create}
                  </div>
                  <div className="text-[11px] text-amber-900">
                    Rate / Ricevute{preview.dry_run.receipt_pdfs_attach > 0 ? ` (+${preview.dry_run.receipt_pdfs_attach} PDF)` : ''}
                  </div>
                </div>
              </div>
              {(preview.dry_run.seasons_create > 0 || preview.dry_run.libro_soci_create > 0) && (
                <div className="flex flex-wrap gap-2 text-[11px] text-slate-600">
                  {preview.dry_run.seasons_create > 0 && (
                    <span className="px-2 py-0.5 rounded bg-indigo-50 text-indigo-700 border border-indigo-200 font-medium">
                      +{preview.dry_run.seasons_create} stagioni storiche da creare
                    </span>
                  )}
                  {preview.dry_run.libro_soci_create > 0 && (
                    <span className="px-2 py-0.5 rounded bg-slate-100 text-slate-700 border border-slate-200 font-medium">
                      +{preview.dry_run.libro_soci_create} voci Libro Soci
                    </span>
                  )}
                </div>
              )}
            </div>

            {/* Entity toggles */}
            <div className="flex flex-wrap items-center gap-4 text-xs text-slate-700">
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={importFees}
                  onChange={(e) => handleToggleFees(e.target.checked)}
                  className="rounded border-slate-300 text-emerald-600 focus:ring-emerald-500"
                />
                Importa rate storiche, pagamenti e ricevute ({preview.dry_run.orders_create} rate, {preview.dry_run.transactions_create} ricevute
                {preview.dry_run.receipt_pdfs_attach > 0 ? `, ${preview.dry_run.receipt_pdfs_attach} PDF` : ''})
              </label>
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={importLibroSoci}
                  onChange={(e) => handleToggleLibroSoci(e.target.checked)}
                  className="rounded border-slate-300 text-emerald-600 focus:ring-emerald-500"
                />
                Importa Libro Soci ({preview.dry_run.libro_soci_create} voci)
              </label>
            </div>

            {/* Per-record Dry-Run Diff Preview */}
            {preview.dry_run.diff_items && preview.dry_run.diff_items.length > 0 && (() => {
              const items = preview.dry_run.diff_items
              const filtered = diffFilter === 'all' ? items : items.filter((it) => it.action === diffFilter)
              return (
                <div className="border border-slate-200 rounded-xl overflow-hidden">
                  <div className="bg-slate-50 px-3 py-2 border-b border-slate-200 flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-semibold text-slate-700">
                      Anteprima differenze (Diff)
                      {preview.dry_run.diff_total > items.length
                        ? ` — prime ${items.length} di ${preview.dry_run.diff_total}`
                        : ` — ${items.length} atleti`}
                    </span>
                    <div className="flex items-center gap-1 text-[11px]">
                      {(
                        [
                          ['all', `Tutti (${items.length})`],
                          ['create', `Nuovi (${preview.dry_run.athletes_create})`],
                          ['update', `Aggiorna (${preview.dry_run.athletes_update})`],
                          ['skip', `Saltati (${preview.dry_run.athletes_skip})`],
                        ] as const
                      ).map(([key, label]) => (
                        <button
                          key={key}
                          type="button"
                          onClick={() => setDiffFilter(key)}
                          className={`px-2 py-0.5 rounded-md font-medium transition ${
                            diffFilter === key
                              ? 'bg-slate-800 text-white'
                              : 'bg-white text-slate-600 border border-slate-200 hover:bg-slate-100'
                          }`}
                        >
                          {label}
                        </button>
                      ))}
                    </div>
                  </div>
                  <div className="divide-y divide-slate-100 max-h-60 overflow-y-auto">
                    {filtered.length === 0 ? (
                      <div className="px-3 py-4 text-xs text-slate-500 text-center">
                        Nessun record per questo filtro.
                      </div>
                    ) : (
                      filtered.map((item, idx) => (
                        <div key={`${item.row}-${idx}`} className="px-3 py-2 text-xs space-y-1.5">
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span
                                className={`px-1.5 py-0.5 rounded text-[10px] font-bold uppercase ${
                                  item.action === 'create'
                                    ? 'bg-emerald-100 text-emerald-800'
                                    : item.action === 'update'
                                      ? 'bg-blue-100 text-blue-800'
                                      : 'bg-slate-200 text-slate-700'
                                }`}
                              >
                                {item.action === 'create' ? 'Nuovo' : item.action === 'update' ? 'Aggiorna' : 'Salta'}
                              </span>
                              <span className="font-semibold text-slate-900">{item.athlete_name || '—'}</span>
                              {item.tax_code && (
                                <span className="font-mono text-[11px] text-slate-500">{item.tax_code}</span>
                              )}
                            </div>
                            <span className="text-[11px] text-slate-400">
                              Riga {item.row}{item.sheet ? ` · ${item.sheet}` : ''}
                            </span>
                          </div>

                          {item.reason && <div className="text-[11px] text-slate-500">{item.reason}</div>}

                          {item.field_changes && item.field_changes.length > 0 && (
                            <div className="flex flex-wrap gap-1.5">
                              {item.field_changes.map((fc, fi) => (
                                <span
                                  key={fi}
                                  className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-blue-50 border border-blue-100 text-[11px] text-blue-900"
                                >
                                  <span className="font-medium">{fc.label}:</span>
                                  <span className="line-through text-slate-500">{fc.old || '∅'}</span>
                                  <ArrowRight className="w-3 h-3 text-blue-500" />
                                  <span className="font-semibold">{fc.new}</span>
                                </span>
                              ))}
                            </div>
                          )}

                          <div className="flex flex-wrap gap-1.5">
                            {item.groups_to_add?.map((g, gi) => (
                              <span
                                key={`g-${gi}`}
                                className="px-1.5 py-0.5 rounded bg-slate-100 text-slate-700 text-[11px]"
                              >
                                Gruppo: {g}
                              </span>
                            ))}
                            {item.medical_action && (
                              <span className="px-1.5 py-0.5 rounded bg-teal-50 text-teal-800 border border-teal-200 text-[11px]">
                                {item.medical_action}
                              </span>
                            )}
                            {item.medical_pdf && (
                              <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-emerald-50 text-emerald-800 border border-emerald-200 text-[11px]">
                                <FileText className="w-3 h-3" /> PDF medico: {item.medical_pdf}
                              </span>
                            )}
                            {item.installments_to_add?.map((inst, ii) => (
                              <span
                                key={`i-${ii}`}
                                className="px-1.5 py-0.5 rounded bg-amber-50 text-amber-900 border border-amber-200 text-[11px]"
                              >
                                {inst}
                              </span>
                            ))}
                            {item.receipt_pdfs?.map((rp, ri) => (
                              <span
                                key={`r-${ri}`}
                                className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-indigo-50 text-indigo-800 border border-indigo-200 text-[11px]"
                              >
                                <FileText className="w-3 h-3" /> PDF ricevuta: {rp}
                              </span>
                            ))}
                          </div>
                        </div>
                      ))
                    )}
                  </div>
                </div>
              )
            })()}

            {preview.warnings.length > 0 && (
              <div className="bg-blue-50 border border-blue-200 rounded-lg p-2.5 text-xs text-blue-900 space-y-1">
                {preview.warnings.map((w, i) => (
                  <div key={i}>{w}</div>
                ))}
              </div>
            )}

            {preview.errors.length > 0 && (
              <div className="bg-amber-50 border border-amber-200 rounded-lg p-2.5 text-xs text-amber-900 space-y-1 max-h-28 overflow-y-auto">
                <div className="font-semibold flex items-center gap-1">
                  <AlertTriangle className="w-3.5 h-3.5" /> {preview.errors.length} righe con avvisi/errori (verranno saltate):
                </div>
                {preview.errors.map((er, i) => (
                  <div key={i}>
                    Riga {er.row}{er.sheet ? ` (${er.sheet})` : ''}: {er.message}
                  </div>
                ))}
              </div>
            )}

            {/* Collapsible column mapping */}
            <div className="border border-slate-200 rounded-lg">
              <button
                type="button"
                onClick={() => setShowMapping((v) => !v)}
                className="w-full flex items-center justify-between px-3 py-2 text-xs font-semibold text-slate-700 bg-slate-50 rounded-lg"
              >
                <span>Mappatura colonne ({Object.values(mapping).filter(Boolean).length} campi collegati)</span>
                {showMapping ? <ChevronUp className="w-4 h-4" /> : <ChevronDown className="w-4 h-4" />}
              </button>
              {showMapping && (
                <div className="p-3 grid grid-cols-1 sm:grid-cols-2 gap-2 border-t border-slate-200">
                  {importFieldLabels.map(([field, label]) => (
                    <div key={field} className="flex items-center justify-between gap-2 text-xs">
                      <span className="text-slate-600 truncate">{label}</span>
                      <select
                        value={mapping[field] || ''}
                        onChange={(e) => {
                          const next = { ...mapping, [field]: e.target.value }
                          setMapping(next)
                          if (file) {
                            runPreview(file, selectedPreset, duplicateMode, importFees, importLibroSoci, next)
                          }
                        }}
                        className="w-40 rounded border border-slate-300 px-2 py-1 text-xs"
                      >
                        <option value="">— Ignora —</option>
                        {preview.headers.map((h, hi) => (
                          <option key={`${hi}-${h}`} value={h}>
                            {h}
                          </option>
                        ))}
                      </select>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* Sample rows */}
            {preview.sample_rows.length > 0 && (
              <div className="overflow-x-auto border border-slate-200 rounded-lg">
                <table className="w-full text-xs text-left">
                  <thead className="bg-slate-50 border-b border-slate-200">
                    <tr>
                      {preview.headers.map((h, hi) => (
                        <th key={`${hi}-${h}`} className="px-2 py-1.5 font-medium text-slate-600 whitespace-nowrap">
                          {h}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {preview.sample_rows.map((r, idx) => (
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
              <button type="button" onClick={onClose} className="px-3 py-2 text-sm text-slate-600">
                Annulla
              </button>
              <button
                disabled={importing || loadingPreview}
                className="bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium disabled:opacity-50"
              >
                {importing
                  ? 'Importazione in corso...'
                  : `Conferma importazione (${preview.dry_run.athletes_create + preview.dry_run.athletes_update} atleti)`}
              </button>
            </div>
          </form>
        )}

        {/* Step 3: Commit Result */}
        {result && (
          <div className="space-y-4 pt-2 border-t border-slate-100">
            <div className="flex items-center gap-2 text-emerald-700 font-semibold text-sm">
              <CheckCircle2 className="w-5 h-5" />
              Migrazione completata ({result.preset_name})
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-center">
              <div className="bg-emerald-50 rounded-lg p-3">
                <div className="text-lg font-bold text-emerald-700">{result.created}</div>
                <div className="text-xs text-emerald-800">Atleti creati</div>
              </div>
              <div className="bg-blue-50 rounded-lg p-3">
                <div className="text-lg font-bold text-blue-700">{result.updated}</div>
                <div className="text-xs text-blue-800">Aggiornati</div>
              </div>
              <div className="bg-slate-100 rounded-lg p-3">
                <div className="text-lg font-bold text-slate-700">
                  {result.groups_created} / {result.medical_certs_created}
                </div>
                <div className="text-xs text-slate-600">
                  Gruppi / Visite{result.medical_pdfs_attached > 0 ? ` (+${result.medical_pdfs_attached} PDF)` : ''}
                </div>
              </div>
              <div className="bg-amber-50 rounded-lg p-3">
                <div className="text-lg font-bold text-amber-800">
                  {result.orders_created} / {result.transactions_created}
                </div>
                <div className="text-xs text-amber-900">
                  Rate / Ricevute{result.receipt_pdfs_attached > 0 ? ` (+${result.receipt_pdfs_attached} PDF)` : ''}
                </div>
              </div>
            </div>
            {(result.seasons_created > 0 || result.libro_soci_created > 0) && (
              <div className="flex flex-wrap gap-2 text-xs text-slate-600">
                {result.seasons_created > 0 && (
                  <span className="px-2 py-0.5 rounded bg-indigo-50 text-indigo-700 border border-indigo-200 font-medium">
                    {result.seasons_created} stagioni storiche create
                  </span>
                )}
                {result.libro_soci_created > 0 && (
                  <span className="px-2 py-0.5 rounded bg-slate-100 text-slate-700 border border-slate-200 font-medium">
                    {result.libro_soci_created} voci Libro Soci create
                  </span>
                )}
              </div>
            )}
            {result.errors.length > 0 && (
              <div className="bg-amber-50 border border-amber-200 rounded-lg p-3 text-xs text-amber-900 space-y-1 max-h-36 overflow-y-auto">
                {result.errors.map((er, i) => (
                  <div key={i}>
                    Riga {er.row}{er.sheet ? ` (${er.sheet})` : ''}: {er.message}
                  </div>
                ))}
              </div>
            )}
            <div className="flex justify-end">
              <button
                onClick={onClose}
                className="bg-slate-900 text-white px-4 py-2 rounded-lg text-sm font-medium"
              >
                Chiudi
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
