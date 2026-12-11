import { useEffect, useState, type FormEvent } from 'react'
import { Plus, Trash2, Users } from 'lucide-react'
import { apiFetch, type Group } from '../lib/api'

export function GroupsPage() {
  const [groups, setGroups] = useState<Group[]>([])
  const [name, setName] = useState('')
  const [sport, setSport] = useState('')
  const [coachName, setCoachName] = useState('')
  const [scheduleNote, setScheduleNote] = useState('')

  function load() {
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
  }
  useEffect(load, [])

  async function create(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/groups', {
      method: 'POST',
      body: JSON.stringify({ name, sport, coach_name: coachName, schedule_note: scheduleNote }),
    })
    setName('')
    setSport('')
    setCoachName('')
    setScheduleNote('')
    load()
  }

  async function remove(id: string) {
    if (!confirm('Eliminare questo gruppo?')) return
    await apiFetch(`/api/groups/${id}`, { method: 'DELETE' })
    load()
  }

  return (
    <div className="space-y-6 max-w-4xl">
      <div>
        <h2 className="text-2xl font-bold text-slate-900">Gruppi e Squadre</h2>
        <p className="text-sm text-slate-500">Corsi, categorie e squadre della stagione attiva</p>
      </div>

      <form onSubmit={create} className="bg-white p-5 rounded-xl border border-slate-200 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
        <input
          required
          placeholder="Nome gruppo *"
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
        />
        <input
          placeholder="Sport / Disciplina"
          value={sport}
          onChange={(e) => setSport(e.target.value)}
          className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
        />
        <input
          placeholder="Allenatore / Istruttore"
          value={coachName}
          onChange={(e) => setCoachName(e.target.value)}
          className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
        />
        <input
          placeholder="Orari (es. Lun/Mer 18:00)"
          value={scheduleNote}
          onChange={(e) => setScheduleNote(e.target.value)}
          className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
        />
        <button className="inline-flex items-center justify-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
          <Plus className="w-4 h-4" /> Aggiungi
        </button>
      </form>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        {groups.map((g) => (
          <div key={g.id} className="bg-white p-5 rounded-xl border border-slate-200 flex items-start justify-between">
            <div>
              <div className="font-semibold text-slate-900">{g.name}</div>
              <div className="text-xs text-slate-500 mt-0.5">
                {[g.sport, g.coach_name, g.schedule_note].filter(Boolean).join(' · ') || 'Nessun dettaglio'}
              </div>
              <div className="inline-flex items-center gap-1 text-xs font-medium text-emerald-700 bg-emerald-50 px-2 py-0.5 rounded-full mt-3">
                <Users className="w-3.5 h-3.5" /> {g.members_count} atleti
              </div>
            </div>
            <button onClick={() => remove(g.id)} className="text-slate-400 hover:text-red-600 p-1">
              <Trash2 className="w-4 h-4" />
            </button>
          </div>
        ))}
      </div>
    </div>
  )
}
