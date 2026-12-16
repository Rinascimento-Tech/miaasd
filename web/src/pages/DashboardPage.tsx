import { useEffect, useState } from 'react'
import {
  Calendar,
  CheckCircle2,
  ChevronRight,
  Circle,
  CornerDownLeft,
  Eye,
  EyeOff,
  HeartPulse,
  Inbox,
  MessageCircle,
  Plus,
  Sparkles,
  Trash2,
  TrendingUp,
  Wallet,
  X,
} from 'lucide-react'
import { apiFetch, formatDateIT, formatEuro, type DashboardData, type OnboardingStatus } from '../lib/api'
import {
  buildWaMeUrl,
  DEFAULT_WHATSAPP_TEMPLATES,
  fetchWhatsAppTemplates,
  renderWhatsAppTemplate,
  type WhatsAppTemplates,
} from '../lib/whatsapp'

interface QuickNote {
  id: string
  text: string
  done: boolean
}

const NOTES_KEY = 'miaasd_dashboard_notes_v1'

function loadNotes(): QuickNote[] {
  try {
    const raw = localStorage.getItem(NOTES_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

function getInitials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return '?'
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase()
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase()
}

function formatTodayIT() {
  const s = new Intl.DateTimeFormat('it-IT', {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
  }).format(new Date())
  return s.charAt(0).toUpperCase() + s.slice(1)
}

export function DashboardPage({
  seasonName,
  canManageOnboarding = true,
  onNavigate,
}: {
  seasonName?: string
  canManageOnboarding?: boolean
  onNavigate: (tab: string, subtab?: string) => void
}) {
  const [data, setData] = useState<DashboardData | null>(null)
  const [onboarding, setOnboarding] = useState<OnboardingStatus | null>(null)
  const [onboardingBusy, setOnboardingBusy] = useState(false)
  const [waTpl, setWaTpl] = useState<WhatsAppTemplates>(DEFAULT_WHATSAPP_TEMPLATES)
  const [hideMoney, setHideMoney] = useState(false)
  const [notes, setNotes] = useState<QuickNote[]>(() => loadNotes())
  const [noteInput, setNoteInput] = useState('')

  useEffect(() => {
    apiFetch<DashboardData>('/api/dashboard').then(setData).catch(() => {})
    apiFetch<OnboardingStatus>('/api/onboarding').then(setOnboarding).catch(() => {})
    fetchWhatsAppTemplates().then(setWaTpl).catch(() => {})
  }, [])

  async function setOnboardingDismissed(dismissed: boolean) {
    if (!canManageOnboarding) return
    setOnboardingBusy(true)
    try {
      const updated = await apiFetch<OnboardingStatus>('/api/onboarding', {
        method: 'PUT',
        body: JSON.stringify({ dismissed }),
      })
      setOnboarding(updated)
    } catch {
      // ignore error
    } finally {
      setOnboardingBusy(false)
    }
  }

  function persistNotes(next: QuickNote[]) {
    setNotes(next)
    try {
      localStorage.setItem(NOTES_KEY, JSON.stringify(next))
    } catch {
      // ignore storage quota errors
    }
  }

  function addNote(e: React.FormEvent) {
    e.preventDefault()
    const text = noteInput.trim()
    if (!text) return
    persistNotes([{ id: String(Date.now()), text, done: false }, ...notes])
    setNoteInput('')
  }

  function toggleNote(id: string) {
    persistNotes(notes.map((n) => (n.id === id ? { ...n, done: !n.done } : n)))
  }

  function removeNote(id: string) {
    persistNotes(notes.filter((n) => n.id !== id))
  }

  if (!data) {
    return <div className="text-slate-500 text-sm py-8">Caricamento panoramica...</div>
  }

  const mask = (v: string) => (hideMoney ? '••••' : v)
  const expiredAndMissing = data.medical.expired + data.medical.missing

  return (
    <div className="space-y-6">
      {/* Page Heading */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-2xl font-bold tracking-tight text-slate-900">Dashboard</h1>
        <div className="flex items-center gap-3">
          {onboarding && onboarding.dismissed && !onboarding.all_completed && canManageOnboarding && (
            <button
              type="button"
              disabled={onboardingBusy}
              onClick={() => setOnboardingDismissed(false)}
              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-xs font-medium bg-emerald-50 text-emerald-800 border border-emerald-200 hover:bg-emerald-100 transition disabled:opacity-50"
            >
              <Sparkles className="w-3.5 h-3.5" />
              Guida configurazione ({onboarding.completed_count}/{onboarding.total_count})
            </button>
          )}
          {seasonName && (
            <span className="text-xs text-slate-500">
              Stagione sportiva <strong className="text-slate-700">{seasonName}</strong>
            </span>
          )}
        </div>
      </div>

      {/* Interactive Self-Service Onboarding Checklist */}
      {onboarding && !onboarding.dismissed && (
        <div className="bg-white rounded-2xl border border-emerald-200/90 p-5 shadow-2xs space-y-4">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="space-y-1">
              <div className="flex items-center gap-2">
                <span className="inline-flex items-center justify-center w-6 h-6 rounded-lg bg-emerald-100 text-emerald-700">
                  <Sparkles className="w-3.5 h-3.5" />
                </span>
                <h2 className="text-sm font-semibold text-slate-900">
                  {onboarding.all_completed
                    ? 'Configurazione completata! La tua società è operativa.'
                    : 'Guida rapida di configurazione'}
                </h2>
                <span className="px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-50 text-emerald-800 border border-emerald-200">
                  {onboarding.completed_count}/{onboarding.total_count} · {onboarding.progress_percent}%
                </span>
              </div>
              <p className="text-xs text-slate-500">
                {onboarding.all_completed
                  ? 'Tutti i passaggi principali sono stati completati in autonomia. Puoi chiudere questa guida quando vuoi.'
                  : 'Completa questi passaggi per mettere subito a regime la segreteria senza supporto tecnico.'}
              </p>
            </div>
            {canManageOnboarding && (
              <button
                type="button"
                disabled={onboardingBusy}
                onClick={() => setOnboardingDismissed(true)}
                className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium text-slate-500 hover:text-slate-800 hover:bg-slate-100 transition disabled:opacity-50"
                title="Nascondi guida configurazione"
              >
                <X className="w-3.5 h-3.5" />
                {onboarding.all_completed ? 'Chiudi guida' : 'Nascondi'}
              </button>
            )}
          </div>

          {/* Progress Bar */}
          <div className="w-full h-2 rounded-full bg-slate-100 overflow-hidden">
            <div
              className="h-full rounded-full bg-emerald-600 transition-all duration-300"
              style={{ width: `${onboarding.progress_percent}%` }}
            />
          </div>

          {/* Steps Grid */}
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
            {onboarding.steps.map((step) => (
              <div
                key={step.id}
                className={`rounded-xl border p-3.5 flex flex-col justify-between gap-2.5 transition ${
                  step.completed
                    ? 'bg-emerald-50/40 border-emerald-200/70'
                    : 'bg-slate-50/70 border-slate-200/80 hover:border-emerald-300 hover:bg-white'
                }`}
              >
                <div className="flex items-start gap-2.5">
                  {step.completed ? (
                    <CheckCircle2 className="w-4 h-4 text-emerald-600 shrink-0 mt-0.5" />
                  ) : (
                    <Circle className="w-4 h-4 text-slate-300 shrink-0 mt-0.5" />
                  )}
                  <div className="min-w-0 flex-1">
                    <div
                      className={`text-xs font-semibold leading-snug ${
                        step.completed ? 'text-emerald-900 line-through decoration-emerald-400/70' : 'text-slate-900'
                      }`}
                    >
                      {step.title}
                    </div>
                    <p className="text-[11px] text-slate-500 mt-1 leading-relaxed">{step.description}</p>
                  </div>
                </div>
                <div className="flex items-center justify-between gap-2 pl-6">
                  {step.completed ? (
                    <span className="inline-flex items-center px-2 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800">
                      {step.metric || 'Completato'}
                    </span>
                  ) : (
                    <button
                      type="button"
                      onClick={() => onNavigate(step.target_tab, step.target_subtab)}
                      className="inline-flex items-center gap-1 text-xs font-semibold text-emerald-700 hover:text-emerald-900"
                    >
                      {step.action_label}
                      <ChevronRight className="w-3.5 h-3.5" />
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Top Status Strip (Golee-style "Stato della società") */}
      <div className="bg-white rounded-2xl border border-slate-200/80 p-4 shadow-2xs">
        <div className="text-sm font-semibold text-slate-800 mb-3">Stato della società</div>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
          <button
            onClick={() => onNavigate('club')}
            className="text-left rounded-xl border border-slate-200/80 bg-slate-50/60 hover:bg-slate-50 hover:border-slate-300 p-3 transition"
          >
            <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-400">Stagione</div>
            <div className="mt-1 flex items-center gap-1.5 text-xs font-semibold text-slate-800">
              <Calendar className="w-3.5 h-3.5 text-emerald-600 shrink-0" />
              <span className="truncate">Attiva: {seasonName || 'Configura'}</span>
            </div>
          </button>

          <button
            onClick={() => onNavigate('finance')}
            className="text-left rounded-xl border border-slate-200/80 bg-slate-50/60 hover:bg-slate-50 hover:border-slate-300 p-3 transition"
          >
            <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-400">Contabilità</div>
            <div className="mt-1 flex items-center gap-1.5 text-xs font-semibold text-slate-800">
              <Wallet className="w-3.5 h-3.5 text-amber-600 shrink-0" />
              <span className="truncate">
                {data.outstanding_cents > 0
                  ? `${mask(formatEuro(data.outstanding_cents))} da incassare`
                  : 'Tutte le quote in regola'}
              </span>
            </div>
          </button>

          <button
            onClick={() => onNavigate('athletes')}
            className="text-left rounded-xl border border-slate-200/80 bg-slate-50/60 hover:bg-slate-50 hover:border-slate-300 p-3 transition"
          >
            <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-400">Visite mediche</div>
            <div className="mt-1 flex items-center gap-1.5 text-xs font-semibold text-slate-800">
              <HeartPulse
                className={`w-3.5 h-3.5 shrink-0 ${expiredAndMissing > 0 ? 'text-rose-600' : 'text-emerald-600'}`}
              />
              <span className="truncate">
                {data.medical.expired > 0
                  ? `${data.medical.expired} visite scadute`
                  : data.medical.expiring > 0
                    ? `${data.medical.expiring} in scadenza`
                    : data.medical.missing > 0
                      ? `${data.medical.missing} non impostate`
                      : 'Tutte valide'}
              </span>
            </div>
          </button>

          <button
            onClick={() => onNavigate('calendar')}
            className="text-left rounded-xl border border-slate-200/80 bg-slate-50/60 hover:bg-slate-50 hover:border-slate-300 p-3 transition"
          >
            <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-400">Agenda</div>
            <div className="mt-1 flex items-center gap-1.5 text-xs font-semibold text-slate-800">
              <Calendar className="w-3.5 h-3.5 text-sky-600 shrink-0" />
              <span className="truncate">
                {data.upcoming_events.length === 0
                  ? 'Nessun evento in programma'
                  : `${data.upcoming_events.length} eventi in programma`}
              </span>
            </div>
          </button>
        </div>
      </div>

      {/* Main Overview Section ("La tua panoramica") */}
      <div>
        <h2 className="text-base font-semibold text-slate-800 mb-3">La tua panoramica</h2>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-5 items-start">
          {/* Column 1: Split Atleti/Gruppi + Note e appunti */}
          <div className="space-y-5">
            <div className="bg-white rounded-2xl border border-slate-200/80 grid grid-cols-2 divide-x divide-slate-100 shadow-2xs overflow-hidden">
              <button
                onClick={() => onNavigate('athletes')}
                className="p-5 text-left hover:bg-slate-50/80 transition group"
              >
                <div className="text-sm font-medium text-slate-600">Atleti</div>
                <div className="text-3xl font-bold text-slate-900 mt-2">{data.athletes_count}</div>
                <div className="mt-3 inline-flex items-center gap-1 text-xs font-medium text-emerald-700 group-hover:text-emerald-800">
                  Gestisci <ChevronRight className="w-3.5 h-3.5" />
                </div>
              </button>

              <button
                onClick={() => onNavigate('groups')}
                className="p-5 text-left hover:bg-slate-50/80 transition group"
              >
                <div className="text-sm font-medium text-slate-600">Gruppi</div>
                <div className="text-3xl font-bold text-slate-900 mt-2">{data.groups_count}</div>
                <div className="mt-3 inline-flex items-center gap-1 text-xs font-medium text-emerald-700 group-hover:text-emerald-800">
                  Gestisci <ChevronRight className="w-3.5 h-3.5" />
                </div>
              </button>
            </div>

            {/* Note e appunti */}
            <div className="bg-white rounded-2xl border border-slate-200/80 p-5 shadow-2xs">
              <div className="text-sm font-semibold text-slate-800 mb-3">Note e appunti</div>
              <form onSubmit={addNote} className="relative mb-4">
                <input
                  value={noteInput}
                  onChange={(e) => setNoteInput(e.target.value)}
                  placeholder="Appunta qui..."
                  className="w-full pl-3 pr-9 py-2 text-sm bg-slate-50 border border-slate-200 rounded-xl focus:outline-none focus:bg-white focus:border-emerald-500 transition"
                />
                <button
                  type="submit"
                  title="Aggiungi nota"
                  className="absolute right-2 top-2 p-1 text-slate-400 hover:text-emerald-700"
                >
                  <CornerDownLeft className="w-4 h-4" />
                </button>
              </form>

              {notes.length === 0 ? (
                <div className="py-8 flex flex-col items-center justify-center text-center text-slate-400">
                  <Inbox className="w-7 h-7 mb-2 stroke-[1.5]" />
                  <p className="text-xs max-w-[200px]">Utilizza questo spazio per note e appunti di segreteria</p>
                </div>
              ) : (
                <ul className="space-y-2 max-h-60 overflow-y-auto">
                  {notes.map((n) => (
                    <li
                      key={n.id}
                      className="flex items-start justify-between gap-2 px-3 py-2 rounded-xl bg-slate-50 border border-slate-100 text-xs"
                    >
                      <label className="flex items-start gap-2 cursor-pointer flex-1 min-w-0">
                        <input
                          type="checkbox"
                          checked={n.done}
                          onChange={() => toggleNote(n.id)}
                          className="mt-0.5 rounded border-slate-300 text-emerald-600 focus:ring-emerald-500"
                        />
                        <span className={n.done ? 'line-through text-slate-400 break-words' : 'text-slate-700 break-words'}>
                          {n.text}
                        </span>
                      </label>
                      <button
                        onClick={() => removeNote(n.id)}
                        className="text-slate-300 hover:text-rose-500 p-0.5 shrink-0"
                        title="Elimina nota"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>

          {/* Column 2: Flussi di cassa + Visite mediche */}
          <div className="space-y-5">
            {/* Flussi di cassa */}
            <div className="bg-white rounded-2xl border border-slate-200/80 p-5 shadow-2xs">
              <div className="flex items-center justify-between mb-4">
                <div className="text-sm font-semibold text-slate-800">Flussi di cassa</div>
                <button
                  onClick={() => setHideMoney((v) => !v)}
                  title={hideMoney ? 'Mostra importi' : 'Nascondi importi'}
                  className="text-slate-400 hover:text-slate-700 p-1 rounded-lg hover:bg-slate-100 transition"
                >
                  {hideMoney ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                </button>
              </div>

              <div className="space-y-3">
                <button
                  onClick={() => onNavigate('finance')}
                  className="w-full flex items-center justify-between text-left hover:bg-slate-50 -mx-2 px-2 py-1.5 rounded-lg transition"
                >
                  <span className="flex items-center gap-2 text-sm font-medium text-slate-800">
                    <span className="w-5 h-5 rounded-full bg-emerald-100 text-emerald-700 inline-flex items-center justify-center">
                      <TrendingUp className="w-3 h-3" />
                    </span>
                    Totale incassato
                  </span>
                  <span className="text-sm font-bold text-emerald-700">{mask(formatEuro(data.collected_cents))}</span>
                </button>

                <button
                  onClick={() => onNavigate('finance')}
                  className="w-full flex items-center justify-between text-left hover:bg-slate-50 -mx-2 px-2 py-1 rounded-lg transition text-xs text-slate-500"
                >
                  <span className="pl-7">Da incassare</span>
                  <span className="font-semibold text-amber-700">{mask(formatEuro(data.outstanding_cents))}</span>
                </button>

                <div className="border-t border-slate-100 pt-2.5 flex items-center justify-between text-xs text-slate-500">
                  <span>Totale previsto stagione</span>
                  <span className="font-semibold text-slate-800">{mask(formatEuro(data.total_due_cents))}</span>
                </div>
              </div>
            </div>

            {/* Visite mediche */}
            <div className="bg-white rounded-2xl border border-slate-200/80 p-5 shadow-2xs">
              <div className="flex items-center justify-between mb-4">
                <div className="text-sm font-semibold text-slate-800">Visite mediche</div>
                <button
                  onClick={() => onNavigate('athletes')}
                  className="text-xs font-medium text-emerald-700 hover:underline"
                >
                  Vedi tutte
                </button>
              </div>

              <div className="grid grid-cols-4 gap-2 text-center mb-4">
                <button
                  onClick={() => onNavigate('athletes')}
                  className="flex flex-col items-center p-1.5 rounded-xl hover:bg-slate-50 transition"
                >
                  <span className="px-2.5 py-0.5 rounded-full text-xs font-bold bg-rose-100 text-rose-700">
                    {data.medical.expired}
                  </span>
                  <span className="text-[11px] text-slate-500 mt-1">scadute</span>
                </button>
                <button
                  onClick={() => onNavigate('athletes')}
                  className="flex flex-col items-center p-1.5 rounded-xl hover:bg-slate-50 transition"
                >
                  <span className="px-2.5 py-0.5 rounded-full text-xs font-bold bg-amber-100 text-amber-700">
                    {data.medical.expiring}
                  </span>
                  <span className="text-[11px] text-slate-500 mt-1">in scadenza</span>
                </button>
                <button
                  onClick={() => onNavigate('athletes')}
                  className="flex flex-col items-center p-1.5 rounded-xl hover:bg-slate-50 transition"
                >
                  <span className="px-2.5 py-0.5 rounded-full text-xs font-bold bg-slate-100 text-slate-600">
                    {data.medical.missing}
                  </span>
                  <span className="text-[11px] text-slate-500 mt-1">mancanti</span>
                </button>
                <button
                  onClick={() => onNavigate('athletes')}
                  className="flex flex-col items-center p-1.5 rounded-xl hover:bg-slate-50 transition"
                >
                  <span className="px-2.5 py-0.5 rounded-full text-xs font-bold bg-emerald-100 text-emerald-700">
                    {data.medical.valid}
                  </span>
                  <span className="text-[11px] text-slate-500 mt-1">valide</span>
                </button>
              </div>

              {data.medical_alerts.length === 0 ? (
                <div className="py-5 text-center text-xs text-slate-400">
                  Tutti i certificati medici sono in regola.
                </div>
              ) : (
                <ul className="divide-y divide-slate-100">
                  {data.medical_alerts.slice(0, 6).map((a) => {
                    const waLink = a.phone
                      ? buildWaMeUrl(
                          a.phone,
                          renderWhatsAppTemplate(waTpl.medical_body, {
                            athlete_name: a.athlete_name,
                            club_name: waTpl.club_name || 'la società',
                            expires_at: a.status === 'missing' ? 'non presente' : formatDateIT(a.expires_at),
                          }),
                          waTpl.default_country_code
                        )
                      : null
                    return (
                      <li key={a.athlete_id} className="py-2.5 flex items-center justify-between gap-2 text-xs">
                        <button
                          onClick={() => onNavigate('athletes')}
                          className="flex items-center gap-2.5 min-w-0 text-left group"
                        >
                          <span className="w-7 h-7 rounded-full bg-slate-100 text-slate-600 text-[10px] font-bold flex items-center justify-center shrink-0">
                            {getInitials(a.athlete_name)}
                          </span>
                          <span className="font-medium text-emerald-800 group-hover:underline truncate">
                            {a.athlete_name}
                          </span>
                        </button>
                        <div className="flex items-center gap-1.5 shrink-0">
                          <span
                            className={`px-2 py-0.5 rounded-full text-[11px] font-medium ${
                              a.status === 'expired'
                                ? 'bg-rose-100 text-rose-700'
                                : a.status === 'expiring'
                                  ? 'bg-amber-100 text-amber-700'
                                  : 'bg-slate-100 text-slate-600'
                            }`}
                          >
                            {a.status === 'missing' ? 'Mancante' : formatDateIT(a.expires_at)}
                          </span>
                          {waLink && (
                            <a
                              href={waLink}
                              target="_blank"
                              rel="noreferrer"
                              title="Invia promemoria visita medica su WhatsApp"
                              className="p-1 rounded-lg bg-emerald-50 hover:bg-emerald-100 text-emerald-700 transition"
                            >
                              <MessageCircle className="w-3.5 h-3.5" />
                            </a>
                          )}
                        </div>
                      </li>
                    )
                  })}
                </ul>
              )}
            </div>
          </div>

          {/* Column 3: Calendario / Prossimi eventi */}
          <div className="bg-white rounded-2xl border border-slate-200/80 p-5 shadow-2xs">
            <div className="flex items-center justify-between gap-2 mb-3">
              <div className="text-sm font-semibold text-slate-800 truncate">{formatTodayIT()}</div>
              <span className="text-xs text-slate-400 shrink-0">({data.upcoming_events.length} Eventi)</span>
            </div>

            <div className="flex items-center justify-between gap-2 pb-3 mb-3 border-b border-slate-100">
              <button
                onClick={() => onNavigate('calendar')}
                className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-slate-200 text-xs font-medium text-slate-700 hover:bg-slate-50 transition"
              >
                <Plus className="w-3.5 h-3.5" /> Nuovo evento
              </button>
              <button
                onClick={() => onNavigate('calendar')}
                className="text-xs font-medium text-emerald-700 hover:underline"
              >
                Apri calendario
              </button>
            </div>

            {data.upcoming_events.length === 0 ? (
              <div className="py-12 flex flex-col items-center justify-center text-center text-slate-400">
                <Inbox className="w-7 h-7 mb-2 stroke-[1.5]" />
                <p className="text-xs max-w-[200px]">Nessun evento in programma nei prossimi giorni</p>
              </div>
            ) : (
              <ul className="space-y-2.5">
                {data.upcoming_events.map((ev) => (
                  <li
                    key={ev.id}
                    onClick={() => onNavigate('calendar')}
                    className="p-3 rounded-xl border border-slate-100 bg-slate-50/70 hover:bg-slate-50 hover:border-slate-200 cursor-pointer transition"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-semibold text-slate-800 truncate">{ev.title}</span>
                      <span className="text-[11px] font-medium text-emerald-700 shrink-0">
                        {ev.starts_at.replace('T', ' ').slice(5, 16)}
                      </span>
                    </div>
                    {ev.location && <div className="text-[11px] text-slate-500 mt-0.5 truncate">{ev.location}</div>}
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}
