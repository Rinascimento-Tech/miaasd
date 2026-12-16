import { useEffect, useState, type FormEvent } from 'react'
import { Megaphone, BookOpen, HeartHandshake, Gavel, Coins, Copy, Check, Download, Trash2, Printer } from 'lucide-react'
import { apiFetch, calculateStripeFee, formatDateIT, formatEuro, type Athlete, type Group, type StaffMember } from '../lib/api'

interface Announcement {
  id: string
  group_name: string
  title: string
  body: string
  created_by: string
  created_at: string
}

interface Socio {
  id: string
  member_number: number
  full_name: string
  tax_code: string
  member_type: string
  admitted_at: string
  resigned_at: string
  fee_paid: boolean
}

interface Volunteer {
  id: string
  full_name: string
  tax_code: string
  role_desc: string
  started_at: string
}

interface Assembly {
  id: string
  kind: string
  title: string
  held_at: string
  location: string
  attendees_count: number
  quorum_met: boolean
  minutes_text: string
}

interface Comp {
  id: string
  staff_name: string
  kind: string
  period_label: string
  amount_cents: number
  paid_at: string
  signed: boolean
  annual_total_cents: number
  threshold_5k_alert: boolean
  threshold_15k_alert: boolean
}

export function GovernancePage() {
  const [subtab, setSubtab] = useState<'bacheca' | 'soci' | 'volontari' | 'assemblee' | 'compensi'>('bacheca')
  const [anns, setAnns] = useState<Announcement[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [athletes, setAthletes] = useState<Athlete[]>([])
  const [staff, setStaff] = useState<StaffMember[]>([])
  const [soci, setSoci] = useState<Socio[]>([])
  const [volunteers, setVolunteers] = useState<Volunteer[]>([])
  const [assemblies, setAssemblies] = useState<Assembly[]>([])
  const [comps, setComps] = useState<Comp[]>([])

  // Bacheca & Magic link
  const [annTitle, setAnnTitle] = useState('')
  const [annBody, setAnnBody] = useState('')
  const [annGroup, setAnnGroup] = useState('')
  const [portalAth, setPortalAth] = useState('')
  const [portalLink, setPortalLink] = useState('')
  const [copied, setCopied] = useState(false)

  // Libro Soci
  const [sName, setSName] = useState('')
  const [sCF, setSCF] = useState('')
  const [sType, setSType] = useState('ordinario')

  // Volunteer
  const [vName, setVName] = useState('')
  const [vRole, setVRole] = useState('')

  // Assembly
  const [aTitle, setATitle] = useState('')
  const [aKind, setAKind] = useState('ordinaria')
  const [aDate, setADate] = useState(new Date().toISOString().slice(0, 10))
  const [aLoc, setALoc] = useState('')
  const [aAgenda, setAAgenda] = useState('')
  const [printAssembly, setPrintAssembly] = useState<Assembly | null>(null)

  // Compensation (#17)
  const [cStaff, setCStaff] = useState('')
  const [cKind, setCKind] = useState('cococo')
  const [cPeriod, setCPeriod] = useState('')
  const [cEuro, setCEuro] = useState('')

  function load() {
    apiFetch<Announcement[]>('/api/announcements').then(setAnns).catch(() => {})
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
    apiFetch<Athlete[]>('/api/athletes').then(setAthletes).catch(() => {})
    apiFetch<StaffMember[]>('/api/staff').then(setStaff).catch(() => {})
    apiFetch<Socio[]>('/api/governance/libro-soci').then(setSoci).catch(() => {})
    apiFetch<Volunteer[]>('/api/governance/volunteers').then(setVolunteers).catch(() => {})
    apiFetch<Assembly[]>('/api/governance/assemblies').then(setAssemblies).catch(() => {})
    apiFetch<Comp[]>('/api/compensations').then(setComps).catch(() => {})
  }
  useEffect(load, [])

  async function publishAnn(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/announcements', { method: 'POST', body: JSON.stringify({ title: annTitle, body: annBody, group_id: annGroup }) })
    setAnnTitle('')
    setAnnBody('')
    load()
  }

  async function genPortalLink(e: FormEvent) {
    e.preventDefault()
    if (!portalAth) return
    const res = await apiFetch<{ portal_url: string }>('/api/portal/magic-link', { method: 'POST', body: JSON.stringify({ athlete_id: portalAth }) })
    setPortalLink(`${window.location.origin}${res.portal_url}`)
  }

  async function addSocio(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/governance/libro-soci', { method: 'POST', body: JSON.stringify({ full_name: sName, tax_code: sCF, member_type: sType, fee_paid: true }) })
    setSName('')
    setSCF('')
    load()
  }

  async function addVolunteer(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/governance/volunteers', { method: 'POST', body: JSON.stringify({ full_name: vName, role_desc: vRole }) })
    setVName('')
    setVRole('')
    load()
  }

  async function addAssembly(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/governance/assemblies', { method: 'POST', body: JSON.stringify({ title: aTitle, kind: aKind, held_at: aDate, location: aLoc, agenda: aAgenda, quorum_met: true }) })
    setATitle('')
    setAAgenda('')
    load()
  }

  async function addComp(e: FormEvent) {
    e.preventDefault()
    const cents = Math.round(parseFloat(cEuro.replace(',', '.')) * 100)
    await apiFetch('/api/compensations', { method: 'POST', body: JSON.stringify({ staff_id: cStaff, kind: cKind, period_label: cPeriod, amount_cents: cents }) })
    setCPeriod('')
    setCEuro('')
    load()
  }

  return (
    <div className="space-y-6 max-w-5xl">
      <div className="no-print">
        <h2 className="text-2xl font-bold text-slate-900">Bacheca, Governance ASD & Compensi</h2>
        <p className="text-sm text-slate-500">
          Portale PWA soci/genitori, bacheca annunci, Libro Soci, Registro Volontari, Assemblee/Verbali e Compensi Co.Co.Co.
        </p>
      </div>

      <div className="flex flex-wrap gap-2 border-b border-slate-200 pb-2 no-print">
        {[
          ['bacheca', 'Bacheca & Portale PWA', Megaphone],
          ['soci', 'Libro Soci', BookOpen],
          ['volontari', 'Registro Volontari', HeartHandshake],
          ['assemblee', 'Assemblee & Verbali', Gavel],
          ['compensi', 'Compensi Co.Co.Co.', Coins],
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

      {/* #15 Bacheca & Magic Link */}
      {subtab === 'bacheca' && (
        <div className="space-y-6 no-print">
          <form onSubmit={genPortalLink} className="bg-white p-5 rounded-xl border border-slate-200 space-y-3">
            <h3 className="font-semibold text-slate-900 text-sm">Genera link accesso Portale Soci / Genitori (PWA)</h3>
            <div className="flex flex-wrap gap-2">
              <select
                required
                value={portalAth}
                onChange={(e) => setPortalAth(e.target.value)}
                className="flex-1 rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Seleziona atleta...</option>
                {athletes.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.last_name} {a.first_name}
                  </option>
                ))}
              </select>
              <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Genera magic link</button>
            </div>
            {portalLink && (
              <div className="flex items-center justify-between gap-2 bg-emerald-50 border border-emerald-200 rounded-lg px-3 py-2 text-xs">
                <a href={portalLink} target="_blank" rel="noreferrer" className="font-mono text-emerald-800 truncate underline">
                  {portalLink}
                </a>
                <button
                  type="button"
                  onClick={() => {
                    navigator.clipboard.writeText(portalLink)
                    setCopied(true)
                    setTimeout(() => setCopied(false), 2000)
                  }}
                  className="inline-flex items-center gap-1 bg-white px-2 py-1 rounded border border-emerald-300"
                >
                  {copied ? <Check className="w-3.5 h-3.5 text-emerald-600" /> : <Copy className="w-3.5 h-3.5" />} Copia
                </button>
              </div>
            )}
          </form>

          <form onSubmit={publishAnn} className="bg-white p-5 rounded-xl border border-slate-200 space-y-3">
            <h3 className="font-semibold text-slate-900 text-sm">Pubblica avviso in Bacheca</h3>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <input
                required
                placeholder="Titolo avviso *"
                value={annTitle}
                onChange={(e) => setAnnTitle(e.target.value)}
                className="sm:col-span-2 rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <select
                value={annGroup}
                onChange={(e) => setAnnGroup(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Tutti i soci</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    Solo {g.name}
                  </option>
                ))}
              </select>
            </div>
            <textarea
              required
              rows={3}
              placeholder="Testo comunicazione..."
              value={annBody}
              onChange={(e) => setAnnBody(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <button className="bg-slate-900 text-white px-4 py-2 rounded-lg text-sm font-medium">Pubblica in Bacheca</button>
          </form>

          <div className="space-y-3">
            {anns.map((a) => (
              <div key={a.id} className="bg-white p-4 rounded-xl border border-slate-200 flex justify-between gap-3">
                <div>
                  <div className="font-semibold text-slate-900">{a.title}</div>
                  <div className="text-xs text-slate-500">
                    {formatDateIT(a.created_at)} · {a.group_name || 'Tutti i soci'} · {a.created_by}
                  </div>
                  <p className="text-sm text-slate-700 mt-2 whitespace-pre-wrap">{a.body}</p>
                </div>
                <button onClick={() => apiFetch(`/api/announcements/${a.id}`, { method: 'DELETE' }).then(load)} className="text-slate-400 hover:text-red-600 p-1 self-start">
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* #16 Libro Soci */}
      {subtab === 'soci' && (
        <div className="space-y-4 no-print">
          <div className="flex justify-end gap-2">
            <a href="/api/governance/libro-soci/export?format=xlsx" className="inline-flex items-center gap-1 bg-slate-900 text-white px-3 py-1.5 rounded-lg text-xs font-medium">
              <Download className="w-3.5 h-3.5" /> Esporta Libro Soci (.xlsx)
            </a>
          </div>
          <form onSubmit={addSocio} className="bg-white p-5 rounded-xl border border-slate-200 grid grid-cols-1 sm:grid-cols-4 gap-3">
            <input required placeholder="Nome e cognome socio *" value={sName} onChange={(e) => setSName(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm" />
            <input placeholder="Codice Fiscale" value={sCF} onChange={(e) => setSCF(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase" />
            <select value={sType} onChange={(e) => setSType(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm">
              <option value="ordinario">Socio Ordinario</option>
              <option value="fondatore">Socio Fondatore</option>
              <option value="sostenitore">Socio Sostenitore</option>
            </select>
            <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Iscrivi al Libro Soci</button>
          </form>
          <div className="bg-white rounded-xl border border-slate-200 overflow-x-auto">
            <table className="w-full text-sm text-left">
              <thead className="bg-slate-50 border-b border-slate-200 text-slate-600">
                <tr>
                  <th className="px-4 py-2.5">Tessera</th>
                  <th className="px-4 py-2.5">Socio</th>
                  <th className="px-4 py-2.5">Categoria</th>
                  <th className="px-4 py-2.5">Ammissione</th>
                  <th className="px-4 py-2.5">Dimissione</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {soci.map((s) => (
                  <tr key={s.id}>
                    <td className="px-4 py-2.5 font-mono">#{s.member_number}</td>
                    <td className="px-4 py-2.5 font-medium">{s.full_name} {s.tax_code && <span className="text-xs text-slate-400">({s.tax_code})</span>}</td>
                    <td className="px-4 py-2.5 capitalize">{s.member_type}</td>
                    <td className="px-4 py-2.5">{formatDateIT(s.admitted_at)}</td>
                    <td className="px-4 py-2.5">{s.resigned_at ? formatDateIT(s.resigned_at) : 'Attivo'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* #16 Registro Volontari */}
      {subtab === 'volontari' && (
        <div className="space-y-4 no-print">
          <form onSubmit={addVolunteer} className="bg-white p-5 rounded-xl border border-slate-200 grid grid-cols-1 sm:grid-cols-3 gap-3">
            <input required placeholder="Nome e cognome volontario *" value={vName} onChange={(e) => setVName(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm" />
            <input placeholder="Mansione / attività svolta" value={vRole} onChange={(e) => setVRole(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm" />
            <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Aggiungi al Registro</button>
          </form>
          <div className="space-y-2">
            {volunteers.map((v) => (
              <div key={v.id} className="bg-white p-4 rounded-xl border border-slate-200 flex justify-between items-center text-sm">
                <div>
                  <span className="font-semibold">{v.full_name}</span> · {v.role_desc || 'Volontario'} · Dal {formatDateIT(v.started_at)}
                </div>
                <button onClick={() => apiFetch(`/api/governance/volunteers/${v.id}`, { method: 'DELETE' }).then(load)} className="text-slate-400 hover:text-red-600">
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* #16 Assemblee & Verbali */}
      {subtab === 'assemblee' && (
        <div className="space-y-4 no-print">
          <form onSubmit={addAssembly} className="bg-white p-5 rounded-xl border border-slate-200 space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
              <input required placeholder="Titolo assemblea *" value={aTitle} onChange={(e) => setATitle(e.target.value)} className="sm:col-span-2 rounded-lg border border-slate-300 px-3 py-2 text-sm" />
              <select value={aKind} onChange={(e) => setAKind(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm">
                <option value="ordinaria">Ordinaria</option>
                <option value="straordinaria">Straordinaria</option>
              </select>
              <input type="date" value={aDate} onChange={(e) => setADate(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm" />
            </div>
            <input placeholder="Luogo" value={aLoc} onChange={(e) => setALoc(e.target.value)} className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm" />
            <textarea rows={2} placeholder="Ordine del giorno" value={aAgenda} onChange={(e) => setAAgenda(e.target.value)} className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm" />
            <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Crea assemblea e verbale</button>
          </form>
          <div className="space-y-2">
            {assemblies.map((a) => (
              <div key={a.id} className="bg-white p-4 rounded-xl border border-slate-200 flex justify-between items-center">
                <div>
                  <div className="font-semibold text-slate-900">{a.title} ({a.kind})</div>
                  <div className="text-xs text-slate-500">{formatDateIT(a.held_at)} · {a.location}</div>
                </div>
                <button onClick={() => setPrintAssembly(a)} className="inline-flex items-center gap-1 bg-slate-100 hover:bg-slate-200 px-3 py-1.5 rounded-lg text-xs font-medium">
                  <Printer className="w-3.5 h-3.5" /> Verbale PDF
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* #17 Compensi Co.Co.Co. */}
      {subtab === 'compensi' && (
        <div className="space-y-4 no-print">
          <form onSubmit={addComp} className="bg-white p-5 rounded-xl border border-slate-200 grid grid-cols-1 sm:grid-cols-5 gap-3">
            <select required value={cStaff} onChange={(e) => setCStaff(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm">
              <option value="">Collaboratore *</option>
              {staff.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.last_name} {s.first_name}
                </option>
              ))}
            </select>
            <select value={cKind} onChange={(e) => setCKind(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm">
              <option value="cococo">Co.Co.Co. sportivo</option>
              <option value="reimbursement">Rimborso spese documentato</option>
            </select>
            <input placeholder="Periodo (es. Dic 2026)" value={cPeriod} onChange={(e) => setCPeriod(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm" />
            <input required type="number" step="0.01" placeholder="Importo (€) *" value={cEuro} onChange={(e) => setCEuro(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 text-sm" />
            <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Registra</button>
          </form>
          <div className="bg-white rounded-xl border border-slate-200 overflow-x-auto">
            <table className="w-full text-sm text-left">
              <thead className="bg-slate-50 border-b border-slate-200 text-slate-600">
                <tr>
                  <th className="px-4 py-2.5">Collaboratore</th>
                  <th className="px-4 py-2.5">Tipo / Periodo</th>
                  <th className="px-4 py-2.5">Importo</th>
                  <th className="px-4 py-2.5">Cumulativo annuo (Soglie 5k/15k)</th>
                  <th className="px-4 py-2.5 text-right">Firma</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {comps.map((c) => (
                  <tr key={c.id}>
                    <td className="px-4 py-2.5 font-medium">{c.staff_name}</td>
                    <td className="px-4 py-2.5 text-xs">{c.kind === 'cococo' ? 'Co.Co.Co.' : 'Rimborso'} · {c.period_label}</td>
                    <td className="px-4 py-2.5 font-semibold">{formatEuro(c.amount_cents)}</td>
                    <td className="px-4 py-2.5 text-xs">
                      {formatEuro(c.annual_total_cents)}
                      {c.threshold_15k_alert && <span className="ml-2 px-1.5 py-0.5 rounded bg-red-100 text-red-700 font-semibold">&gt; 15.000 €</span>}
                      {!c.threshold_15k_alert && c.threshold_5k_alert && <span className="ml-2 px-1.5 py-0.5 rounded bg-amber-100 text-amber-800 font-semibold">&gt; 5.000 €</span>}
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      <button
                        onClick={() => apiFetch(`/api/compensations/${c.id}/toggle-signed`, { method: 'POST' }).then(load)}
                        className={`px-2 py-0.5 rounded text-xs font-medium ${c.signed ? 'bg-emerald-100 text-emerald-800' : 'bg-slate-100 text-slate-600'}`}
                      >
                        {c.signed ? 'Firmato' : 'Da firmare'}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {printAssembly && (
        <div className="fixed inset-0 bg-black/50 flex items-center justify-center p-4 z-50">
          <div className="bg-white rounded-2xl max-w-2xl w-full p-8 space-y-4">
            <h3 className="text-lg font-bold">{printAssembly.title}</h3>
            <pre className="whitespace-pre-wrap font-sans text-sm text-slate-800">{printAssembly.minutes_text}</pre>
            <div className="flex justify-end gap-2 no-print">
              <button onClick={() => setPrintAssembly(null)} className="px-3 py-2 text-sm text-slate-600">Chiudi</button>
              <button onClick={() => window.print()} className="bg-slate-900 text-white px-4 py-2 rounded-lg text-sm font-medium">Stampa / PDF</button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

export function MemberPortalPage({ token }: { token: string }) {
  const [data, setData] = useState<any>(null)
  const [error, setError] = useState('')
  const [rsvpError, setRsvpError] = useState('')
  const [copiedIcal, setCopiedIcal] = useState(false)
  const [payingOrderId, setPayingOrderId] = useState('')
  const [payError, setPayError] = useState('')

  const paymentReturn = new URLSearchParams(window.location.search).get('payment')

  function load() {
    apiFetch(`/api/public/portal/${token}`)
      .then(setData)
      .catch((e) => setError(e.message || 'Link non valido'))
  }
  useEffect(load, [token])

  async function rsvp(eventId: string, status: string) {
    setRsvpError('')
    try {
      await apiFetch(`/api/public/portal/${token}/rsvp`, {
        method: 'POST',
        body: JSON.stringify({ event_id: eventId, status }),
      })
      load()
    } catch (e: any) {
      setRsvpError(e.message || 'Impossibile salvare la conferma RSVP')
    }
  }

  async function payOrderWithStripe(orderId: string) {
    setPayError('')
    setPayingOrderId(orderId)
    try {
      const res = await apiFetch<{ checkout_url: string }>(`/api/public/portal/${token}/checkout`, {
        method: 'POST',
        body: JSON.stringify({ order_id: orderId }),
      })
      window.location.href = res.checkout_url
    } catch (e: any) {
      setPayError(e.message || 'Impossibile avviare il pagamento online')
      setPayingOrderId('')
    }
  }

  if (error) return <div className="min-h-screen flex items-center justify-center p-6 text-sm text-red-600">{error}</div>
  if (!data) return <div className="min-h-screen flex items-center justify-center p-6 text-sm text-slate-500">Caricamento portale...</div>

  return (
    <div className="min-h-screen bg-slate-50 py-6 px-4">
      <div className="max-w-lg mx-auto space-y-4">
        <div className="bg-white rounded-2xl border border-slate-200 p-5" style={{ borderTop: `4px solid ${data.brand_color || '#059669'}` }}>
          <div className="text-xs font-semibold uppercase text-emerald-700">{data.club_name}</div>
          <h1 className="text-xl font-bold text-slate-900">{data.athlete_name}</h1>
          <div className="text-xs text-slate-500 mt-1">
            Visita medica: <strong>{data.medical_status}</strong> {data.medical_expires_at && `(scad. ${formatDateIT(data.medical_expires_at)})`}
          </div>
          <div className="mt-3 p-2.5 bg-slate-50 rounded-lg border border-slate-200">
            <div className="text-[11px] text-slate-500 uppercase font-semibold">Codice QR Check-in</div>
            <div className="text-xs font-mono text-slate-800 break-all">{data.qr_token}</div>
          </div>
        </div>

        {((data.credits_balance ?? 0) > 0 || (Array.isArray(data.packages) && data.packages.length > 0)) && (
          <div className="bg-white rounded-2xl border border-slate-200 p-5 space-y-2">
            <div className="flex items-center justify-between">
              <h2 className="font-semibold text-slate-900 text-sm">Carnet & Crediti</h2>
              <span className="px-2.5 py-0.5 rounded-full text-xs font-semibold bg-emerald-50 text-emerald-800">
                {data.credits_balance ?? 0} crediti disponibili
              </span>
            </div>
            {Array.isArray(data.packages) && data.packages.length > 0 && (
              <div className="divide-y divide-slate-100 text-xs">
                {data.packages.map((pk: any) => (
                  <div key={pk.id} className="py-1.5 flex items-center justify-between gap-2">
                    <div>
                      <div className="font-medium text-slate-800">{pk.package_name}</div>
                      {pk.expires_at && <div className="text-[11px] text-slate-500">Scade il {formatDateIT(pk.expires_at)}</div>}
                    </div>
                    <span className={`font-semibold ${pk.status === 'active' ? 'text-emerald-700' : 'text-slate-400'}`}>
                      {pk.package_kind === 'entries' ? `${pk.remaining_entries} ingressi` : pk.status}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        <div className="bg-white rounded-2xl border border-slate-200 p-5 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="font-semibold text-slate-900 text-sm">Prossimi allenamenti & RSVP</h2>
            {data.ical_url && (
              <div className="flex items-center gap-1.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => {
                    navigator.clipboard.writeText(`${window.location.origin}${data.ical_url}`)
                    setCopiedIcal(true)
                    setTimeout(() => setCopiedIcal(false), 2000)
                  }}
                  className="px-2 py-1 rounded bg-slate-100 hover:bg-slate-200 text-slate-700 font-medium"
                >
                  {copiedIcal ? 'Link iCal copiato!' : 'Copia iCal'}
                </button>
                <a
                  href={`https://calendar.google.com/calendar/r?cid=${encodeURIComponent(
                    `${window.location.origin}${data.ical_url}`.replace(/^https?:\/\//i, 'webcal://')
                  )}`}
                  target="_blank"
                  rel="noreferrer"
                  className="px-2 py-1 rounded bg-emerald-50 hover:bg-emerald-100 text-emerald-800 font-medium"
                >
                  Google Calendar
                </a>
                <a href={data.ical_url} className="px-2 py-1 rounded bg-slate-900 text-white font-medium">
                  .ics
                </a>
              </div>
            )}
          </div>
          {rsvpError && (
            <div className="text-xs bg-red-50 border border-red-200 text-red-700 rounded-lg px-3 py-2">{rsvpError}</div>
          )}
          {data.events.length === 0 ? (
            <p className="text-xs text-slate-500">Nessun evento in programma.</p>
          ) : (
            data.events.map((ev: any) => {
              const allowed = ev.rsvp_allowed !== false
              return (
                <div key={ev.id} className="flex items-center justify-between gap-2 border-b border-slate-100 pb-2 text-xs">
                  <div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-medium text-slate-900">{ev.title}</span>
                      {(ev.credit_cost ?? 0) > 0 && (
                        <span className="px-1.5 py-0.5 rounded bg-amber-50 text-amber-800 text-[10px] font-semibold">
                          {ev.credit_cost} cr.
                        </span>
                      )}
                    </div>
                    <div className="text-slate-500">
                      {ev.starts_at.replace('T', ' ').slice(0, 16)}
                      {ev.location && ` · ${ev.location}`}
                    </div>
                    {!allowed && ev.rsvp_status_message && (
                      <div className="text-[11px] text-amber-700 mt-0.5">{ev.rsvp_status_message}</div>
                    )}
                  </div>
                  <div className="flex gap-1 shrink-0">
                    {(['present', 'absent'] as const).map((st) => (
                      <button
                        key={st}
                        disabled={!allowed}
                        onClick={() => rsvp(ev.id, st)}
                        className={`px-2 py-1 rounded font-medium disabled:opacity-40 disabled:cursor-not-allowed ${
                          ev.rsvp === st ? (st === 'present' ? 'bg-emerald-600 text-white' : 'bg-red-600 text-white') : 'bg-slate-100 text-slate-600'
                        }`}
                      >
                        {st === 'present' ? 'Ci sono' : 'Assente'}
                      </button>
                    ))}
                  </div>
                </div>
              )
            })
          )}
        </div>

        <div className="bg-white rounded-2xl border border-slate-200 p-5 space-y-2.5">
          <h2 className="font-semibold text-slate-900 text-sm">Quote & Pagamenti</h2>
          {paymentReturn === 'success' && (
            <div className="text-xs bg-emerald-50 border border-emerald-200 text-emerald-800 rounded-lg px-3 py-2">
              Pagamento completato! Ricevuta e stato quota si aggiornano automaticamente.
            </div>
          )}
          {paymentReturn === 'cancel' && (
            <div className="text-xs bg-amber-50 border border-amber-200 text-amber-800 rounded-lg px-3 py-2">
              Pagamento annullato. Puoi riprovare quando preferisci.
            </div>
          )}
          {payError && (
            <div className="text-xs bg-red-50 border border-red-200 text-red-700 rounded-lg px-3 py-2">{payError}</div>
          )}
          {data.orders.length === 0 ? (
            <p className="text-xs text-slate-500">Nessuna quota registrata.</p>
          ) : (
            data.orders.map((o: any) => {
              const remaining = typeof o.remaining_cents === 'number' ? o.remaining_cents : Math.max(0, o.amount_cents - o.paid_cents)
              const feeCalc = calculateStripeFee(remaining, data.fee_mode || 'club_absorbs', data.fee_percent_bps || 0, data.fee_fixed_cents || 0)
              return (
                <div key={o.id} className="border-b border-slate-100 pb-2.5 last:border-0 last:pb-0 space-y-1.5">
                  <div className="flex items-center justify-between gap-2 text-xs">
                    <div>
                      <div className="font-medium text-slate-900">{o.title}</div>
                      {o.due_date && <div className="text-[11px] text-slate-500">Scadenza {formatDateIT(o.due_date)}</div>}
                    </div>
                    <div className="text-right">
                      <div className="font-semibold text-slate-900">
                        {formatEuro(o.paid_cents)} / {formatEuro(o.amount_cents)}
                      </div>
                      <div className={`text-[11px] font-medium ${remaining === 0 ? 'text-emerald-700' : 'text-amber-700'}`}>
                        {remaining === 0 ? 'Saldato' : `Residuo ${formatEuro(remaining)}`}
                      </div>
                    </div>
                  </div>
                  {data.stripe_enabled && remaining > 0 && (
                    <div className="flex items-center justify-between gap-2 pt-0.5">
                      <span className="text-[11px] text-slate-500">
                        {feeCalc.feeCents > 0
                          ? `Totale con comm. Stripe: ${formatEuro(feeCalc.totalCents)}`
                          : 'Pagamento diretto Stripe (0% MiaASD)'}
                      </span>
                      <button
                        type="button"
                        disabled={payingOrderId === o.id}
                        onClick={() => payOrderWithStripe(o.id)}
                        className="bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white px-3 py-1.5 rounded-lg text-xs font-medium"
                      >
                        {payingOrderId === o.id ? 'Apertura Stripe...' : `Paga ${formatEuro(feeCalc.totalCents)}`}
                      </button>
                    </div>
                  )}
                  {Array.isArray(o.receipts) && o.receipts.length > 0 && (
                    <div className="flex flex-wrap gap-1.5 pt-0.5">
                      {o.receipts.map((rc: any) => (
                        <span key={rc.id} className="text-[11px] bg-slate-100 text-slate-700 px-2 py-0.5 rounded">
                          Ric. {rc.receipt_number} ({formatEuro(rc.amount_cents)})
                        </span>
                      ))}
                    </div>
                  )}
                </div>
              )
            })
          )}
        </div>

        {data.announcements.length > 0 && (
          <div className="bg-white rounded-2xl border border-slate-200 p-5 space-y-2">
            <h2 className="font-semibold text-slate-900 text-sm">Bacheca Società</h2>
            {data.announcements.map((a: any) => (
              <div key={a.id} className="border-b border-slate-100 pb-2">
                <div className="font-medium text-xs text-slate-900">{a.title}</div>
                <div className="text-xs text-slate-600 whitespace-pre-wrap">{a.body}</div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
