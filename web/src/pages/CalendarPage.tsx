import { useEffect, useState, type FormEvent } from 'react'
import { Plus, ClipboardCheck, Trash2, X, MapPin, BarChart3, QrCode, Download, Calendar as CalIcon, MessageCircle } from 'lucide-react'
import { apiFetch, type AttendanceEntry, type CalendarEvent, type Group } from '../lib/api'
import {
  buildWaMeShareUrl,
  buildWaMeUrl,
  DEFAULT_WHATSAPP_TEMPLATES,
  fetchWhatsAppTemplates,
  renderWhatsAppTemplate,
  type WhatsAppTemplates,
} from '../lib/whatsapp'

interface VenueItem {
  id: string
  name: string
  space_name: string
  address: string
  capacity: number
}

interface AnalyticsRow {
  athlete_id: string
  athlete_name: string
  events_count: number
  present: number
  absent: number
  excused: number
  total_hours: number
  attendance_pct: number
}

interface QRResult {
  athlete_name: string
  status: 'green' | 'yellow' | 'red'
  medical_status: string
  medical_expires_at: string
  overdue_orders: number
  reasons: string[]
  attendance_recorded: boolean
}

const WEEKDAYS = [
  [1, 'Lun'],
  [2, 'Mar'],
  [3, 'Mer'],
  [4, 'Gio'],
  [5, 'Ven'],
  [6, 'Sab'],
  [0, 'Dom'],
] as const

export function CalendarPage() {
  const [subtab, setSubtab] = useState<'calendar' | 'venues' | 'analytics' | 'qr'>('calendar')
  const [viewMode, setViewMode] = useState<'agenda' | 'month' | 'week' | 'day'>('agenda')
  const [refDate, setRefDate] = useState(new Date().toISOString().slice(0, 10))
  const [events, setEvents] = useState<(CalendarEvent & { venue_name?: string })[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [venues, setVenues] = useState<VenueItem[]>([])

  // Event form
  const [title, setTitle] = useState('')
  const [venueId, setVenueId] = useState('')
  const [location, setLocation] = useState('')
  const [startsAt, setStartsAt] = useState(new Date().toISOString().slice(0, 16))
  const [endsAt, setEndsAt] = useState('')
  const [groupId, setGroupId] = useState('')
  const [repeatDays, setRepeatDays] = useState<number[]>([])
  const [repeatUntil, setRepeatUntil] = useState('')
  const [eventError, setEventError] = useState('')

  // Attendance modal
  const [attEvent, setAttEvent] = useState<CalendarEvent | null>(null)
  const [entries, setEntries] = useState<AttendanceEntry[]>([])
  const [waTpl, setWaTpl] = useState<WhatsAppTemplates>(DEFAULT_WHATSAPP_TEMPLATES)

  useEffect(() => {
    fetchWhatsAppTemplates().then(setWaTpl).catch(() => {})
  }, [])

  // Venue form
  const [vName, setVName] = useState('')
  const [vSpace, setVSpace] = useState('')
  const [vAddress, setVAddress] = useState('')

  // Analytics
  const [month, setMonth] = useState(new Date().toISOString().slice(0, 7))
  const [analytics, setAnalytics] = useState<AnalyticsRow[]>([])

  // QR Check-in
  const [qrToken, setQrToken] = useState('')
  const [qrEventId, setQrEventId] = useState('')
  const [qrResult, setQrResult] = useState<QRResult | null>(null)
  const [qrError, setQrError] = useState('')

  function load() {
    apiFetch<(CalendarEvent & { venue_name?: string })[]>('/api/events').then(setEvents).catch(() => {})
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
    apiFetch<VenueItem[]>('/api/venues').then(setVenues).catch(() => {})
    apiFetch<AnalyticsRow[]>(`/api/attendance/analytics?month=${month}`).then(setAnalytics).catch(() => {})
  }
  useEffect(load, [month])

  async function create(e: FormEvent) {
    e.preventDefault()
    setEventError('')
    try {
      await apiFetch('/api/events', {
        method: 'POST',
        body: JSON.stringify({
          title,
          venue_id: venueId,
          location,
          starts_at: startsAt,
          ends_at: endsAt,
          group_id: groupId,
          repeat_weekdays: repeatDays,
          repeat_until: repeatUntil,
        }),
      })
      setTitle('')
      setLocation('')
      setRepeatDays([])
      setRepeatUntil('')
      load()
    } catch (err) {
      setEventError(err instanceof Error ? err.message : 'Errore creazione evento')
    }
  }

  async function createVenue(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/venues', {
      method: 'POST',
      body: JSON.stringify({ name: vName, space_name: vSpace, address: vAddress }),
    })
    setVName('')
    setVSpace('')
    setVAddress('')
    load()
  }

  async function scanQR(e: FormEvent) {
    e.preventDefault()
    setQrError('')
    setQrResult(null)
    try {
      const res = await apiFetch<QRResult>('/api/checkin/scan', {
        method: 'POST',
        body: JSON.stringify({ token: qrToken, event_id: qrEventId }),
      })
      setQrResult(res)
      setQrToken('')
      load()
    } catch (err) {
      setQrError(err instanceof Error ? err.message : 'QR non valido')
    }
  }

  async function openAttendance(ev: CalendarEvent) {
    const data = await apiFetch<AttendanceEntry[]>(`/api/events/${ev.id}/attendance`)
    setEntries(data)
    setAttEvent(ev)
  }

  async function saveAttendance() {
    if (!attEvent) return
    await apiFetch(`/api/events/${attEvent.id}/attendance`, {
      method: 'PUT',
      body: JSON.stringify({ entries }),
    })
    setAttEvent(null)
    load()
  }

  async function remove(id: string) {
    if (!confirm('Eliminare questo evento?')) return
    await apiFetch(`/api/events/${id}`, { method: 'DELETE' })
    load()
  }

  // Filter events for Month / Week / Day views
  const filteredEvents = events.filter((ev) => {
    const d = ev.starts_at.slice(0, 10)
    if (viewMode === 'day') return d === refDate
    if (viewMode === 'month') return d.slice(0, 7) === refDate.slice(0, 7)
    if (viewMode === 'week') {
      const base = new Date(refDate + 'T00:00:00')
      const cur = new Date(d + 'T00:00:00')
      const diff = (cur.getTime() - base.getTime()) / (1000 * 3600 * 24)
      return diff >= -1 && diff <= 6
    }
    return true
  })

  return (
    <div className="space-y-6 max-w-5xl">
      <div>
        <h2 className="text-2xl font-bold text-slate-900">Calendario, Sedi, Presenze & QR Check-in</h2>
        <p className="text-sm text-slate-500">
          Viste Mese/Settimana/Giorno/Agenda, eventi ricorrenti, spazi con controllo conflitti, analytics e check-in QR
        </p>
      </div>

      <div className="flex flex-wrap gap-2 border-b border-slate-200 pb-2">
        {[
          ['calendar', 'Calendario & Eventi', CalIcon],
          ['venues', 'Sedi & Spazi', MapPin],
          ['analytics', 'Analisi Presenze', BarChart3],
          ['qr', 'Check-in QR', QrCode],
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

      {/* TAB 1: CALENDAR */}
      {subtab === 'calendar' && (
        <div className="space-y-5">
          <form onSubmit={create} className="bg-white p-5 rounded-xl border border-slate-200 space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
              <input
                required
                placeholder="Titolo (es. Allenamento) *"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <select
                value={venueId}
                onChange={(e) => setVenueId(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Sede / Spazio (opz.)</option>
                {venues.map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.name} {v.space_name && `— ${v.space_name}`}
                  </option>
                ))}
              </select>
              <input
                type="datetime-local"
                required
                value={startsAt}
                onChange={(e) => setStartsAt(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                type="datetime-local"
                value={endsAt}
                onChange={(e) => setEndsAt(e.target.value)}
                placeholder="Fine"
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <select
                value={groupId}
                onChange={(e) => setGroupId(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Tutti gli atleti</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
              <div className="flex flex-wrap items-center gap-1.5 text-xs">
                <span className="text-slate-500 font-medium">Ricorrenza:</span>
                {WEEKDAYS.map(([d, lbl]) => {
                  const active = repeatDays.includes(d)
                  return (
                    <button
                      type="button"
                      key={d}
                      onClick={() =>
                        setRepeatDays(active ? repeatDays.filter((x) => x !== d) : [...repeatDays, d])
                      }
                      className={`px-2 py-1 rounded border ${
                        active ? 'bg-emerald-50 border-emerald-500 text-emerald-800 font-medium' : 'border-slate-200 text-slate-600'
                      }`}
                    >
                      {lbl}
                    </button>
                  )
                })}
                {repeatDays.length > 0 && (
                  <input
                    type="date"
                    required
                    value={repeatUntil}
                    onChange={(e) => setRepeatUntil(e.target.value)}
                    title="Ripeti fino al"
                    className="rounded border border-slate-300 px-2 py-1 text-xs"
                  />
                )}
              </div>
              <button className="inline-flex items-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
                <Plus className="w-4 h-4" /> Crea evento
              </button>
            </div>
            {eventError && <div className="text-xs text-red-700 bg-red-50 px-3 py-2 rounded-lg">{eventError}</div>}
          </form>

          {/* View mode bar */}
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex gap-1 bg-white border border-slate-200 rounded-lg p-1 text-xs">
              {(['agenda', 'month', 'week', 'day'] as const).map((m) => (
                <button
                  key={m}
                  onClick={() => setViewMode(m)}
                  className={`px-3 py-1 rounded-md font-medium ${
                    viewMode === m ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
                  }`}
                >
                  {m === 'agenda' ? 'Agenda' : m === 'month' ? 'Mese' : m === 'week' ? 'Settimana' : 'Giorno'}
                </button>
              ))}
            </div>
            {viewMode !== 'agenda' && (
              <input
                type="date"
                value={refDate}
                onChange={(e) => setRefDate(e.target.value)}
                className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs"
              />
            )}
          </div>

          <div className="space-y-3">
            {filteredEvents.length === 0 ? (
              <div className="bg-white p-8 rounded-xl border border-slate-200 text-center text-sm text-slate-500">
                Nessun evento nel periodo selezionato.
              </div>
            ) : (
              filteredEvents.map((ev) => (
                <div
                  key={ev.id}
                  className="bg-white p-4 rounded-xl border border-slate-200 flex flex-wrap items-center justify-between gap-4"
                >
                  <div>
                    <div className="font-semibold text-slate-900">{ev.title}</div>
                    <div className="text-xs text-slate-500">
                      {ev.starts_at.replace('T', ' ').slice(0, 16)}
                      {ev.ends_at && ` – ${ev.ends_at.slice(11, 16)}`}
                      {(ev.venue_name || ev.location) && ` · ${ev.venue_name || ev.location}`}
                      {ev.group_name && ` · ${ev.group_name}`}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <button
                      onClick={() => openAttendance(ev)}
                      className="inline-flex items-center gap-1.5 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-3 py-1.5 rounded-lg text-xs font-medium"
                    >
                      <ClipboardCheck className="w-4 h-4" /> Presenze ({ev.present_count})
                    </button>
                    <button onClick={() => remove(ev.id)} className="text-slate-400 hover:text-red-600 p-1.5">
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {/* TAB 2: VENUES */}
      {subtab === 'venues' && (
        <div className="space-y-4">
          <form onSubmit={createVenue} className="bg-white p-5 rounded-xl border border-slate-200 grid grid-cols-1 sm:grid-cols-4 gap-3">
            <input
              required
              placeholder="Impianto / Palestra *"
              value={vName}
              onChange={(e) => setVName(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              placeholder="Spazio / Campo (es. Sala Tatami)"
              value={vSpace}
              onChange={(e) => setVSpace(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              placeholder="Indirizzo"
              value={vAddress}
              onChange={(e) => setVAddress(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Aggiungi spazio</button>
          </form>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            {venues.map((v) => (
              <div key={v.id} className="bg-white p-4 rounded-xl border border-slate-200 flex items-center justify-between">
                <div>
                  <div className="font-semibold text-slate-900">
                    {v.name} {v.space_name && `— ${v.space_name}`}
                  </div>
                  <div className="text-xs text-slate-500">{v.address || 'Indirizzo non indicato'}</div>
                </div>
                <button
                  onClick={() => apiFetch(`/api/venues/${v.id}`, { method: 'DELETE' }).then(load)}
                  className="text-slate-400 hover:text-red-600 p-1"
                >
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* TAB 3: ATTENDANCE ANALYTICS */}
      {subtab === 'analytics' && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3 bg-white p-4 rounded-xl border border-slate-200">
            <div className="flex items-center gap-2">
              <label className="text-sm font-medium text-slate-700">Mese:</label>
              <input
                type="month"
                value={month}
                onChange={(e) => setMonth(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>
            <div className="flex gap-2">
              <a
                href={`/api/attendance/analytics?month=${month}&format=xlsx`}
                className="inline-flex items-center gap-1 bg-slate-900 text-white px-3 py-1.5 rounded-lg text-xs font-medium"
              >
                <Download className="w-3.5 h-3.5" /> Excel (.xlsx)
              </a>
              <a
                href={`/api/attendance/analytics?month=${month}&format=csv`}
                className="inline-flex items-center gap-1 border border-slate-300 text-slate-700 px-3 py-1.5 rounded-lg text-xs font-medium"
              >
                CSV
              </a>
            </div>
          </div>

          <div className="bg-white rounded-xl border border-slate-200 overflow-x-auto">
            <table className="w-full text-sm text-left">
              <thead className="bg-slate-50 text-slate-600 border-b border-slate-200">
                <tr>
                  <th className="px-4 py-3 font-medium">Atleta</th>
                  <th className="px-4 py-3 font-medium">Eventi</th>
                  <th className="px-4 py-3 font-medium">Presente</th>
                  <th className="px-4 py-3 font-medium">Assente</th>
                  <th className="px-4 py-3 font-medium">Giust.</th>
                  <th className="px-4 py-3 font-medium">Ore</th>
                  <th className="px-4 py-3 font-medium">% Presenza</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {analytics.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="px-4 py-8 text-center text-slate-500">
                      Nessuna presenza registrata per {month}.
                    </td>
                  </tr>
                ) : (
                  analytics.map((r) => (
                    <tr key={r.athlete_id}>
                      <td className="px-4 py-3 font-medium text-slate-900">{r.athlete_name}</td>
                      <td className="px-4 py-3">{r.events_count}</td>
                      <td className="px-4 py-3 text-emerald-700 font-medium">{r.present}</td>
                      <td className="px-4 py-3 text-red-600">{r.absent}</td>
                      <td className="px-4 py-3 text-amber-600">{r.excused}</td>
                      <td className="px-4 py-3">{r.total_hours} h</td>
                      <td className="px-4 py-3 font-semibold">{r.attendance_pct}%</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* TAB 4: SMART QR CHECK-IN (#14) */}
      {subtab === 'qr' && (
        <div className="max-w-lg space-y-4">
          <form onSubmit={scanQR} className="bg-white p-6 rounded-xl border border-slate-200 space-y-4">
            <h3 className="font-semibold text-slate-900">Scanner Check-in QR</h3>
            <p className="text-xs text-slate-500">
              Scansiona con lettore QR o incolla il codice QR della tessera atleta per verificare visita medica e quote
              e registrare subito la presenza.
            </p>
            <select
              value={qrEventId}
              onChange={(e) => setQrEventId(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              <option value="">Solo verifica ingresso (senza evento)</option>
              {events.map((ev) => (
                <option key={ev.id} value={ev.id}>
                  {ev.title} · {ev.starts_at.replace('T', ' ').slice(0, 16)}
                </option>
              ))}
            </select>
            <input
              required
              autoFocus
              placeholder="Codice QR (miaasd:v1:...)"
              value={qrToken}
              onChange={(e) => setQrToken(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono"
            />
            <button className="w-full bg-emerald-600 hover:bg-emerald-700 text-white py-2.5 rounded-lg text-sm font-medium">
              Verifica e registra ingresso
            </button>
          </form>

          {qrError && <div className="bg-red-50 border border-red-200 text-red-700 p-4 rounded-xl text-sm">{qrError}</div>}

          {qrResult && (
            <div
              className={`p-6 rounded-xl border-2 space-y-2 ${
                qrResult.status === 'green'
                  ? 'bg-emerald-50 border-emerald-500 text-emerald-900'
                  : qrResult.status === 'yellow'
                  ? 'bg-amber-50 border-amber-500 text-amber-900'
                  : 'bg-red-50 border-red-500 text-red-900'
              }`}
            >
              <div className="text-lg font-bold">{qrResult.athlete_name}</div>
              <div className="text-sm font-semibold uppercase">
                {qrResult.status === 'green'
                  ? 'ACCESSO REGOLARE'
                  : qrResult.status === 'yellow'
                  ? 'ATTENZIONE'
                  : 'BLOCCATO — NON IDONEO'}
              </div>
              {qrResult.reasons.length > 0 && (
                <ul className="text-xs list-disc pl-4 space-y-0.5">
                  {qrResult.reasons.map((r, i) => (
                    <li key={i}>{r}</li>
                  ))}
                </ul>
              )}
              {qrResult.attendance_recorded && (
                <div className="text-xs font-medium pt-1">Presenza registrata sull'evento selezionato.</div>
              )}
            </div>
          )}
        </div>
      )}

      {/* Attendance Modal */}
      {attEvent && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50">
          <div className="bg-white rounded-2xl max-w-md w-full p-6 space-y-4 max-h-[85vh] overflow-y-auto">
            <div className="flex items-center justify-between gap-2">
              <h3 className="font-bold text-lg truncate">Presenze · {attEvent.title}</h3>
              <div className="flex items-center gap-1.5 shrink-0">
                <a
                  href={buildWaMeShareUrl(
                    renderWhatsAppTemplate(waTpl.convocation_body, {
                      athlete_name: 'squadra',
                      club_name: waTpl.club_name || 'la società',
                      event_title: attEvent.title,
                      event_date: attEvent.starts_at.replace('T', ' ').slice(0, 16),
                      event_location: attEvent.location || 'sede da definire',
                    })
                  )}
                  target="_blank"
                  rel="noreferrer"
                  title="Condividi convocazione su WhatsApp"
                  className="inline-flex items-center gap-1 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-2.5 py-1 rounded-lg text-xs font-medium"
                >
                  <MessageCircle className="w-3.5 h-3.5" /> Convoca
                </a>
                <button onClick={() => setAttEvent(null)}>
                  <X className="w-5 h-5 text-slate-400" />
                </button>
              </div>
            </div>
            {entries.length === 0 ? (
              <p className="text-sm text-slate-500">Nessun atleta in questo gruppo.</p>
            ) : (
              <div className="divide-y divide-slate-100">
                {entries.map((entry, idx) => {
                  const waConv = entry.athlete_phone
                    ? buildWaMeUrl(
                        entry.athlete_phone,
                        renderWhatsAppTemplate(waTpl.convocation_body, {
                          athlete_name: entry.athlete_name,
                          club_name: waTpl.club_name || 'la società',
                          event_title: attEvent.title,
                          event_date: attEvent.starts_at.replace('T', ' ').slice(0, 16),
                          event_location: attEvent.location || 'sede da definire',
                        }),
                        waTpl.default_country_code
                      )
                    : null
                  return (
                    <div key={entry.athlete_id} className="py-2.5 flex items-center justify-between gap-2">
                      <span className="text-sm font-medium text-slate-800 truncate">{entry.athlete_name}</span>
                      <div className="flex items-center gap-1 shrink-0">
                        {waConv && (
                          <a
                            href={waConv}
                            target="_blank"
                            rel="noreferrer"
                            title="Invia convocazione su WhatsApp"
                            className="p-1.5 rounded bg-emerald-50 hover:bg-emerald-100 text-emerald-700 mr-1"
                          >
                            <MessageCircle className="w-3.5 h-3.5" />
                          </a>
                        )}
                        {(['present', 'absent', 'excused'] as const).map((st) => (
                          <button
                            key={st}
                            type="button"
                            onClick={() => {
                              const next = [...entries]
                              next[idx] = { ...entry, status: entry.status === st ? '' : st }
                              setEntries(next)
                            }}
                            className={`px-2 py-1 rounded text-xs font-medium border ${
                              entry.status === st
                                ? st === 'present'
                                  ? 'bg-emerald-600 text-white border-emerald-600'
                                  : st === 'absent'
                                    ? 'bg-red-600 text-white border-red-600'
                                    : 'bg-amber-500 text-white border-amber-500'
                                : 'border-slate-200 text-slate-600'
                            }`}
                          >
                            {st === 'present' ? 'P' : st === 'absent' ? 'A' : 'G'}
                          </button>
                        ))}
                      </div>
                    </div>
                  )
                })}
              </div>
            )}
            <div className="flex justify-end gap-2 pt-2">
              <button onClick={() => setAttEvent(null)} className="px-3 py-2 text-sm text-slate-600">
                Chiudi
              </button>
              <button onClick={saveAttendance} className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">
                Salva presenze
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
