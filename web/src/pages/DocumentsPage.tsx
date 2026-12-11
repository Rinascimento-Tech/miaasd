import { useEffect, useState, type FormEvent } from 'react'
import { Printer, Plus, Trash2, Download, Award, FileText, RefreshCw, X } from 'lucide-react'
import { apiFetch, formatDateIT, type Athlete, type Club, type Group } from '../lib/api'

interface DocTemplate {
  id: string
  code: string
  name: string
  category: string
  body_text: string
  is_builtin: boolean
}

interface MembershipCard {
  id: string
  athlete_id: string
  athlete_name: string
  tax_code: string
  federation: string
  card_number: string
  issued_at: string
  expires_at: string
  status: 'active' | 'expiring' | 'expired'
}

interface CustomFieldDef {
  id: string
  field_key: string
  label: string
  field_type: string
}

export function DocumentsPage({ onSeasonRenewed }: { onSeasonRenewed: () => void }) {
  const [subtab, setSubtab] = useState<'docs' | 'cards' | 'custom'>('docs')
  const [templates, setTemplates] = useState<DocTemplate[]>([])
  const [athletes, setAthletes] = useState<Athlete[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [cards, setCards] = useState<MembershipCard[]>([])
  const [fields, setFields] = useState<CustomFieldDef[]>([])

  // Render document state (#12)
  const [selTpl, setSelTpl] = useState('')
  const [selAth, setSelAth] = useState('')
  const [renderedDoc, setRenderedDoc] = useState<{ title: string; content: string; club: Club } | null>(null)
  const [newTplName, setNewTplName] = useState('')
  const [newTplBody, setNewTplBody] = useState('')

  // Membership card state (#20)
  const [cardAth, setCardAth] = useState('')
  const [cardFed, setCardFed] = useState('CSI')
  const [cardNum, setCardNum] = useState('')
  const [cardExp, setCardExp] = useState('')

  // Custom field + season renewal (#19)
  const [cfLabel, setCfLabel] = useState('')
  const [cfType, setCfType] = useState('text')
  const [renewName, setRenewName] = useState('')
  const [renewGroups, setRenewGroups] = useState<string[]>([])
  const [renewMsg, setRenewMsg] = useState('')

  function load() {
    apiFetch<DocTemplate[]>('/api/doc-templates').then((t) => {
      setTemplates(t)
      if (!selTpl && t.length > 0) setSelTpl(t[0].id)
    }).catch(() => {})
    apiFetch<Athlete[]>('/api/athletes').then(setAthletes).catch(() => {})
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
    apiFetch<MembershipCard[]>('/api/membership-cards').then(setCards).catch(() => {})
    apiFetch<CustomFieldDef[]>('/api/custom-fields').then(setFields).catch(() => {})
  }
  useEffect(load, [])

  async function renderDoc(e: FormEvent) {
    e.preventDefault()
    if (!selTpl || !selAth) return
    const res = await apiFetch<{ title: string; content: string; club: Club }>('/api/doc-templates/render', {
      method: 'POST',
      body: JSON.stringify({ template_id: selTpl, athlete_id: selAth }),
    })
    setRenderedDoc(res)
  }

  async function createTpl(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/doc-templates', { method: 'POST', body: JSON.stringify({ name: newTplName, body_text: newTplBody }) })
    setNewTplName('')
    setNewTplBody('')
    load()
  }

  async function createCard(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/membership-cards', {
      method: 'POST',
      body: JSON.stringify({ athlete_id: cardAth, federation: cardFed, card_number: cardNum, expires_at: cardExp }),
    })
    setCardNum('')
    load()
  }

  async function createField(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/custom-fields', { method: 'POST', body: JSON.stringify({ label: cfLabel, field_type: cfType, show_in_table: true }) })
    setCfLabel('')
    load()
  }

  async function renewSeason(e: FormEvent) {
    e.preventDefault()
    const res = await apiFetch<{ groups_copied: number; members_copied: number }>('/api/seasons/renew', {
      method: 'POST',
      body: JSON.stringify({ new_season_name: renewName, group_ids: renewGroups, activate: true }),
    })
    setRenewMsg(`Stagione "${renewName}" attivata: copiati ${res.groups_copied} gruppi e ${res.members_copied} iscrizioni.`)
    setRenewName('')
    onSeasonRenewed()
    load()
  }

  return (
    <div className="space-y-6 max-w-5xl">
      <div className="no-print">
        <h2 className="text-2xl font-bold text-slate-900">Documenti PDF, Tesseramenti & Rinnovo</h2>
        <p className="text-sm text-slate-500">
          Moduli italiani precompilati, tessere federali/EPS, campi personalizzati e wizard rinnovo stagione
        </p>
      </div>

      <div className="flex flex-wrap gap-2 border-b border-slate-200 pb-2 no-print">
        {[
          ['docs', 'Moduli PDF ASD', FileText],
          ['cards', 'Tesseramenti Federali', Award],
          ['custom', 'Campi Custom & Rinnovo Stagione', RefreshCw],
        ].map(([id, label, Icon]: any) => (
          <button
            key={id}
            onClick={() => setSubtab(id)}
            className={`px-3 py-1.5 rounded-lg text-sm font-medium inline-flex items-center gap-1.5 ${
              subtab === id ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
            }`}
          >
            <Icon className="w-4 h-4" /> {label}
          </button>
        ))}
      </div>

      {/* #12 Document Generator */}
      {subtab === 'docs' && (
        <div className="space-y-6 no-print">
          <form onSubmit={renderDoc} className="bg-white p-5 rounded-xl border border-slate-200 grid grid-cols-1 sm:grid-cols-3 gap-3">
            <select
              required
              value={selTpl}
              onChange={(e) => setSelTpl(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              {templates.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </select>
            <select
              required
              value={selAth}
              onChange={(e) => setSelAth(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              <option value="">Seleziona atleta *</option>
              {athletes.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.last_name} {a.first_name}
                </option>
              ))}
            </select>
            <button className="inline-flex items-center justify-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
              <Printer className="w-4 h-4" /> Genera documento
            </button>
          </form>

          <form onSubmit={createTpl} className="bg-white p-5 rounded-xl border border-slate-200 space-y-3">
            <h3 className="font-semibold text-slate-900 text-sm">Crea modello personalizzato</h3>
            <p className="text-xs text-slate-500">
              Variabili supportate: <code>{'{{athlete.full_name}}'}</code>, <code>{'{{athlete.tax_code}}'}</code>,{' '}
              <code>{'{{guardian.name}}'}</code>, <code>{'{{club.name}}'}</code>, <code>{'{{season.name}}'}</code>,{' '}
              <code>{'{{today}}'}</code>
            </p>
            <input
              required
              placeholder="Titolo modello"
              value={newTplName}
              onChange={(e) => setNewTplName(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <textarea
              required
              rows={4}
              placeholder="Testo del documento con variabili..."
              value={newTplBody}
              onChange={(e) => setNewTplBody(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <button className="inline-flex items-center gap-1 bg-slate-900 text-white px-4 py-2 rounded-lg text-xs font-medium">
              <Plus className="w-3.5 h-3.5" /> Salva modello
            </button>
          </form>
        </div>
      )}

      {/* #20 Membership Cards */}
      {subtab === 'cards' && (
        <div className="space-y-5 no-print">
          <div className="flex justify-end gap-2">
            <a
              href="/api/membership-cards/export?format=xlsx"
              className="inline-flex items-center gap-1.5 bg-slate-900 text-white px-3 py-2 rounded-lg text-xs font-medium"
            >
              <Download className="w-3.5 h-3.5" /> Export Federazioni (.xlsx)
            </a>
            <a
              href="/api/membership-cards/export?format=csv"
              className="inline-flex items-center gap-1.5 border border-slate-300 bg-white text-slate-700 px-3 py-2 rounded-lg text-xs font-medium"
            >
              CSV
            </a>
          </div>

          <form onSubmit={createCard} className="bg-white p-5 rounded-xl border border-slate-200 grid grid-cols-1 sm:grid-cols-5 gap-3">
            <select
              required
              value={cardAth}
              onChange={(e) => setCardAth(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              <option value="">Atleta *</option>
              {athletes.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.last_name} {a.first_name}
                </option>
              ))}
            </select>
            <input
              required
              placeholder="Federazione / EPS"
              value={cardFed}
              onChange={(e) => setCardFed(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              placeholder="Numero tessera"
              value={cardNum}
              onChange={(e) => setCardNum(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              type="date"
              value={cardExp}
              onChange={(e) => setCardExp(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Aggiungi tessera</button>
          </form>

          <div className="bg-white rounded-xl border border-slate-200 overflow-x-auto">
            <table className="w-full text-sm text-left">
              <thead className="bg-slate-50 text-slate-600 border-b border-slate-200">
                <tr>
                  <th className="px-4 py-3 font-medium">Atleta</th>
                  <th className="px-4 py-3 font-medium">Ente / Federazione</th>
                  <th className="px-4 py-3 font-medium">N. Tessera</th>
                  <th className="px-4 py-3 font-medium">Stato</th>
                  <th className="px-4 py-3 font-medium text-right">Azioni</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {cards.map((c) => (
                  <tr key={c.id}>
                    <td className="px-4 py-3 font-medium">{c.athlete_name}</td>
                    <td className="px-4 py-3">{c.federation}</td>
                    <td className="px-4 py-3 font-mono text-xs">{c.card_number || '—'}</td>
                    <td className="px-4 py-3">
                      <span
                        className={`px-2 py-0.5 rounded-full text-xs font-medium ${
                          c.status === 'active'
                            ? 'bg-emerald-100 text-emerald-700'
                            : c.status === 'expiring'
                            ? 'bg-amber-100 text-amber-700'
                            : 'bg-red-100 text-red-700'
                        }`}
                      >
                        {c.status === 'active' ? 'Tessera Attiva' : c.status === 'expiring' ? 'In scadenza' : 'Scaduta'}
                        {c.expires_at && ` · ${formatDateIT(c.expires_at)}`}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-right">
                      <button
                        onClick={() => apiFetch(`/api/membership-cards/${c.id}`, { method: 'DELETE' }).then(load)}
                        className="text-slate-400 hover:text-red-600 p-1"
                      >
                        <Trash2 className="w-4 h-4" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* #19 Custom Fields & Season Renewal Wizard */}
      {subtab === 'custom' && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-6 no-print">
          <div className="bg-white rounded-xl border border-slate-200 p-5 space-y-4">
            <h3 className="font-semibold text-slate-900">Campi personalizzati atleta</h3>
            <form onSubmit={createField} className="flex gap-2">
              <input
                required
                placeholder="es. Numero maglia, Cintura, Allergie"
                value={cfLabel}
                onChange={(e) => setCfLabel(e.target.value)}
                className="flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
              <select
                value={cfType}
                onChange={(e) => setCfType(e.target.value)}
                className="rounded-lg border border-slate-300 px-2 py-1.5 text-xs"
              >
                <option value="text">Testo</option>
                <option value="number">Numero</option>
                <option value="date">Data</option>
              </select>
              <button className="bg-slate-900 text-white px-3 py-1.5 rounded-lg text-xs font-medium">Aggiungi</button>
            </form>
            <div className="space-y-1.5 text-xs">
              {fields.map((f) => (
                <div key={f.id} className="flex justify-between items-center bg-slate-50 px-3 py-2 rounded-lg">
                  <span>
                    <strong>{f.label}</strong> ({f.field_type})
                  </span>
                  <button
                    onClick={() => apiFetch(`/api/custom-fields/${f.id}`, { method: 'DELETE' }).then(load)}
                    className="text-slate-400 hover:text-red-600"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              ))}
            </div>
          </div>

          <form onSubmit={renewSeason} className="bg-white rounded-xl border border-slate-200 p-5 space-y-4">
            <h3 className="font-semibold text-slate-900">Wizard Rinnovo Stagione (1 click)</h3>
            <p className="text-xs text-slate-500">
              Crea una nuova stagione copiando i gruppi selezionati e gli atleti attivi, mantenendo lo storico archiviato.
            </p>
            <input
              required
              placeholder="Nome nuova stagione (es. 2027/28)"
              value={renewName}
              onChange={(e) => setRenewName(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <div className="flex flex-wrap gap-2">
              {groups.map((g) => {
                const sel = renewGroups.includes(g.id)
                return (
                  <button
                    type="button"
                    key={g.id}
                    onClick={() =>
                      setRenewGroups(sel ? renewGroups.filter((x) => x !== g.id) : [...renewGroups, g.id])
                    }
                    className={`px-2.5 py-1 rounded-lg text-xs border ${
                      sel ? 'bg-emerald-50 border-emerald-500 text-emerald-800 font-medium' : 'border-slate-200 text-slate-600'
                    }`}
                  >
                    {g.name}
                  </button>
                )
              })}
            </div>
            {renewMsg && <div className="text-xs text-emerald-700 bg-emerald-50 px-3 py-2 rounded-lg">{renewMsg}</div>}
            <button className="bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
              Avvia nuova stagione e copia gruppi
            </button>
          </form>
        </div>
      )}

      {/* Printable Document Preview Modal */}
      {renderedDoc && (
        <div className="fixed inset-0 bg-black/50 flex items-center justify-center p-4 z-50">
          <div className="bg-white rounded-2xl max-w-2xl w-full p-8 space-y-6 shadow-xl max-h-[90vh] overflow-y-auto">
            <div className="flex items-start justify-between border-b-2 pb-4" style={{ borderColor: renderedDoc.club.brand_color || '#059669' }}>
              <div className="flex items-center gap-3">
                {renderedDoc.club.logo_url && <img src={renderedDoc.club.logo_url} alt="Logo" className="h-12 w-12 object-contain" />}
                <div>
                  <div className="font-bold text-slate-900">{renderedDoc.club.name}</div>
                  <div className="text-xs text-slate-500">
                    {renderedDoc.club.tax_code && `C.F. ${renderedDoc.club.tax_code}`} · {renderedDoc.club.city}
                  </div>
                </div>
              </div>
              <div className="text-xs font-semibold text-slate-500 uppercase">{renderedDoc.title}</div>
            </div>
            <pre className="whitespace-pre-wrap font-sans text-sm leading-relaxed text-slate-800">{renderedDoc.content}</pre>
            <div className="flex justify-end pt-4 border-t border-slate-100 text-xs text-slate-600">
              <div className="text-right">
                <div>Il Presidente</div>
                {renderedDoc.club.signature_url && (
                  <img src={renderedDoc.club.signature_url} alt="Firma" className="h-14 max-w-[180px] object-contain ml-auto my-1" />
                )}
                <div className="font-semibold text-slate-900">{renderedDoc.club.president_name || renderedDoc.club.name}</div>
              </div>
            </div>
            <div className="flex justify-end gap-2 no-print">
              <button onClick={() => setRenderedDoc(null)} className="inline-flex items-center gap-1 px-3 py-2 text-sm text-slate-600">
                <X className="w-4 h-4" /> Chiudi
              </button>
              <button onClick={() => window.print()} className="inline-flex items-center gap-2 bg-slate-900 text-white px-4 py-2 rounded-lg text-sm font-medium">
                <Printer className="w-4 h-4" /> Stampa / Salva PDF
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
