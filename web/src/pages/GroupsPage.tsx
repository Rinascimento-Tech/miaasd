import { useEffect, useState, type FormEvent } from 'react'
import { ChevronRight, Plus, Search, Trash2, X } from 'lucide-react'
import { apiFetch, type Group } from '../lib/api'

export function GroupsPage({
  seasonName,
  onOpenAthletes,
}: {
  seasonName?: string
  onOpenAthletes?: (groupId: string) => void
}) {
  const [groups, setGroups] = useState<Group[]>([])
  const [query, setQuery] = useState('')
  const [showNew, setShowNew] = useState(false)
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
    setShowNew(false)
    load()
  }

  async function remove(id: string) {
    if (!confirm('Eliminare questo gruppo?')) return
    await apiFetch(`/api/groups/${id}`, { method: 'DELETE' })
    load()
  }

  const filtered = groups.filter((g) => {
    const q = query.trim().toLowerCase()
    if (!q) return true
    return (
      g.name.toLowerCase().includes(q) ||
      (g.sport || '').toLowerCase().includes(q) ||
      (g.coach_name || '').toLowerCase().includes(q)
    )
  })

  return (
    <div className="space-y-4">
      {/* Header (Golee-style) */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-baseline gap-2.5">
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">Gruppi</h1>
          {seasonName && <span className="text-sm font-medium text-slate-400">{seasonName}</span>}
        </div>
        <button
          onClick={() => setShowNew(true)}
          className="inline-flex items-center gap-1.5 bg-emerald-600 hover:bg-emerald-700 text-white px-3.5 py-2 rounded-lg text-sm font-medium shadow-2xs transition"
        >
          <Plus className="w-4 h-4" /> Crea nuovo
        </button>
      </div>

      {/* Filter / Search bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="text-xs text-slate-500">
          Corsi, categorie e squadre della stagione attiva
        </div>
        <div className="relative w-60">
          <Search className="w-3.5 h-3.5 text-slate-400 absolute left-3 top-2.5" />
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Cerca gruppo..."
            className="w-full pl-8 pr-3 py-1.5 bg-white border border-slate-200 rounded-lg text-sm focus:outline-none focus:border-emerald-500"
          />
        </div>
      </div>

      {/* Clean Data Table */}
      <div className="bg-white rounded-2xl border border-slate-200/80 shadow-2xs overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/70 text-slate-500 border-b border-slate-200/80 text-xs">
              <tr>
                <th className="px-4 py-3 font-medium w-10">#</th>
                <th className="px-4 py-3 font-medium">Nome</th>
                <th className="px-4 py-3 font-medium">Disciplina</th>
                <th className="px-4 py-3 font-medium">Tecnico / Orari</th>
                <th className="px-4 py-3 font-medium text-right">Atleti</th>
                <th className="px-4 py-3 font-medium text-right">Azioni</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filtered.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-10 text-center text-slate-500 text-sm">
                    Nessun gruppo trovato. Crea il primo gruppo o squadra.
                  </td>
                </tr>
              ) : (
                filtered.map((g, idx) => (
                  <tr key={g.id} className="hover:bg-slate-50/80 transition">
                    <td className="px-4 py-3 text-xs text-slate-400">{idx + 1}</td>
                    <td className="px-4 py-3">
                      <button
                        type="button"
                        onClick={() => onOpenAthletes?.(g.id)}
                        className="font-semibold text-emerald-800 hover:underline text-left"
                      >
                        {g.name}
                      </button>
                    </td>
                    <td className="px-4 py-3 text-xs text-slate-600">{g.sport || '—'}</td>
                    <td className="px-4 py-3 text-xs text-slate-500">
                      {[g.coach_name, g.schedule_note].filter(Boolean).join(' · ') || '—'}
                    </td>
                    <td className="px-4 py-3 text-right font-semibold text-slate-800">{g.members_count}</td>
                    <td className="px-4 py-3 text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-2">
                        {onOpenAthletes && (
                          <button
                            type="button"
                            onClick={() => onOpenAthletes(g.id)}
                            className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-slate-200 bg-white hover:bg-slate-50 text-xs font-medium text-emerald-800 transition"
                          >
                            Vai a lista atleti <ChevronRight className="w-3.5 h-3.5" />
                          </button>
                        )}
                        <button
                          onClick={() => remove(g.id)}
                          title="Elimina gruppo"
                          className="p-1.5 rounded-lg text-slate-400 hover:text-rose-600 hover:bg-rose-50 transition"
                        >
                          <Trash2 className="w-4 h-4" />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <div className="px-4 py-2.5 border-t border-slate-100 bg-slate-50/40 text-xs text-slate-500">
          {filtered.length} {filtered.length === 1 ? 'gruppo totale' : 'gruppi totali'}
        </div>
      </div>

      {/* Create Group Modal */}
      {showNew && (
        <div
          onClick={() => setShowNew(false)}
          className="fixed inset-0 z-50 bg-slate-900/35 backdrop-blur-[1px] flex items-center justify-center p-4"
        >
          <form
            onClick={(e) => e.stopPropagation()}
            onSubmit={create}
            className="bg-white rounded-2xl max-w-md w-full p-6 space-y-4 shadow-xl border border-slate-200"
          >
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-base text-slate-900">Crea nuovo gruppo</h3>
              <button type="button" onClick={() => setShowNew(false)} className="text-slate-400 hover:text-slate-700">
                <X className="w-5 h-5" />
              </button>
            </div>
            <div className="space-y-3">
              <div>
                <label className="block text-xs font-medium text-slate-600 mb-1">Nome gruppo *</label>
                <input
                  required
                  placeholder="es. Under 14 Femminile"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-600 mb-1">Sport / Disciplina</label>
                <input
                  placeholder="es. Pallavolo, Karate..."
                  value={sport}
                  onChange={(e) => setSport(e.target.value)}
                  className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-600 mb-1">Allenatore / Istruttore</label>
                <input
                  placeholder="es. Marco Rossi"
                  value={coachName}
                  onChange={(e) => setCoachName(e.target.value)}
                  className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-600 mb-1">Orari</label>
                <input
                  placeholder="es. Lun/Mer 18:00-19:30"
                  value={scheduleNote}
                  onChange={(e) => setScheduleNote(e.target.value)}
                  className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm"
                />
              </div>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setShowNew(false)}
                className="px-3.5 py-2 rounded-lg border border-slate-200 text-sm text-slate-600 hover:bg-slate-50"
              >
                Annulla
              </button>
              <button className="bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
                Crea gruppo
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}
