import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Plus, Copy, ExternalLink, Trash2, CheckCircle2, XCircle, Check, PenTool, MessageCircle } from 'lucide-react'
import {
  apiFetch,
  formatDateIT,
  formatEuro,
  type ConsentItem,
  type EnrollFieldsConfig,
  type EnrollForm,
  type EnrollSubmission,
  type Group,
} from '../lib/api'
import {
  buildWaMeShareUrl,
  DEFAULT_WHATSAPP_TEMPLATES,
  fetchWhatsAppTemplates,
  renderWhatsAppTemplate,
  type WhatsAppTemplates,
} from '../lib/whatsapp'

const presetLabels: Record<string, string> = {
  annual: 'Tesseramento annuale',
  summer_camp: 'Campus estivo',
  trial: 'Lezione di prova (lead)',
}

export function EnrollFormsPage() {
  const [subtab, setSubtab] = useState<'forms' | 'queue'>('forms')
  const [forms, setForms] = useState<EnrollForm[]>([])
  const [submissions, setSubmissions] = useState<EnrollSubmission[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [preset, setPreset] = useState<'annual' | 'summer_camp' | 'trial'>('annual')
  const [title, setTitle] = useState('')
  const [groupId, setGroupId] = useState('')
  const [feeEuro, setFeeEuro] = useState('200')
  const [requireApproval, setRequireApproval] = useState(true)
  const [requireSignature, setRequireSignature] = useState(true)
  const [askKitSize, setAskKitSize] = useState(true)
  const [customQuestionsText, setCustomQuestionsText] = useState('')
  const [copiedId, setCopiedId] = useState('')
  const [waTpl, setWaTpl] = useState<WhatsAppTemplates>(DEFAULT_WHATSAPP_TEMPLATES)

  function load() {
    apiFetch<EnrollForm[]>('/api/enroll-forms').then(setForms).catch(() => {})
    apiFetch<EnrollSubmission[]>('/api/enroll-submissions').then(setSubmissions).catch(() => {})
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
    fetchWhatsAppTemplates().then(setWaTpl).catch(() => {})
  }
  useEffect(load, [])

  function applyPreset(p: 'annual' | 'summer_camp' | 'trial') {
    setPreset(p)
    if (p === 'trial') {
      setTitle('Richiesta lezione di prova')
      setFeeEuro('0')
      setRequireApproval(true)
      setRequireSignature(false)
      setAskKitSize(false)
      setCustomQuestionsText('Giorni/orari preferiti')
    } else if (p === 'summer_camp') {
      setTitle('Iscrizione Campus Estivo')
      setFeeEuro('120')
      setRequireApproval(true)
      setRequireSignature(true)
      setAskKitSize(true)
      setCustomQuestionsText('Allergie o intolleranze alimentari\nSettimane di partecipazione')
    } else {
      setTitle('Tesseramento stagionale')
      setFeeEuro('200')
      setRequireApproval(false)
      setRequireSignature(true)
      setAskKitSize(true)
      setCustomQuestionsText('')
    }
  }

  async function create(e: FormEvent) {
    e.preventDefault()
    const cents = preset === 'trial' ? 0 : Math.round((parseFloat(feeEuro.replace(',', '.')) || 0) * 100)
    const customQuestions = customQuestionsText
      .split('\n')
      .map((s) => s.trim())
      .filter(Boolean)
    await apiFetch('/api/enroll-forms', {
      method: 'POST',
      body: JSON.stringify({
        title,
        preset,
        group_id: groupId,
        default_fee_cents: cents,
        require_approval: requireApproval,
        allow_renewal: true,
        require_signature: requireSignature,
        fields_config: {
          ask_kit_size: askKitSize,
          ask_medical: preset !== 'trial',
          ask_guardian: true,
          custom_questions: customQuestions,
        },
      }),
    })
    setTitle('')
    setCustomQuestionsText('')
    load()
  }

  async function remove(id: string) {
    if (!confirm('Eliminare questo modulo?')) return
    await apiFetch(`/api/enroll-forms/${id}`, { method: 'DELETE' })
    load()
  }

  async function approve(id: string) {
    await apiFetch(`/api/enroll-submissions/${id}/approve`, { method: 'POST' })
    load()
  }

  async function reject(id: string) {
    const notes = prompt('Motivo del rifiuto (opzionale):') || ''
    await apiFetch(`/api/enroll-submissions/${id}/reject`, {
      method: 'POST',
      body: JSON.stringify({ notes }),
    })
    load()
  }

  function copyLink(f: EnrollForm) {
    const url = `${window.location.origin}/enroll/${f.slug}`
    navigator.clipboard.writeText(url)
    setCopiedId(f.id)
    setTimeout(() => setCopiedId(''), 2000)
  }

  const pendingCount = submissions.filter((s) => s.status === 'pending').length

  return (
    <div className="space-y-6 max-w-4xl">
      <div>
        <h2 className="text-2xl font-bold text-slate-900">Moduli di iscrizione online</h2>
        <p className="text-sm text-slate-500">
          3 preset pronti, consensi GDPR versionati, firma digitale, rinnovo per CF e coda di approvazione
        </p>
      </div>

      <div className="flex gap-2 border-b border-slate-200 pb-2">
        <button
          onClick={() => setSubtab('forms')}
          className={`px-3 py-1.5 rounded-lg text-sm font-medium ${
            subtab === 'forms' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
          }`}
        >
          Moduli ({forms.length})
        </button>
        <button
          onClick={() => setSubtab('queue')}
          className={`px-3 py-1.5 rounded-lg text-sm font-medium inline-flex items-center gap-1.5 ${
            subtab === 'queue' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
          }`}
        >
          Domande & Coda approvazione
          {pendingCount > 0 && (
            <span className="px-1.5 py-0.5 rounded-full text-xs bg-amber-500 text-white">{pendingCount}</span>
          )}
        </button>
      </div>

      {subtab === 'forms' && (
        <>
          <form onSubmit={create} className="bg-white p-5 rounded-xl border border-slate-200 space-y-4">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-xs font-semibold text-slate-500 uppercase">Preset rapido:</span>
              {(['annual', 'summer_camp', 'trial'] as const).map((p) => (
                <button
                  type="button"
                  key={p}
                  onClick={() => applyPreset(p)}
                  className={`px-2.5 py-1 rounded-lg text-xs font-medium border ${
                    preset === p
                      ? 'bg-emerald-50 border-emerald-500 text-emerald-800'
                      : 'border-slate-200 text-slate-600 hover:bg-slate-50'
                  }`}
                >
                  {presetLabels[p]}
                </button>
              ))}
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <input
                required
                placeholder="Titolo modulo *"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <select
                value={groupId}
                onChange={(e) => setGroupId(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Nessun gruppo automatico</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
              <input
                type="number"
                step="0.01"
                disabled={preset === 'trial'}
                placeholder="Quota (€)"
                value={feeEuro}
                onChange={(e) => setFeeEuro(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm disabled:bg-slate-100"
              />
            </div>

            <div className="flex flex-wrap gap-4 text-xs text-slate-700">
              <label className="inline-flex items-center gap-1.5">
                <input
                  type="checkbox"
                  checked={requireApproval}
                  onChange={(e) => setRequireApproval(e.target.checked)}
                />
                Richiedi approvazione segreteria
              </label>
              <label className="inline-flex items-center gap-1.5">
                <input
                  type="checkbox"
                  checked={requireSignature}
                  onChange={(e) => setRequireSignature(e.target.checked)}
                />
                Firma digitale disegnata obbligatoria
              </label>
              <label className="inline-flex items-center gap-1.5">
                <input type="checkbox" checked={askKitSize} onChange={(e) => setAskKitSize(e.target.checked)} />
                Richiedi taglia kit/maglia
              </label>
            </div>

            <div>
              <label className="block text-xs text-slate-500 mb-1">
                Domande personalizzate (una per riga, opzionale)
              </label>
              <textarea
                rows={2}
                value={customQuestionsText}
                onChange={(e) => setCustomQuestionsText(e.target.value)}
                placeholder="es. Allergie alimentari&#10;Taglia pantaloncini"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>

            <button className="inline-flex items-center justify-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
              <Plus className="w-4 h-4" /> Crea modulo
            </button>
          </form>

          <div className="space-y-3">
            {forms.map((f) => (
              <div
                key={f.id}
                className="bg-white p-5 rounded-xl border border-slate-200 flex flex-wrap items-center justify-between gap-4"
              >
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-semibold text-slate-900">{f.title}</span>
                    <span className="px-2 py-0.5 rounded bg-slate-100 text-slate-600 text-[11px]">
                      {presetLabels[f.preset] || f.preset}
                    </span>
                    {f.require_approval && (
                      <span className="px-2 py-0.5 rounded bg-amber-50 text-amber-700 text-[11px]">
                        Coda approvazione
                      </span>
                    )}
                    {f.require_signature && (
                      <span className="px-2 py-0.5 rounded bg-blue-50 text-blue-700 text-[11px]">Firma</span>
                    )}
                  </div>
                  <div className="text-xs text-slate-500 mt-0.5">
                    {f.group_name ? `Gruppo: ${f.group_name} · ` : ''}
                    {f.default_fee_cents > 0 ? `Quota automatica: ${formatEuro(f.default_fee_cents)}` : 'Nessuna quota'}
                  </div>
                  <div className="text-xs text-emerald-700 font-mono mt-1">/enroll/{f.slug}</div>
                </div>
                <div className="flex items-center gap-2">
                  <button
                    onClick={() => copyLink(f)}
                    className="inline-flex items-center gap-1.5 bg-slate-100 hover:bg-slate-200 text-slate-700 px-3 py-1.5 rounded-lg text-xs font-medium"
                  >
                    <Copy className="w-3.5 h-3.5" /> {copiedId === f.id ? 'Copiato!' : 'Copia link'}
                  </button>
                  <a
                    href={buildWaMeShareUrl(
                      renderWhatsAppTemplate(waTpl.enrollment_body, {
                        club_name: waTpl.club_name || 'la società',
                        form_title: f.title,
                        enroll_url: `${window.location.origin}/enroll/${f.slug}`,
                      })
                    )}
                    target="_blank"
                    rel="noreferrer"
                    title="Condividi link di iscrizione su WhatsApp"
                    className="inline-flex items-center gap-1 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-3 py-1.5 rounded-lg text-xs font-medium"
                  >
                    <MessageCircle className="w-3.5 h-3.5" /> WhatsApp
                  </a>
                  <a
                    href={`/enroll/${f.slug}`}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-3 py-1.5 rounded-lg text-xs font-medium"
                  >
                    <ExternalLink className="w-3.5 h-3.5" /> Apri
                  </a>
                  <button onClick={() => remove(f.id)} className="text-slate-400 hover:text-red-600 p-1.5">
                    <Trash2 className="w-4 h-4" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        </>
      )}

      {subtab === 'queue' && (
        <div className="space-y-3">
          {submissions.length === 0 ? (
            <div className="bg-white rounded-xl border border-slate-200 p-8 text-center text-sm text-slate-500">
              Nessuna domanda di iscrizione ricevuta finora.
            </div>
          ) : (
            submissions.map((s) => (
              <div key={s.id} className="bg-white rounded-xl border border-slate-200 p-5 space-y-3">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="font-semibold text-slate-900">
                        {s.payload.last_name} {s.payload.first_name}
                      </span>
                      <span
                        className={`px-2 py-0.5 rounded-full text-xs font-medium ${
                          s.status === 'pending'
                            ? 'bg-amber-100 text-amber-800'
                            : s.status === 'approved'
                            ? 'bg-emerald-100 text-emerald-800'
                            : 'bg-red-100 text-red-700'
                        }`}
                      >
                        {s.status === 'pending' ? 'In attesa' : s.status === 'approved' ? 'Approvata' : 'Rifiutata'}
                      </span>
                    </div>
                    <div className="text-xs text-slate-500 mt-0.5">
                      Modulo: <strong>{s.form_title}</strong> · Ricevuta il {formatDateIT(s.created_at)}
                      {s.payload.tax_code && ` · CF ${s.payload.tax_code}`}
                      {s.payload.kit_size && ` · Taglia ${s.payload.kit_size}`}
                    </div>
                    {s.payload.custom_answers && Object.keys(s.payload.custom_answers).length > 0 && (
                      <div className="text-xs text-slate-600 mt-1 space-y-0.5">
                        {Object.entries(s.payload.custom_answers).map(([q, ans]) => (
                          <div key={q}>
                            <span className="font-medium">{q}:</span> {ans}
                          </div>
                        ))}
                      </div>
                    )}
                    <div className="text-[11px] text-slate-500 mt-1">
                      Consensi: {s.consents.map((c) => `${c.key} v${c.version} (${c.accepted ? 'Sì' : 'No'})`).join(' · ')}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    {s.signature_data && (
                      <img
                        src={s.signature_data}
                        alt="Firma"
                        className="h-12 border border-slate-200 rounded bg-slate-50 px-1"
                      />
                    )}
                    {s.status === 'pending' && (
                      <>
                        <button
                          onClick={() => approve(s.id)}
                          className="inline-flex items-center gap-1 bg-emerald-600 hover:bg-emerald-700 text-white px-3 py-1.5 rounded-lg text-xs font-medium"
                        >
                          <Check className="w-3.5 h-3.5" /> Approva
                        </button>
                        <button
                          onClick={() => reject(s.id)}
                          className="inline-flex items-center gap-1 bg-red-50 hover:bg-red-100 text-red-700 px-3 py-1.5 rounded-lg text-xs font-medium"
                        >
                          <XCircle className="w-3.5 h-3.5" /> Rifiuta
                        </button>
                      </>
                    )}
                  </div>
                </div>
              </div>
            ))
          )}
        </div>
      )}
    </div>
  )
}

function SignaturePad({ onChange }: { onChange: (dataUrl: string) => void }) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const drawing = useRef(false)

  function getPos(e: React.PointerEvent<HTMLCanvasElement>) {
    const c = e.currentTarget
    const rect = c.getBoundingClientRect()
    const scaleX = rect.width > 0 ? c.width / rect.width : 1
    const scaleY = rect.height > 0 ? c.height / rect.height : 1
    return {
      x: (e.clientX - rect.left) * scaleX,
      y: (e.clientY - rect.top) * scaleY,
    }
  }

  function start(e: React.PointerEvent<HTMLCanvasElement>) {
    const c = canvasRef.current
    if (!c) return
    const ctx = c.getContext('2d')
    if (!ctx) return
    drawing.current = true
    const { x, y } = getPos(e)
    ctx.beginPath()
    ctx.moveTo(x, y)
    ctx.lineWidth = 2
    ctx.lineCap = 'round'
    ctx.strokeStyle = '#0f172a'
  }

  function move(e: React.PointerEvent<HTMLCanvasElement>) {
    if (!drawing.current) return
    const c = canvasRef.current
    const ctx = c?.getContext('2d')
    if (!c || !ctx) return
    const { x, y } = getPos(e)
    ctx.lineTo(x, y)
    ctx.stroke()
  }

  function end() {
    if (!drawing.current) return
    drawing.current = false
    const c = canvasRef.current
    if (c) onChange(c.toDataURL('image/png'))
  }

  function clear() {
    const c = canvasRef.current
    const ctx = c?.getContext('2d')
    if (c && ctx) {
      ctx.clearRect(0, 0, c.width, c.height)
      onChange('')
    }
  }

  return (
    <div className="space-y-1.5">
      <div className="flex items-center justify-between text-xs text-slate-600">
        <span className="inline-flex items-center gap-1 font-medium">
          <PenTool className="w-3.5 h-3.5" /> Firma digitale (disegna con mouse o dito)
        </span>
        <button type="button" onClick={clear} className="text-slate-500 hover:text-red-600">
          Cancella firma
        </button>
      </div>
      <canvas
        ref={canvasRef}
        width={480}
        height={120}
        onPointerDown={start}
        onPointerMove={move}
        onPointerUp={end}
        onPointerLeave={end}
        className="w-full h-28 bg-slate-50 border border-slate-300 rounded-lg touch-none cursor-crosshair"
      />
    </div>
  )
}

export function PublicEnrollPage({ slug }: { slug: string }) {
  const [info, setInfo] = useState<{
    title: string
    description: string
    preset: string
    default_fee_cents: number
    privacy_text: string
    require_approval: boolean
    require_signature: boolean
    fields_config: EnrollFieldsConfig
    consents_config: ConsentItem[]
    club_name: string
    season_name: string
  } | null>(null)
  const [error, setError] = useState('')
  const [doneMsg, setDoneMsg] = useState('')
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
    medical_type: 'non_agonistico',
    medical_expires_at: '',
    kit_size: '',
    custom_answers: {} as Record<string, string>,
    consents_accepted: {} as Record<string, boolean>,
    signature_data: '',
  })

  useEffect(() => {
    apiFetch<typeof info>(`/api/public/enroll/${slug}`)
      .then(setInfo)
      .catch((e) => setError(e.message))
  }, [slug])

  async function submit(e: FormEvent) {
    e.preventDefault()
    setError('')
    try {
      const res = await apiFetch<{ message: string }>(`/api/public/enroll/${slug}`, {
        method: 'POST',
        body: JSON.stringify({
          ...form,
          privacy_accepted: Boolean(form.consents_accepted['gdpr_privacy']),
        }),
      })
      setDoneMsg(res.message || 'Iscrizione inviata con successo!')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Errore invio')
    }
  }

  if (doneMsg) {
    return (
      <div className="min-h-screen flex items-center justify-center p-4 bg-slate-50">
        <div className="max-w-md w-full bg-white p-8 rounded-2xl border border-slate-200 text-center space-y-3">
          <CheckCircle2 className="w-12 h-12 text-emerald-600 mx-auto" />
          <h1 className="text-xl font-bold text-slate-900">{doneMsg}</h1>
          <p className="text-sm text-slate-600">
            I dati sono stati ricevuti da <strong>{info?.club_name}</strong>. Puoi chiudere questa pagina.
          </p>
        </div>
      </div>
    )
  }

  if (!info) {
    return (
      <div className="min-h-screen flex items-center justify-center p-4 bg-slate-50 text-sm text-slate-600">
        {error || 'Caricamento modulo...'}
      </div>
    )
  }

  return (
    <div className="min-h-screen bg-slate-50 py-10 px-4">
      <div className="max-w-xl mx-auto bg-white rounded-2xl border border-slate-200 p-8 space-y-6">
        <div className="border-b border-slate-100 pb-4">
          <div className="text-xs font-semibold uppercase tracking-wide text-emerald-700">
            {info.club_name} · Stagione {info.season_name}
          </div>
          <h1 className="text-2xl font-bold text-slate-900 mt-1">{info.title}</h1>
          {info.default_fee_cents > 0 && (
            <p className="text-sm text-slate-600 mt-1">
              Quota prevista: <strong>{formatEuro(info.default_fee_cents)}</strong>
            </p>
          )}
        </div>

        <form onSubmit={submit} className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <input
              required
              placeholder="Nome atleta *"
              value={form.first_name}
              onChange={(e) => setForm({ ...form, first_name: e.target.value })}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              required
              placeholder="Cognome atleta *"
              value={form.last_name}
              onChange={(e) => setForm({ ...form, last_name: e.target.value })}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              placeholder="Codice Fiscale atleta (per rinnovo automatico)"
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
              placeholder="Email"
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

          {info.fields_config.ask_kit_size && (
            <div>
              <label className="block text-xs font-semibold text-slate-500 uppercase mb-1">Taglia kit / maglia</label>
              <select
                value={form.kit_size}
                onChange={(e) => setForm({ ...form, kit_size: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Seleziona taglia...</option>
                {['XXS', 'XS', 'S', 'M', 'L', 'XL', 'XXL'].map((sz) => (
                  <option key={sz} value={sz}>
                    {sz}
                  </option>
                ))}
              </select>
            </div>
          )}

          {info.fields_config.ask_guardian && (
            <div className="pt-2 border-t border-slate-100">
              <p className="text-xs font-semibold text-slate-500 uppercase mb-2">Genitore / Tutore (se minorenne)</p>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <input
                  placeholder="Nome e cognome genitore"
                  value={form.guardian_name}
                  onChange={(e) => setForm({ ...form, guardian_name: e.target.value })}
                  className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
                />
                <input
                  placeholder="Codice Fiscale genitore (per 730)"
                  value={form.guardian_tax_code}
                  onChange={(e) => setForm({ ...form, guardian_tax_code: e.target.value })}
                  className="rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
                />
              </div>
            </div>
          )}

          {info.fields_config.ask_medical && (
            <div className="pt-2 border-t border-slate-100">
              <p className="text-xs font-semibold text-slate-500 uppercase mb-2">
                Scadenza certificato medico (se già disponibile)
              </p>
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
          )}

          {info.fields_config.custom_questions?.length > 0 && (
            <div className="pt-2 border-t border-slate-100 space-y-2">
              <p className="text-xs font-semibold text-slate-500 uppercase">Informazioni aggiuntive</p>
              {info.fields_config.custom_questions.map((q) => (
                <div key={q}>
                  <label className="block text-xs text-slate-600 mb-1">{q}</label>
                  <input
                    value={form.custom_answers[q] || ''}
                    onChange={(e) =>
                      setForm({ ...form, custom_answers: { ...form.custom_answers, [q]: e.target.value } })
                    }
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
              ))}
            </div>
          )}

          {/* Versioned consents */}
          <div className="pt-2 border-t border-slate-100 space-y-2.5">
            <p className="text-xs font-semibold text-slate-500 uppercase">Consensi e liberatorie</p>
            {info.consents_config.map((c) => (
              <label key={c.key} className="flex items-start gap-2.5 text-xs text-slate-600">
                <input
                  type="checkbox"
                  required={c.required}
                  checked={Boolean(form.consents_accepted[c.key])}
                  onChange={(e) =>
                    setForm({
                      ...form,
                      consents_accepted: { ...form.consents_accepted, [c.key]: e.target.checked },
                    })
                  }
                  className="mt-0.5"
                />
                <span>
                  <strong className="text-slate-800">
                    {c.title} (v{c.version}){c.required ? ' *' : ''}
                  </strong>
                  : {c.text}
                </span>
              </label>
            ))}
          </div>

          {info.require_signature && (
            <div className="pt-2 border-t border-slate-100">
              <SignaturePad onChange={(data) => setForm({ ...form, signature_data: data })} />
            </div>
          )}

          {error && <p className="text-sm text-red-600 bg-red-50 px-3 py-2 rounded-lg">{error}</p>}

          <button className="w-full bg-emerald-600 hover:bg-emerald-700 text-white font-medium py-2.5 rounded-lg text-sm">
            Invia iscrizione
          </button>
        </form>
      </div>
    </div>
  )
}
