import { useEffect, useState, type FormEvent } from 'react'
import { Plus, ClipboardCheck, Trash2, X } from 'lucide-react'
import { apiFetch, type AttendanceEntry, type CalendarEvent, type Group } from '../lib/api'

export function CalendarPage() {
  const [events, setEvents] = useState<CalendarEvent[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [title, setTitle] = useState('')
  const [location, setLocation] = useState('')
  const [startsAt, setStartsAt] = useState(new Date().toISOString().slice(0, 16))
  const [groupId, setGroupId] = useState('')

  const [attEvent, setAttEvent] = useState<CalendarEvent | null>(null)
  const [entries, setEntries] = useState<AttendanceEntry[]>([])

  function load() {
    apiFetch<CalendarEvent[]>('/api/events').then(setEvents).catch(() => {})
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
  }
  useEffect(load, [])

  async function create(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/events', {
      method: 'POST',
      body: JSON.stringify({ title, location, starts_at: startsAt, group_id: groupId }),
    })
    setTitle('')
    setLocation('')
    load()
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

  return (
    <div className="space-y-6 max-w-4xl">
      <div>
        <h2 className="text-2xl font-bold text-slate-900">Calendario e Presenze</h2>
        <p className="text-sm text-slate-500">Allenamenti, partite, lezioni e registro presenze</p>
      </div>

      <form onSubmit={create} className="bg-white p-5 rounded-xl border border-slate-200 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
        <input
          required
          placeholder="Titolo (es. Allenamento) *"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
        />
        <input
          placeholder="Sede / Palestra"
          value={location}
          onChange={(e) => setLocation(e.target.value)}
          className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
        />
        <input
          type="datetime-local"
          required
          value={startsAt}
          onChange={(e) => setStartsAt(e.target.value)}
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
        <button className="inline-flex items-center justify-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
          <Plus className="w-4 h-4" /> Crea
        </button>
      </form>

      <div className="space-y-3">
        {events.length === 0 ? (
          <div className="bg-white p-8 rounded-xl border border-slate-200 text-center text-sm text-slate-500">
            Nessun evento in calendario.
          </div>
        ) : (
          events.map((ev) => (
            <div key={ev.id} className="bg-white p-4 rounded-xl border border-slate-200 flex flex-wrap items-center justify-between gap-4">
              <div>
                <div className="font-semibold text-slate-900">{ev.title}</div>
                <div className="text-xs text-slate-500">
                  {ev.starts_at.replace('T', ' ').slice(0, 16)}
                  {ev.location && ` · ${ev.location}`}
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

      {attEvent && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50">
          <div className="bg-white rounded-2xl max-w-md w-full p-6 space-y-4 max-h-[85vh] overflow-y-auto">
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-lg">Presenze · {attEvent.title}</h3>
              <button onClick={() => setAttEvent(null)}>
                <X className="w-5 h-5 text-slate-400" />
              </button>
            </div>
            {entries.length === 0 ? (
              <p className="text-sm text-slate-500">Nessun atleta in questo gruppo.</p>
            ) : (
              <div className="divide-y divide-slate-100">
                {entries.map((entry, idx) => (
                  <div key={entry.athlete_id} className="py-2.5 flex items-center justify-between gap-2">
                    <span className="text-sm font-medium text-slate-800">{entry.athlete_name}</span>
                    <div className="flex gap-1">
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
                ))}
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
