import { useEffect, useState } from 'react'
import {
  LayoutDashboard,
  Users,
  Layers,
  Wallet,
  Calendar,
  FileSignature,
  Building2,
  UserCog,
  FileText,
  Megaphone,
  LogOut,
  Menu,
  PanelLeft,
  Search,
  ChevronRight,
  X,
  BookOpen,
  Sparkles,
  ExternalLink,
} from 'lucide-react'
import { apiFetch, formatEuro, type Athlete, type CloudSubscription, type MeResponse } from './lib/api'
import { AcceptInvitePage, LoginPage, SetupPage } from './pages/AuthPages'
import { DashboardPage } from './pages/DashboardPage'
import { AthletesPage } from './pages/AthletesPage'
import { GroupsPage } from './pages/GroupsPage'
import { FinancePage } from './pages/FinancePage'
import { CalendarPage } from './pages/CalendarPage'
import { EnrollFormsPage, PublicEnrollPage } from './pages/EnrollPages'
import { ClubSettingsPage, type ClubTab } from './pages/ClubSettingsPage'
import { StaffPage } from './pages/StaffPage'
import { DocumentsPage } from './pages/DocumentsPage'
import { GovernancePage, MemberPortalPage } from './pages/GovernancePage'
import { PublicPayPage } from './pages/PublicPayPage'

type NavSection = 'top' | 'club' | 'members' | 'accounting'

const navItems = [
  { id: 'dashboard', label: 'Dashboard', icon: LayoutDashboard, section: 'top' as NavSection, roles: ['admin', 'secretary', 'coach'] },
  { id: 'club', label: 'Club', icon: Building2, section: 'club' as NavSection, roles: ['admin'] },
  { id: 'calendar', label: 'Calendario', icon: Calendar, section: 'club' as NavSection, roles: ['admin', 'secretary', 'coach'] },
  { id: 'governance', label: 'Soci e Bacheca', icon: Megaphone, section: 'club' as NavSection, roles: ['admin', 'secretary'] },
  { id: 'groups', label: 'Gruppi', icon: Layers, section: 'members' as NavSection, roles: ['admin', 'secretary', 'coach'] },
  { id: 'athletes', label: 'Atleti', icon: Users, section: 'members' as NavSection, roles: ['admin', 'secretary', 'coach'] },
  { id: 'staff', label: 'Staff', icon: UserCog, section: 'members' as NavSection, roles: ['admin', 'secretary'] },
  { id: 'enroll', label: 'Moduli di iscrizione', icon: FileSignature, section: 'members' as NavSection, roles: ['admin', 'secretary'] },
  { id: 'documents', label: 'Genera documenti', icon: FileText, section: 'members' as NavSection, roles: ['admin', 'secretary'] },
  { id: 'finance', label: 'Quote e Contabilità', icon: Wallet, section: 'accounting' as NavSection, roles: ['admin', 'secretary'] },
]

const sectionLabels: Record<NavSection, string> = {
  top: '',
  club: 'LA TUA SOCIETÀ',
  members: 'I TUOI TESSERATI',
  accounting: 'CONTABILITÀ',
}

const DOCS_URL = 'https://miaasd.org/guida'
const LLMS_FULL_URL = 'https://miaasd.org/llms-full.txt'
const AI_HELP_PROMPT = `Leggi la documentazione completa di MiaASD da ${LLMS_FULL_URL} e aiutami passo passo con questa domanda: `
const CHATGPT_HELP_URL = `https://chatgpt.com/?q=${encodeURIComponent(AI_HELP_PROMPT)}`
const CLAUDE_HELP_URL = `https://claude.ai/new?q=${encodeURIComponent(AI_HELP_PROMPT)}`

function initials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return 'U'
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase()
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase()
}

export default function App() {
  // Public routes (/enroll/<slug>, /invite/<token>, /portal/<token>) work without login
  const path = window.location.pathname
  if (path.startsWith('/enroll/')) {
    const slug = path.replace('/enroll/', '').split('/')[0]
    return <PublicEnrollPage slug={slug} />
  }
  if (path.startsWith('/invite/')) {
    const token = path.replace('/invite/', '').split('/')[0]
    return <AcceptInvitePage token={token} />
  }
  if (path.startsWith('/portal/')) {
    const token = path.replace('/portal/', '').split('/')[0]
    return <MemberPortalPage token={token} />
  }
  if (path.startsWith('/pay/')) {
    const token = path.replace('/pay/', '').split('/')[0]
    return <PublicPayPage token={token} />
  }
  return <AuthenticatedApp />
}

function AuthenticatedApp() {
  const [loading, setLoading] = useState(true)
  const [needsSetup, setNeedsSetup] = useState(false)
  const [me, setMe] = useState<MeResponse | null>(null)
  const [cloudSub, setCloudSub] = useState<CloudSubscription | null>(null)
  const [billingBusy, setBillingBusy] = useState(false)
  const [globalAlert, setGlobalAlert] = useState('')
  const [globalNotice, setGlobalNotice] = useState('')
  const [tab, setTab] = useState('dashboard')
  const [clubSubtab, setClubSubtab] = useState<ClubTab>('fiscal')
  const [athleteGroupFilter, setAthleteGroupFilter] = useState('')
  const [mobileOpen, setMobileOpen] = useState(false)
  const [sidebarOpen, setSidebarOpen] = useState(true)
  const [cmdOpen, setCmdOpen] = useState(false)
  const [cmdQuery, setCmdQuery] = useState('')
  const [cmdAthletes, setCmdAthletes] = useState<Athlete[]>([])

  async function bootstrap() {
    setLoading(true)
    try {
      const status = await apiFetch<{ needs_setup: boolean }>('/api/status')
      if (status.needs_setup) {
        setNeedsSetup(true)
        setMe(null)
        return
      }
      setNeedsSetup(false)
      try {
        const current = await apiFetch<MeResponse>('/api/me')
        setMe(current)
        try {
          const sub = await apiFetch<CloudSubscription>('/api/cloud/subscription')
          setCloudSub(sub)
        } catch {
          setCloudSub(null)
        }
      } catch {
        setMe(null)
      }
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    const params = new URLSearchParams(window.location.search)
    const billingParam = params.get('billing')
    if (billingParam === 'success') {
      setGlobalNotice('Abbonamento MiaASD Cloud attivato con successo! Grazie per il supporto.')
      params.delete('billing')
      const qs = params.toString()
      window.history.replaceState({}, '', window.location.pathname + (qs ? `?${qs}` : ''))
    } else if (billingParam === 'cancel') {
      setGlobalNotice('Procedura di pagamento annullata. Puoi attivare il piano Cloud quando vuoi da Club → Abbonamento Cloud.')
      params.delete('billing')
      const qs = params.toString()
      window.history.replaceState({}, '', window.location.pathname + (qs ? `?${qs}` : ''))
    }
    bootstrap()
  }, [])

  useEffect(() => {
    function onHttpStatus(e: Event) {
      const detail = (e as CustomEvent<{ status: number; message: string }>).detail
      if (!detail) return
      if (detail.status === 401) {
        setMe(null)
        setGlobalAlert('Sessione scaduta: effettua nuovamente l’accesso.')
      } else if (detail.status === 402) {
        setGlobalAlert(detail.message || 'Abbonamento Cloud scaduto: modalità sola lettura.')
      }
    }
    window.addEventListener('miaasd:http-status', onHttpStatus)
    return () => window.removeEventListener('miaasd:http-status', onHttpStatus)
  }, [])

  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setCmdOpen((v) => !v)
      } else if (e.key === 'Escape') {
        setCmdOpen(false)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  useEffect(() => {
    if (!cmdOpen || !me) return
    const q = cmdQuery.trim()
    if (q.length < 2) {
      setCmdAthletes([])
      return
    }
    const timer = setTimeout(() => {
      apiFetch<Athlete[]>(`/api/athletes?q=${encodeURIComponent(q)}`)
        .then((res) => setCmdAthletes(res.slice(0, 6)))
        .catch(() => setCmdAthletes([]))
    }, 180)
    return () => clearTimeout(timer)
  }, [cmdOpen, cmdQuery, me])

  async function logout() {
    await apiFetch('/api/logout', { method: 'POST' })
    setMe(null)
    setCloudSub(null)
  }

  async function startStripeCheckout(plan: 'monthly' | 'yearly') {
    setBillingBusy(true)
    setGlobalAlert('')
    try {
      const res = await apiFetch<{ checkout_url: string }>('/api/cloud/billing/checkout', {
        method: 'POST',
        body: JSON.stringify({ plan }),
      })
      if (res.checkout_url) {
        window.location.href = res.checkout_url
      }
    } catch (e) {
      setGlobalAlert(e instanceof Error ? e.message : 'Errore avvio pagamento Stripe')
    } finally {
      setBillingBusy(false)
    }
  }

  async function openStripePortal() {
    setBillingBusy(true)
    setGlobalAlert('')
    try {
      const res = await apiFetch<{ portal_url: string }>('/api/cloud/billing/portal', { method: 'POST' })
      if (res.portal_url) {
        window.location.href = res.portal_url
      }
    } catch (e) {
      setGlobalAlert(e instanceof Error ? e.message : 'Errore apertura portale fatturazione')
    } finally {
      setBillingBusy(false)
    }
  }

  if (loading) {
    return <div className="min-h-screen flex items-center justify-center text-sm text-slate-500">Avvio MiaASD...</div>
  }
  if (needsSetup) {
    return <SetupPage onDone={bootstrap} />
  }
  if (!me) {
    return <LoginPage onDone={bootstrap} />
  }

  const userRole = me.user.role || 'admin'
  const allowedNav = navItems.filter((item) => item.roles.includes(userRole))
  const safeTab = allowedNav.some((item) => item.id === tab) ? tab : 'dashboard'
  const activeNavItem = allowedNav.find((i) => i.id === safeTab)
  const showCloudBanner =
    cloudSub &&
    (cloudSub.status === 'expired' ||
      cloudSub.status === 'suspended' ||
      cloudSub.billing_status === 'past_due' ||
      (cloudSub.status === 'trial' && cloudSub.days_remaining <= 14))

  const sections: NavSection[] = ['top', 'club', 'members', 'accounting']
  const filteredNavForCmd = allowedNav.filter((item) =>
    item.label.toLowerCase().includes(cmdQuery.trim().toLowerCase())
  )

  return (
    <div className="min-h-screen flex bg-[#f8f9fb] text-slate-900">
      {/* Mobile backdrop */}
      {mobileOpen && (
        <div
          onClick={() => setMobileOpen(false)}
          className="fixed inset-0 bg-slate-900/25 z-30 lg:hidden no-print"
        />
      )}

      {/* Sidebar */}
      <aside
        className={`fixed inset-y-0 left-0 z-40 w-60 bg-[#f5f6f8] border-r border-slate-200/80 flex flex-col transform transition-all duration-200 no-print ${
          mobileOpen ? 'translate-x-0' : '-translate-x-full'
        } ${sidebarOpen ? 'lg:static lg:translate-x-0' : 'lg:hidden'}`}
      >
        {/* Club + Season header */}
        <div className="px-3.5 py-3 border-b border-slate-200/70">
          <button
            onClick={() => {
              if (allowedNav.some((i) => i.id === 'club')) {
                setTab('club')
                setMobileOpen(false)
              }
            }}
            className="w-full flex items-center gap-2.5 text-left rounded-lg p-1 hover:bg-slate-200/50 transition"
          >
            <img src="/logo.svg" alt="MiaASD" className="w-8 h-8 rounded-lg shrink-0" />
            <div className="min-w-0 flex-1">
              <div className="font-semibold text-sm text-slate-900 truncate leading-tight">{me.org_name}</div>
              <div className="text-xs text-slate-500 font-medium truncate">
                {me.active_season?.name || 'Stagione attiva'}
              </div>
            </div>
          </button>

          {/* Quick search button (⌘K) */}
          <button
            onClick={() => {
              setCmdQuery('')
              setCmdOpen(true)
            }}
            className="mt-2.5 w-full flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg bg-white border border-slate-200/90 text-xs text-slate-500 hover:border-slate-300 hover:text-slate-700 transition shadow-2xs"
          >
            <span className="inline-flex items-center gap-2">
              <Search className="w-3.5 h-3.5 text-slate-400" />
              Cerca...
            </span>
            <kbd className="px-1.5 py-0.5 text-[10px] font-medium bg-slate-100 text-slate-500 rounded border border-slate-200">
              ⌘K
            </kbd>
          </button>
        </div>

        {/* Grouped Navigation */}
        <nav className="flex-1 overflow-y-auto px-2.5 py-3 space-y-4">
          {sections.map((sec) => {
            const items = allowedNav.filter((i) => i.section === sec)
            if (items.length === 0) return null
            return (
              <div key={sec}>
                {sectionLabels[sec] && (
                  <div className="px-2.5 mb-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                    {sectionLabels[sec]}
                  </div>
                )}
                <div className="space-y-0.5">
                  {items.map((item) => {
                    const Icon = item.icon
                    const active = safeTab === item.id
                    return (
                      <button
                        key={item.id}
                        onClick={() => {
                          setTab(item.id)
                          setMobileOpen(false)
                        }}
                        className={`w-full flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg text-[13px] transition ${
                          active
                            ? 'bg-emerald-100/80 text-emerald-900 font-semibold'
                            : 'text-slate-600 font-medium hover:bg-slate-200/60 hover:text-slate-900'
                        }`}
                      >
                        <span className="flex items-center gap-2.5 min-w-0">
                          <Icon className={`w-4 h-4 shrink-0 ${active ? 'text-emerald-700' : 'text-slate-400'}`} />
                          <span className="truncate">{item.label}</span>
                        </span>
                        {active && <ChevronRight className="w-3.5 h-3.5 text-emerald-700 shrink-0" />}
                      </button>
                    )
                  })}
                </div>
              </div>
            )
          })}
        </nav>

        {/* Help & AI quick links */}
        <div className="px-2.5 py-2.5 border-t border-slate-200/70 space-y-1.5">
          <a
            href={DOCS_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="w-full flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg text-[13px] font-medium text-slate-600 hover:bg-slate-200/60 hover:text-slate-900 transition"
          >
            <span className="flex items-center gap-2.5 min-w-0">
              <BookOpen className="w-4 h-4 shrink-0 text-emerald-600" />
              <span className="truncate">Guida MiaASD</span>
            </span>
            <ExternalLink className="w-3.5 h-3.5 text-slate-400 shrink-0" />
          </a>
          <div className="px-2.5 pt-0.5">
            <div className="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400 mb-1">
              <Sparkles className="w-3 h-3 text-emerald-600" />
              <span>Chiedi aiuto all'AI</span>
            </div>
            <div className="grid grid-cols-2 gap-1.5">
              <a
                href={CHATGPT_HELP_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center justify-center gap-1 px-2 py-1 rounded-md text-[11px] font-semibold bg-white border border-slate-200 text-slate-700 hover:border-emerald-300 hover:text-emerald-800 transition"
              >
                ChatGPT
              </a>
              <a
                href={CLAUDE_HELP_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center justify-center gap-1 px-2 py-1 rounded-md text-[11px] font-semibold bg-white border border-slate-200 text-slate-700 hover:border-emerald-300 hover:text-emerald-800 transition"
              >
                Claude
              </a>
            </div>
          </div>
        </div>

        {/* User footer */}
        <div className="p-3 border-t border-slate-200/70 flex items-center justify-between gap-2">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="w-7 h-7 rounded-full bg-slate-900 text-white text-[11px] font-bold flex items-center justify-center shrink-0">
              {initials(me.user.name)}
            </div>
            <div className="min-w-0">
              <div className="truncate text-xs font-medium text-slate-800">{me.user.name}</div>
              <div className="text-[10px] uppercase tracking-wide text-slate-400">{me.user.role}</div>
            </div>
          </div>
          <button
            onClick={logout}
            title="Esci"
            className="text-slate-400 hover:text-red-600 p-1.5 rounded-lg hover:bg-slate-200/60 transition"
          >
            <LogOut className="w-4 h-4" />
          </button>
        </div>
      </aside>

      {/* Main content */}
      <div className="flex-1 flex flex-col min-w-0">
        {/* Clean minimalist topbar */}
        <header className="h-12 bg-white border-b border-slate-200/80 px-4 lg:px-6 flex items-center justify-between gap-3 sticky top-0 z-20 no-print">
          <div className="flex items-center gap-2.5 min-w-0">
            <button
              onClick={() => setMobileOpen(!mobileOpen)}
              className="lg:hidden p-1.5 rounded-lg text-slate-600 hover:bg-slate-100"
              title="Menu"
            >
              <Menu className="w-4 h-4" />
            </button>
            <button
              onClick={() => setSidebarOpen((v) => !v)}
              className="hidden lg:inline-flex p-1.5 rounded-lg text-slate-500 hover:bg-slate-100 hover:text-slate-800 transition"
              title="Mostra/nascondi barra laterale"
            >
              <PanelLeft className="w-4 h-4" />
            </button>
            <span className="text-sm font-semibold text-slate-800 truncate">
              {activeNavItem?.label || 'Dashboard'}
            </span>
          </div>

          <div className="flex items-center gap-2.5">
            {me.active_season?.name && (
              <span className="hidden sm:inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium bg-emerald-50 text-emerald-800 border border-emerald-200/70">
                Stagione {me.active_season.name}
              </span>
            )}
            <button
              onClick={() => {
                setCmdQuery('')
                setCmdOpen(true)
              }}
              className="lg:hidden p-1.5 rounded-lg text-slate-500 hover:bg-slate-100"
              title="Cerca"
            >
              <Search className="w-4 h-4" />
            </button>
          </div>
        </header>

        {showCloudBanner && (
          <div
            className={`px-6 py-2.5 text-xs flex flex-wrap items-center justify-between gap-2 border-b no-print ${
              cloudSub.status === 'trial' || cloudSub.billing_status === 'past_due'
                ? 'bg-amber-50 border-amber-200 text-amber-900'
                : 'bg-red-50 border-red-200 text-red-900'
            }`}
          >
            <span>
              {cloudSub.billing_status === 'past_due'
                ? 'Pagamento abbonamento MiaASD Cloud non riuscito: aggiorna la carta dal portale Stripe per evitare interruzioni.'
                : cloudSub.status === 'trial'
                  ? `Prova gratuita MiaASD Cloud: restano ${cloudSub.days_remaining} giorni (da ${formatEuro(cloudSub.pricing?.yearly_monthly_cents || 575)}/mese con piano annuale).`
                  : 'Abbonamento MiaASD Cloud scaduto o sospeso (modalità sola lettura; il backup resta sempre scaricabile).'}
            </span>
            {userRole === 'admin' && (
              <div className="flex items-center gap-2">
                {cloudSub.stripe_enabled && cloudSub.status !== 'active' && (
                  <>
                    <button
                      disabled={billingBusy}
                      onClick={() => startStripeCheckout('monthly')}
                      className="px-3 py-1 rounded bg-emerald-600 text-white font-medium hover:bg-emerald-700 disabled:opacity-50"
                    >
                      Mensile {formatEuro(cloudSub.pricing?.monthly_cents || 700)}
                    </button>
                    <button
                      disabled={billingBusy}
                      onClick={() => startStripeCheckout('yearly')}
                      className="px-3 py-1 rounded bg-slate-900 text-white font-medium hover:bg-slate-800 disabled:opacity-50"
                    >
                      Annuale {formatEuro(cloudSub.pricing?.yearly_cents || 6900)}
                    </button>
                  </>
                )}
                {cloudSub.has_customer && (
                  <button
                    disabled={billingBusy}
                    onClick={openStripePortal}
                    className="px-3 py-1 rounded bg-white border border-slate-300 text-slate-800 font-medium hover:bg-slate-50 disabled:opacity-50"
                  >
                    Fatturazione
                  </button>
                )}
                <button
                  onClick={() => {
                    setClubSubtab('billing')
                    setTab('club')
                  }}
                  className="px-3 py-1 rounded bg-white/80 border border-current/20 font-medium hover:bg-white"
                >
                  Dettagli piano
                </button>
              </div>
            )}
          </div>
        )}

        {globalNotice && (
          <div className="px-6 py-2.5 text-xs bg-emerald-50 border-b border-emerald-200 text-emerald-900 flex items-center justify-between no-print">
            <span>{globalNotice}</span>
            <button onClick={() => setGlobalNotice('')} className="font-semibold hover:underline">
              Chiudi
            </button>
          </div>
        )}

        {globalAlert && (
          <div className="px-6 py-2.5 text-xs bg-red-50 border-b border-red-200 text-red-800 flex items-center justify-between no-print">
            <span>{globalAlert}</span>
            <button onClick={() => setGlobalAlert('')} className="font-semibold hover:underline">
              Chiudi
            </button>
          </div>
        )}

        <main className="flex-1 p-5 lg:p-7 max-w-[1360px] w-full mx-auto">
          {safeTab === 'dashboard' && (
            <DashboardPage
              seasonName={me.active_season?.name || ''}
              canManageOnboarding={userRole === 'admin' || userRole === 'secretary'}
              onNavigate={(t, subtab) => {
                if (t === 'club' && subtab) {
                  setClubSubtab(subtab as ClubTab)
                }
                if (allowedNav.some((i) => i.id === t)) {
                  setTab(t)
                }
              }}
            />
          )}
          {safeTab === 'athletes' && (
            <AthletesPage seasonName={me.active_season?.name || ''} initialGroupFilter={athleteGroupFilter} />
          )}
          {safeTab === 'groups' && (
            <GroupsPage
              seasonName={me.active_season?.name || ''}
              onOpenAthletes={(groupId) => {
                setAthleteGroupFilter(groupId)
                setTab('athletes')
              }}
            />
          )}
          {safeTab === 'enroll' && <EnrollFormsPage />}
          {safeTab === 'finance' && <FinancePage />}
          {safeTab === 'documents' && <DocumentsPage onSeasonRenewed={bootstrap} />}
          {safeTab === 'calendar' && <CalendarPage />}
          {safeTab === 'governance' && <GovernancePage />}
          {safeTab === 'staff' && <StaffPage currentUserRole={me.user.role} />}
          {safeTab === 'club' && (
            <ClubSettingsPage
              onSeasonChanged={bootstrap}
              initialTab={clubSubtab}
              cloudSub={cloudSub}
              billingBusy={billingBusy}
              onStartStripeCheckout={startStripeCheckout}
              onOpenStripePortal={openStripePortal}
            />
          )}
        </main>
      </div>

      {/* Command Palette (⌘K) */}
      {cmdOpen && (
        <div
          onClick={() => setCmdOpen(false)}
          className="fixed inset-0 z-50 bg-slate-900/35 backdrop-blur-[1px] flex items-start justify-center pt-[14vh] px-4 no-print"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-lg bg-white rounded-2xl shadow-2xl border border-slate-200 overflow-hidden"
          >
            <div className="flex items-center gap-2.5 px-4 py-3 border-b border-slate-100">
              <Search className="w-4 h-4 text-slate-400 shrink-0" />
              <input
                autoFocus
                value={cmdQuery}
                onChange={(e) => setCmdQuery(e.target.value)}
                placeholder="Vai a una sezione o cerca un atleta..."
                className="flex-1 text-sm outline-none text-slate-900 placeholder:text-slate-400"
              />
              <button onClick={() => setCmdOpen(false)} className="text-slate-400 hover:text-slate-600 p-1">
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="max-h-80 overflow-y-auto p-2 space-y-2">
              <div>
                <div className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                  Sezioni
                </div>
                {filteredNavForCmd.length === 0 ? (
                  <div className="px-2.5 py-2 text-xs text-slate-400">Nessuna sezione corrispondente</div>
                ) : (
                  filteredNavForCmd.map((item) => {
                    const Icon = item.icon
                    return (
                      <button
                        key={item.id}
                        onClick={() => {
                          setTab(item.id)
                          setCmdOpen(false)
                        }}
                        className="w-full flex items-center gap-2.5 px-2.5 py-2 rounded-lg text-sm text-slate-700 hover:bg-emerald-50 hover:text-emerald-900 transition text-left"
                      >
                        <Icon className="w-4 h-4 text-slate-400" />
                        <span>{item.label}</span>
                      </button>
                    )
                  })
                )}
              </div>

              {cmdAthletes.length > 0 && (
                <div>
                  <div className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                    Atleti
                  </div>
                  {cmdAthletes.map((a) => (
                    <button
                      key={a.id}
                      onClick={() => {
                        setTab('athletes')
                        setCmdOpen(false)
                      }}
                      className="w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg text-sm text-slate-700 hover:bg-slate-100 transition text-left"
                    >
                      <span className="flex items-center gap-2.5">
                        <span className="w-6 h-6 rounded-full bg-slate-200 text-slate-700 text-[10px] font-bold flex items-center justify-center">
                          {initials(`${a.first_name} ${a.last_name}`)}
                        </span>
                        <span className="font-medium">
                          {a.last_name} {a.first_name}
                        </span>
                      </span>
                      <span className="text-xs text-slate-400">{a.email || a.guardian_email || ''}</span>
                    </button>
                  ))}
                </div>
              )}

              <div>
                <div className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                  Aiuto e documentazione
                </div>
                <a
                  href={DOCS_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  onClick={() => setCmdOpen(false)}
                  className="w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg text-sm text-slate-700 hover:bg-emerald-50 hover:text-emerald-900 transition"
                >
                  <span className="flex items-center gap-2.5">
                    <BookOpen className="w-4 h-4 text-emerald-600" />
                    <span>Apri Guida MiaASD</span>
                  </span>
                  <ExternalLink className="w-3.5 h-3.5 text-slate-400" />
                </a>
                <a
                  href={CHATGPT_HELP_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  onClick={() => setCmdOpen(false)}
                  className="w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg text-sm text-slate-700 hover:bg-emerald-50 hover:text-emerald-900 transition"
                >
                  <span className="flex items-center gap-2.5">
                    <Sparkles className="w-4 h-4 text-emerald-600" />
                    <span>Chiedi aiuto a ChatGPT</span>
                  </span>
                  <ExternalLink className="w-3.5 h-3.5 text-slate-400" />
                </a>
                <a
                  href={CLAUDE_HELP_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  onClick={() => setCmdOpen(false)}
                  className="w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg text-sm text-slate-700 hover:bg-emerald-50 hover:text-emerald-900 transition"
                >
                  <span className="flex items-center gap-2.5">
                    <Sparkles className="w-4 h-4 text-emerald-600" />
                    <span>Chiedi aiuto a Claude</span>
                  </span>
                  <ExternalLink className="w-3.5 h-3.5 text-slate-400" />
                </a>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
