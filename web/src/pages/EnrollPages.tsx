import { useEffect, useState, type FormEvent } from 'react'
import { Plus, Copy, ExternalLink, Trash2, CheckCircle2 } from 'lucide-react'
import { apiFetch, formatEuro, type EnrollForm, type Group } from '../lib/api'

export function EnrollFormsPage() {
  const [forms, setForms] = useState<EnrollForm[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [title, setTitle] = useState('')
  const [groupId, setGroupId] = useState('')
  const [feeEuro, setFeeEuro] = useState('200')
  const [copiedId, setCopiedId] = useState('')

  function load() {
    apiFetch<EnrollForm[]>('/api/enroll-forms').then(setForms).catch(() => {})
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
  }
  useEffect(load, [])

  async function create(e: FormEvent) {
    e.preventDefault()
    const cents = Math.round((parseFloat(feeEuro.replace(',', '.')) || 0) * 100)
    await apiFetch('/api/enroll-forms', {
      method: 'POST',
      body: JSON.stringify({ title, group_id: groupId, default_fee_cents: cents }),
    })
    setTitle('')
    load()
  }

  async function remove(id: string) {
    if (!confirm('Eliminare questo modulo?')) return
    await apiFetch(`/api/enroll-forms/${id}`, { method: 'DELETE' })
    load()
  }

  function copyLink(f: EnrollForm) {
    const url = `${window.location.origin}/enroll/${f.slug}`
    navigator.clipboard.writeText(url)
    setCopiedId(f.id)
    setTimeout(() => setCopiedId(''), 2000)
  }

  return (
    <div className="space-y-6 max-w-4xl">
      <div>
        <h2 className="text-2xl font-bold text-slate-900">Moduli di iscrizione online</h2>
        <p className="text-sm text-slate-500">
          Crea un link pubblico da inviare su WhatsApp o email a genitori e tesserati
        </p>
      </div>

      <form onSubmit={create} className="bg-white p-5 rounded-xl border border-slate-200 grid grid-cols-1 sm:grid-cols-4 gap-3">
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
          placeholder="Quota (€)"
          value={feeEuro}
          onChange={(e) => setFeeEuro(e.target.value)}
          className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
        />
        <button className="inline-flex items-center justify-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
          <Plus className="w-4 h-4" /> Crea modulo
        </button>
      </form>

      <div className="space-y-3">
        {forms.map((f) => (
          <div key={f.id} className="bg-white p-5 rounded-xl border border-slate-200 flex flex-wrap items-center justify-between gap-4">
            <div>
              <div className="font-semibold text-slate-900">{f.title}</div>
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
    </div>
  )
}

export function PublicEnrollPage({ slug }: { slug: string }) {
  const [info, setInfo] = useState<{
    title: string
    description: string
    default_fee_cents: number
    privacy_text: string
    club_name: string
    season_name: string
  } | null>(null)
  const [error, setError] = useState('')
  const [done, setDone] = useState(false)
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
    privacy_accepted: false,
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
      await apiFetch(`/api/public/enroll/${slug}`, { method: 'POST', body: JSON.stringify(form) })
      setDone(true)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Errore invio')
    }
  }

  if (done) {
    return (
      <div className="min-h-screen flex items-center justify-center p-4 bg-slate-50">
        <div className="max-w-md w-full bg-white p-8 rounded-2xl border border-slate-200 text-center space-y-3">
          <CheckCircle2 className="w-12 h-12 text-emerald-600 mx-auto" />
          <h1 className="text-xl font-bold text-slate-900">Iscrizione inviata!</h1>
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
              placeholder="Codice Fiscale atleta"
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

          <div className="pt-2 border-t border-slate-100">
            <p className="text-xs font-semibold text-slate-500 uppercase mb-2">Scadenza certificato medico (se già disponibile)</p>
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

          <label className="flex items-start gap-2.5 text-xs text-slate-600 pt-2">
            <input
              type="checkbox"
              required
              checked={form.privacy_accepted}
              onChange={(e) => setForm({ ...form, privacy_accepted: e.target.checked })}
              className="mt-0.5"
            />
            <span>{info.privacy_text}</span>
          </label>

          {error && <p className="text-sm text-red-600 bg-red-50 px-3 py-2 rounded-lg">{error}</p>}

          <button className="w-full bg-emerald-600 hover:bg-emerald-700 text-white font-medium py-2.5 rounded-lg text-sm">
            Invia iscrizione
          </button>
        </form>
      </div>
    </div>
  )
}
