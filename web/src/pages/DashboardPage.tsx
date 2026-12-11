import { useEffect, useState } from 'react'
import { Users, Layers, Wallet, HeartPulse, Calendar, AlertTriangle } from 'lucide-react'
import { apiFetch, formatDateIT, formatEuro, type DashboardData } from '../lib/api'

export function DashboardPage({ onNavigate }: { onNavigate: (tab: string) => void }) {
  const [data, setData] = useState<DashboardData | null>(null)

  useEffect(() => {
    apiFetch<DashboardData>('/api/dashboard').then(setData).catch(() => {})
  }, [])

  if (!data) {
    return <div className="text-slate-500 text-sm">Caricamento panoramica...</div>
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-2xl font-bold text-slate-900">Dashboard</h2>
        <p className="text-sm text-slate-500">Panoramica della stagione attiva</p>
      </div>

      {/* KPI cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <button
          onClick={() => onNavigate('athletes')}
          className="text-left bg-white p-5 rounded-xl border border-slate-200 hover:border-emerald-300 transition"
        >
          <div className="flex items-center justify-between text-slate-500 text-sm mb-2">
            <span>Atleti attivi</span>
            <Users className="w-4 h-4 text-emerald-600" />
          </div>
          <div className="text-3xl font-bold text-slate-900">{data.athletes_count}</div>
        </button>

        <button
          onClick={() => onNavigate('groups')}
          className="text-left bg-white p-5 rounded-xl border border-slate-200 hover:border-emerald-300 transition"
        >
          <div className="flex items-center justify-between text-slate-500 text-sm mb-2">
            <span>Gruppi / Squadre</span>
            <Layers className="w-4 h-4 text-emerald-600" />
          </div>
          <div className="text-3xl font-bold text-slate-900">{data.groups_count}</div>
        </button>

        <button
          onClick={() => onNavigate('finance')}
          className="text-left bg-white p-5 rounded-xl border border-slate-200 hover:border-emerald-300 transition"
        >
          <div className="flex items-center justify-between text-slate-500 text-sm mb-2">
            <span>Incassato</span>
            <Wallet className="w-4 h-4 text-emerald-600" />
          </div>
          <div className="text-2xl font-bold text-emerald-700">{formatEuro(data.collected_cents)}</div>
          <div className="text-xs text-slate-500 mt-1">
            Da incassare: <span className="font-medium text-amber-700">{formatEuro(data.outstanding_cents)}</span>
          </div>
        </button>

        <button
          onClick={() => onNavigate('athletes')}
          className="text-left bg-white p-5 rounded-xl border border-slate-200 hover:border-emerald-300 transition"
        >
          <div className="flex items-center justify-between text-slate-500 text-sm mb-2">
            <span>Visite mediche</span>
            <HeartPulse className="w-4 h-4 text-rose-500" />
          </div>
          <div className="flex items-baseline gap-3 text-sm mt-1">
            <span className="text-red-600 font-bold text-xl">{data.medical.expired}</span>
            <span className="text-slate-500 text-xs">scadute</span>
            <span className="text-amber-600 font-bold text-xl">{data.medical.expiring}</span>
            <span className="text-slate-500 text-xs">in scadenza</span>
          </div>
          <div className="text-xs text-slate-500 mt-1">
            {data.medical.valid} valide · {data.medical.missing} mancanti
          </div>
        </button>
      </div>

      {/* Details grid */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div className="bg-white rounded-xl border border-slate-200 p-5">
          <div className="flex items-center justify-between mb-4">
            <h3 className="font-semibold text-slate-900 flex items-center gap-2">
              <AlertTriangle className="w-4 h-4 text-amber-500" />
              Certificati medici da verificare
            </h3>
            <button onClick={() => onNavigate('athletes')} className="text-xs text-emerald-700 hover:underline">
              Vedi atleti
            </button>
          </div>
          {data.medical_alerts.length === 0 ? (
            <p className="text-sm text-slate-500">Tutti i certificati medici sono in regola.</p>
          ) : (
            <ul className="divide-y divide-slate-100">
              {data.medical_alerts.map((a) => (
                <li key={a.athlete_id} className="py-2.5 flex items-center justify-between text-sm">
                  <span className="font-medium text-slate-800">{a.athlete_name}</span>
                  <span
                    className={`px-2 py-0.5 rounded-full text-xs font-medium ${
                      a.status === 'expired'
                        ? 'bg-red-100 text-red-700'
                        : a.status === 'expiring'
                          ? 'bg-amber-100 text-amber-700'
                          : 'bg-slate-100 text-slate-600'
                    }`}
                  >
                    {a.status === 'missing' ? 'Mancante' : `Scad. ${formatDateIT(a.expires_at)}`}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="bg-white rounded-xl border border-slate-200 p-5">
          <div className="flex items-center justify-between mb-4">
            <h3 className="font-semibold text-slate-900 flex items-center gap-2">
              <Calendar className="w-4 h-4 text-emerald-600" />
              Prossimi eventi
            </h3>
            <button onClick={() => onNavigate('calendar')} className="text-xs text-emerald-700 hover:underline">
              Apri calendario
            </button>
          </div>
          {data.upcoming_events.length === 0 ? (
            <p className="text-sm text-slate-500">Nessun evento in programma.</p>
          ) : (
            <ul className="divide-y divide-slate-100">
              {data.upcoming_events.map((ev) => (
                <li key={ev.id} className="py-2.5 flex items-center justify-between text-sm">
                  <div>
                    <div className="font-medium text-slate-800">{ev.title}</div>
                    {ev.location && <div className="text-xs text-slate-500">{ev.location}</div>}
                  </div>
                  <span className="text-xs text-slate-600">{ev.starts_at.replace('T', ' ').slice(0, 16)}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  )
}
