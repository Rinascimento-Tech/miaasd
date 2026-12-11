import { useEffect, useState, type FormEvent } from 'react'
import { Download, Plus, CheckCircle2 } from 'lucide-react'
import { apiFetch, type Club, type Season } from '../lib/api'

export function ClubSettingsPage({ onSeasonChanged }: { onSeasonChanged: () => void }) {
  const [club, setClub] = useState<Club | null>(null)
  const [seasons, setSeasons] = useState<Season[]>([])
  const [newSeason, setNewSeason] = useState('')
  const [saved, setSaved] = useState(false)

  function load() {
    apiFetch<Club>('/api/club').then(setClub).catch(() => {})
    apiFetch<Season[]>('/api/seasons').then(setSeasons).catch(() => {})
  }

  useEffect(load, [])

  async function saveClub(e: FormEvent) {
    e.preventDefault()
    if (!club) return
    await apiFetch('/api/club', { method: 'PUT', body: JSON.stringify(club) })
    setSaved(true)
    setTimeout(() => setSaved(false), 2500)
    onSeasonChanged()
  }

  async function addSeason(e: FormEvent) {
    e.preventDefault()
    if (!newSeason.trim()) return
    await apiFetch('/api/seasons', { method: 'POST', body: JSON.stringify({ name: newSeason.trim() }) })
    setNewSeason('')
    load()
  }

  async function activateSeason(id: string) {
    await apiFetch(`/api/seasons/${id}/activate`, { method: 'POST' })
    load()
    onSeasonChanged()
  }

  if (!club) return <div className="text-sm text-slate-500">Caricamento dati società...</div>

  return (
    <div className="space-y-8 max-w-4xl">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h2 className="text-2xl font-bold text-slate-900">Società & Backup</h2>
          <p className="text-sm text-slate-500">Dati fiscali per ricevute/730, stagioni e backup locale SQLite</p>
        </div>
        <a
          href="/api/club/backup"
          className="inline-flex items-center gap-2 bg-slate-900 hover:bg-slate-800 text-white px-4 py-2 rounded-lg text-sm font-medium"
        >
          <Download className="w-4 h-4" />
          Scarica backup DB (.db)
        </a>
      </div>

      <form onSubmit={saveClub} className="bg-white rounded-xl border border-slate-200 p-6 space-y-4">
        <h3 className="font-semibold text-slate-900">Dati della società</h3>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Denominazione *</label>
            <input
              required
              value={club.name}
              onChange={(e) => setClub({ ...club, name: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Presidente / Legale Rapp.</label>
            <input
              value={club.president_name}
              onChange={(e) => setClub({ ...club, president_name: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Codice Fiscale</label>
            <input
              value={club.tax_code}
              onChange={(e) => setClub({ ...club, tax_code: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Partita IVA (opzionale)</label>
            <input
              value={club.vat_number}
              onChange={(e) => setClub({ ...club, vat_number: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Indirizzo</label>
            <input
              value={club.address}
              onChange={(e) => setClub({ ...club, address: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Città</label>
            <input
              value={club.city}
              onChange={(e) => setClub({ ...club, city: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Email</label>
            <input
              value={club.email}
              onChange={(e) => setClub({ ...club, email: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Telefono</label>
            <input
              value={club.phone}
              onChange={(e) => setClub({ ...club, phone: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">Federazione / Ente (CSI, UISP, CONI...)</label>
            <input
              value={club.federation}
              onChange={(e) => setClub({ ...club, federation: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-600 mb-1">IBAN</label>
            <input
              value={club.iban}
              onChange={(e) => setClub({ ...club, iban: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
            />
          </div>
        </div>
        <div className="flex items-center gap-3 pt-2">
          <button className="bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium">
            Salva dati società
          </button>
          {saved && (
            <span className="text-sm text-emerald-700 inline-flex items-center gap-1">
              <CheckCircle2 className="w-4 h-4" /> Salvato
            </span>
          )}
        </div>
      </form>

      <div className="bg-white rounded-xl border border-slate-200 p-6 space-y-4">
        <h3 className="font-semibold text-slate-900">Stagioni sportive</h3>
        <form onSubmit={addSeason} className="flex gap-2 max-w-md">
          <input
            value={newSeason}
            onChange={(e) => setNewSeason(e.target.value)}
            placeholder="es. 2027/28"
            className="flex-1 rounded-lg border border-slate-300 px-3 py-2 text-sm"
          />
          <button className="inline-flex items-center gap-1 bg-slate-900 text-white px-3 py-2 rounded-lg text-sm">
            <Plus className="w-4 h-4" /> Aggiungi
          </button>
        </form>
        <div className="flex flex-wrap gap-2">
          {seasons.map((s) => (
            <button
              key={s.id}
              onClick={() => !s.is_active && activateSeason(s.id)}
              className={`px-3 py-1.5 rounded-lg text-sm border transition ${
                s.is_active
                  ? 'bg-emerald-50 border-emerald-500 text-emerald-800 font-semibold'
                  : 'bg-white border-slate-200 text-slate-700 hover:border-slate-400'
              }`}
            >
              {s.name} {s.is_active && '· Attiva'}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}
