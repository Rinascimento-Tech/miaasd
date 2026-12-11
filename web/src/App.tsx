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
  ShieldCheck,
  Menu,
} from 'lucide-react'
import { apiFetch, type MeResponse } from './lib/api'
import { AcceptInvitePage, LoginPage, SetupPage } from './pages/AuthPages'
import { DashboardPage } from './pages/DashboardPage'
import { AthletesPage } from './pages/AthletesPage'
import { GroupsPage } from './pages/GroupsPage'
import { FinancePage } from './pages/FinancePage'
import { CalendarPage } from './pages/CalendarPage'
import { EnrollFormsPage, PublicEnrollPage } from './pages/EnrollPages'
import { ClubSettingsPage } from './pages/ClubSettingsPage'
import { StaffPage } from './pages/StaffPage'
import { DocumentsPage } from './pages/DocumentsPage'
import { GovernancePage, MemberPortalPage } from './pages/GovernancePage'

const navItems = [
  { id: 'dashboard', label: 'Dashboard', icon: LayoutDashboard, roles: ['admin', 'secretary', 'coach'] },
  { id: 'athletes', label: 'Atleti & Visite', icon: Users, roles: ['admin', 'secretary', 'coach'] },
  { id: 'groups', label: 'Gruppi / Squadre', icon: Layers, roles: ['admin', 'secretary', 'coach'] },
  { id: 'enroll', label: 'Iscrizioni online', icon: FileSignature, roles: ['admin', 'secretary'] },
  { id: 'finance', label: 'Quote & Ricevute', icon: Wallet, roles: ['admin', 'secretary'] },
  { id: 'documents', label: 'Moduli & Tesseramenti', icon: FileText, roles: ['admin', 'secretary'] },
  { id: 'calendar', label: 'Calendario & Presenze', icon: Calendar, roles: ['admin', 'secretary', 'coach'] },
  { id: 'governance', label: 'Bacheca & Governance', icon: Megaphone, roles: ['admin', 'secretary'] },
  { id: 'staff', label: 'Staff & Utenti', icon: UserCog, roles: ['admin', 'secretary'] },
  { id: 'club', label: 'Società & Backup', icon: Building2, roles: ['admin'] },
]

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

  const [loading, setLoading] = useState(true)
  const [needsSetup, setNeedsSetup] = useState(false)
  const [me, setMe] = useState<MeResponse | null>(null)
  const [tab, setTab] = useState('dashboard')
  const [mobileOpen, setMobileOpen] = useState(false)

  async function bootstrap() {
    setLoading(true)
    try {
      const st = await apiFetch<{ needs_setup: boolean }>('/api/status')
      setNeedsSetup(st.needs_setup)
      if (!st.needs_setup) {
        try {
          const m = await apiFetch<MeResponse>('/api/me')
          setMe(m)
        } catch {
          setMe(null)
        }
      }
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    bootstrap()
  }, [])

  async function logout() {
    await apiFetch('/api/logout', { method: 'POST' })
    setMe(null)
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

  return (
    <div className="min-h-screen flex bg-slate-50">
      {/* Sidebar */}
      <aside
        className={`fixed inset-y-0 left-0 z-40 w-64 bg-white border-r border-slate-200 flex flex-col transform transition lg:static lg:translate-x-0 no-print ${
          mobileOpen ? 'translate-x-0' : '-translate-x-full'
        }`}
      >
        <div className="p-5 border-b border-slate-100">
          <div className="flex items-center gap-2.5">
            <div className="w-8 h-8 rounded-lg bg-emerald-600 text-white flex items-center justify-center">
              <ShieldCheck className="w-5 h-5" />
            </div>
            <div className="min-w-0">
              <div className="font-bold text-slate-900 truncate">{me.org_name}</div>
              <div className="text-xs text-emerald-700 font-medium">
                Stagione {me.active_season?.name || '—'}
              </div>
            </div>
          </div>
        </div>

        <nav className="flex-1 p-3 space-y-1">
          {navItems
            .filter((item) => item.roles.includes(me.user.role || 'admin'))
            .map((item) => {
              const Icon = item.icon
              const active = tab === item.id
              return (
                <button
                  key={item.id}
                  onClick={() => {
                    setTab(item.id)
                    setMobileOpen(false)
                  }}
                  className={`w-full flex items-center gap-3 px-3 py-2 rounded-lg text-sm font-medium transition ${
                    active
                      ? 'bg-emerald-50 text-emerald-800'
                      : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900'
                  }`}
                >
                  <Icon className="w-4 h-4" />
                  {item.label}
                </button>
              )
            })}
        </nav>

        <div className="p-4 border-t border-slate-100 flex items-center justify-between text-xs text-slate-500">
          <div className="min-w-0">
            <div className="truncate font-medium text-slate-700">{me.user.name}</div>
            <div className="text-[11px] uppercase tracking-wide text-slate-400">{me.user.role}</div>
          </div>
          <button onClick={logout} title="Esci" className="text-slate-400 hover:text-red-600 p-1">
            <LogOut className="w-4 h-4" />
          </button>
        </div>
      </aside>

      {/* Main content */}
      <div className="flex-1 flex flex-col min-w-0">
        <header className="lg:hidden bg-white border-b border-slate-200 px-4 py-3 flex items-center justify-between no-print">
          <button onClick={() => setMobileOpen(!mobileOpen)} className="p-1 text-slate-700">
            <Menu className="w-5 h-5" />
          </button>
          <span className="font-bold text-slate-900 text-sm">{me.org_name}</span>
          <span className="text-xs text-emerald-700">{me.active_season?.name}</span>
        </header>

        <main className="flex-1 p-6 lg:p-8 max-w-6xl w-full mx-auto">
          {tab === 'dashboard' && <DashboardPage onNavigate={setTab} />}
          {tab === 'athletes' && <AthletesPage />}
          {tab === 'groups' && <GroupsPage />}
          {tab === 'enroll' && <EnrollFormsPage />}
          {tab === 'finance' && <FinancePage />}
          {tab === 'documents' && <DocumentsPage onSeasonRenewed={bootstrap} />}
          {tab === 'calendar' && <CalendarPage />}
          {tab === 'governance' && <GovernancePage />}
          {tab === 'staff' && <StaffPage currentUserRole={me.user.role} />}
          {tab === 'club' && <ClubSettingsPage onSeasonChanged={bootstrap} />}
        </main>
      </div>
    </div>
  )
}
