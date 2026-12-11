import { useEffect, useState, type FormEvent } from 'react'
import { Plus, Trash2, UserPlus, Copy, Check, X, Shield } from 'lucide-react'
import {
  apiFetch,
  formatDateIT,
  type Group,
  type StaffMember,
  type UserAccount,
  type UserInvite,
} from '../lib/api'

const roleLabels: Record<string, string> = {
  admin: 'Amministratore',
  secretary: 'Segreteria',
  coach: 'Allenatore',
}

export function StaffPage({ currentUserRole }: { currentUserRole: string }) {
  const isAdmin = currentUserRole === 'admin'
  const [subtab, setSubtab] = useState<'technical' | 'managerial' | 'users'>('technical')
  const [staff, setStaff] = useState<StaffMember[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [users, setUsers] = useState<UserAccount[]>([])
  const [invites, setInvites] = useState<UserInvite[]>([])
  const [copiedToken, setCopiedToken] = useState('')

  const [showNewStaff, setShowNewStaff] = useState(false)
  const [staffForm, setStaffForm] = useState({
    category: 'technical' as 'technical' | 'managerial',
    first_name: '',
    last_name: '',
    tax_code: '',
    email: '',
    phone: '',
    role_title: '',
    qualification: '',
    qualification_expires_at: '',
    group_ids: [] as string[],
  })

  const [showInvite, setShowInvite] = useState(false)
  const [invForm, setInvForm] = useState({
    name: '',
    email: '',
    role: 'coach' as 'admin' | 'secretary' | 'coach',
    staff_id: '',
  })
  const [error, setError] = useState('')

  function load() {
    apiFetch<StaffMember[]>('/api/staff').then(setStaff).catch(() => {})
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
    if (isAdmin) {
      apiFetch<{ users: UserAccount[]; invites: UserInvite[] }>('/api/users')
        .then((res) => {
          setUsers(res.users || [])
          setInvites(res.invites || [])
        })
        .catch(() => {})
    }
  }

  useEffect(load, [isAdmin])

  async function createStaff(e: FormEvent) {
    e.preventDefault()
    setError('')
    try {
      await apiFetch('/api/staff', { method: 'POST', body: JSON.stringify(staffForm) })
      setShowNewStaff(false)
      setStaffForm({
        category: subtab === 'managerial' ? 'managerial' : 'technical',
        first_name: '',
        last_name: '',
        tax_code: '',
        email: '',
        phone: '',
        role_title: '',
        qualification: '',
        qualification_expires_at: '',
        group_ids: [],
      })
      load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Errore creazione staff')
    }
  }

  async function deleteStaff(id: string) {
    if (!confirm('Eliminare questo membro dello staff?')) return
    await apiFetch(`/api/staff/${id}`, { method: 'DELETE' })
    load()
  }

  async function createInvite(e: FormEvent) {
    e.preventDefault()
    setError('')
    try {
      await apiFetch('/api/users/invite', { method: 'POST', body: JSON.stringify(invForm) })
      setShowInvite(false)
      setInvForm({ name: '', email: '', role: 'coach', staff_id: '' })
      load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Errore invio invito')
    }
  }

  async function changeRole(uid: string, role: string) {
    await apiFetch(`/api/users/${uid}/role`, { method: 'PUT', body: JSON.stringify({ role }) })
    load()
  }

  async function deleteUser(uid: string) {
    if (!confirm('Eliminare questo account utente?')) return
    await apiFetch(`/api/users/${uid}`, { method: 'DELETE' })
    load()
  }

  async function revokeInvite(token: string) {
    await apiFetch(`/api/users/invites/${token}`, { method: 'DELETE' })
    load()
  }

  function copyInviteLink(inv: UserInvite) {
    const full = `${window.location.origin}${inv.invite_url}`
    navigator.clipboard.writeText(full)
    setCopiedToken(inv.token)
    setTimeout(() => setCopiedToken(''), 2000)
  }

  const groupNames = Object.fromEntries(groups.map((g) => [g.id, g.name]))
  const filteredStaff = staff.filter((s) => s.category === (subtab === 'managerial' ? 'managerial' : 'technical'))

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h2 className="text-2xl font-bold text-slate-900">Staff & Utenti</h2>
          <p className="text-sm text-slate-500">
            Staff tecnico (allenatori), dirigenti/consiglio e accesso multi-utente con permessi
          </p>
        </div>
        {isAdmin && (
          <div className="flex gap-2">
            {subtab !== 'users' ? (
              <button
                onClick={() => {
                  setStaffForm({
                    ...staffForm,
                    category: subtab === 'managerial' ? 'managerial' : 'technical',
                  })
                  setError('')
                  setShowNewStaff(true)
                }}
                className="inline-flex items-center gap-2 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium"
              >
                <Plus className="w-4 h-4" /> Aggiungi {subtab === 'managerial' ? 'dirigente' : 'tecnico'}
              </button>
            ) : (
              <button
                onClick={() => {
                  setError('')
                  setShowInvite(true)
                }}
                className="inline-flex items-center gap-2 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium"
              >
                <UserPlus className="w-4 h-4" /> Invita utente
              </button>
            )}
          </div>
        )}
      </div>

      {/* Subtabs */}
      <div className="flex gap-2 border-b border-slate-200 pb-2">
        <button
          onClick={() => setSubtab('technical')}
          className={`px-3 py-1.5 rounded-lg text-sm font-medium ${
            subtab === 'technical' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
          }`}
        >
          Staff Tecnico ({staff.filter((s) => s.category === 'technical').length})
        </button>
        <button
          onClick={() => setSubtab('managerial')}
          className={`px-3 py-1.5 rounded-lg text-sm font-medium ${
            subtab === 'managerial' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
          }`}
        >
          Dirigenti & Consiglio ({staff.filter((s) => s.category === 'managerial').length})
        </button>
        {isAdmin && (
          <button
            onClick={() => setSubtab('users')}
            className={`px-3 py-1.5 rounded-lg text-sm font-medium inline-flex items-center gap-1.5 ${
              subtab === 'users' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
            }`}
          >
            <Shield className="w-3.5 h-3.5" /> Utenti & Ruoli ({users.length})
          </button>
        )}
      </div>

      {/* Staff table */}
      {subtab !== 'users' && (
        <div className="bg-white rounded-xl border border-slate-200 overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50 text-slate-600 border-b border-slate-200">
              <tr>
                <th className="px-4 py-3 font-medium">Nome</th>
                <th className="px-4 py-3 font-medium">Ruolo / Qualifica</th>
                <th className="px-4 py-3 font-medium">Contatti</th>
                {subtab === 'technical' && <th className="px-4 py-3 font-medium">Gruppi assegnati</th>}
                {isAdmin && <th className="px-4 py-3 font-medium text-right">Azioni</th>}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filteredStaff.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-4 py-8 text-center text-slate-500">
                    Nessun membro registrato in questa sezione.
                  </td>
                </tr>
              ) : (
                filteredStaff.map((s) => (
                  <tr key={s.id} className="hover:bg-slate-50/70">
                    <td className="px-4 py-3">
                      <div className="font-medium text-slate-900">
                        {s.last_name} {s.first_name}
                      </div>
                      {s.tax_code && <div className="text-xs text-slate-500">C.F. {s.tax_code}</div>}
                    </td>
                    <td className="px-4 py-3">
                      <div className="text-slate-800">{s.role_title || '—'}</div>
                      {s.qualification && (
                        <div className="text-xs text-slate-500">
                          {s.qualification}
                          {s.qualification_expires_at && ` · Scad. ${formatDateIT(s.qualification_expires_at)}`}
                        </div>
                      )}
                    </td>
                    <td className="px-4 py-3 text-xs text-slate-600">
                      <div>{s.email || '—'}</div>
                      <div>{s.phone}</div>
                    </td>
                    {subtab === 'technical' && (
                      <td className="px-4 py-3">
                        <div className="flex flex-wrap gap-1">
                          {s.group_ids.length === 0 ? (
                            <span className="text-xs text-slate-400">—</span>
                          ) : (
                            s.group_ids.map((gid) => (
                              <span key={gid} className="px-2 py-0.5 rounded bg-slate-100 text-slate-700 text-xs">
                                {groupNames[gid] || 'Gruppo'}
                              </span>
                            ))
                          )}
                        </div>
                      </td>
                    )}
                    {isAdmin && (
                      <td className="px-4 py-3 text-right whitespace-nowrap">
                        {!s.user_id && s.email && (
                          <button
                            onClick={() => {
                              setInvForm({
                                name: `${s.first_name} ${s.last_name}`,
                                email: s.email,
                                role: s.category === 'technical' ? 'coach' : 'secretary',
                                staff_id: s.id,
                              })
                              setShowInvite(true)
                            }}
                            title="Invita come utente del gestionale"
                            className="p-1.5 text-slate-500 hover:text-emerald-700"
                          >
                            <UserPlus className="w-4 h-4" />
                          </button>
                        )}
                        <button
                          onClick={() => deleteStaff(s.id)}
                          title="Elimina"
                          className="p-1.5 text-slate-400 hover:text-red-600"
                        >
                          <Trash2 className="w-4 h-4" />
                        </button>
                      </td>
                    )}
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      )}

      {/* Users & Invites */}
      {subtab === 'users' && isAdmin && (
        <div className="space-y-6">
          <div className="bg-white rounded-xl border border-slate-200 overflow-x-auto">
            <table className="w-full text-sm text-left">
              <thead className="bg-slate-50 text-slate-600 border-b border-slate-200">
                <tr>
                  <th className="px-4 py-3 font-medium">Utente</th>
                  <th className="px-4 py-3 font-medium">Email</th>
                  <th className="px-4 py-3 font-medium">Ruolo</th>
                  <th className="px-4 py-3 font-medium text-right">Azioni</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {users.map((u) => (
                  <tr key={u.id}>
                    <td className="px-4 py-3 font-medium text-slate-900">{u.name}</td>
                    <td className="px-4 py-3 text-slate-600">{u.email}</td>
                    <td className="px-4 py-3">
                      <select
                        value={u.role}
                        onChange={(e) => changeRole(u.id, e.target.value)}
                        className="rounded-lg border border-slate-300 px-2.5 py-1 text-xs"
                      >
                        <option value="admin">Amministratore (accesso completo)</option>
                        <option value="secretary">Segreteria (anagrafiche + quote)</option>
                        <option value="coach">Allenatore (solo calendario + gruppi assegnati)</option>
                      </select>
                    </td>
                    <td className="px-4 py-3 text-right">
                      <button
                        onClick={() => deleteUser(u.id)}
                        className="p-1.5 text-slate-400 hover:text-red-600"
                        title="Elimina utente"
                      >
                        <Trash2 className="w-4 h-4" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {invites.length > 0 && (
            <div className="bg-white rounded-xl border border-slate-200 p-5 space-y-3">
              <h3 className="font-semibold text-slate-900 text-sm">Inviti in attesa</h3>
              <div className="space-y-2">
                {invites.map((inv) => (
                  <div
                    key={inv.token}
                    className="flex flex-wrap items-center justify-between gap-2 bg-slate-50 border border-slate-200 rounded-lg px-3 py-2 text-xs"
                  >
                    <div>
                      <span className="font-semibold text-slate-900">{inv.name}</span> ({inv.email}) ·{' '}
                      <span className="text-emerald-700 font-medium">{roleLabels[inv.role] || inv.role}</span>
                    </div>
                    <div className="flex items-center gap-2">
                      <button
                        onClick={() => copyInviteLink(inv)}
                        className="inline-flex items-center gap-1 bg-white border border-slate-300 hover:bg-slate-100 px-2.5 py-1 rounded text-xs"
                      >
                        {copiedToken === inv.token ? (
                          <>
                            <Check className="w-3.5 h-3.5 text-emerald-600" /> Copiato
                          </>
                        ) : (
                          <>
                            <Copy className="w-3.5 h-3.5" /> Copia link invito
                          </>
                        )}
                      </button>
                      <button
                        onClick={() => revokeInvite(inv.token)}
                        className="text-slate-400 hover:text-red-600 p-1"
                        title="Revoca invito"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}

      {/* New Staff Modal */}
      {showNewStaff && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50">
          <form
            onSubmit={createStaff}
            className="bg-white rounded-2xl max-w-lg w-full p-6 space-y-4 max-h-[90vh] overflow-y-auto"
          >
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-lg">
                Nuovo {staffForm.category === 'managerial' ? 'dirigente' : 'tecnico / allenatore'}
              </h3>
              <button type="button" onClick={() => setShowNewStaff(false)}>
                <X className="w-5 h-5 text-slate-400" />
              </button>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <input
                required
                placeholder="Nome *"
                value={staffForm.first_name}
                onChange={(e) => setStaffForm({ ...staffForm, first_name: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                required
                placeholder="Cognome *"
                value={staffForm.last_name}
                onChange={(e) => setStaffForm({ ...staffForm, last_name: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                placeholder="Codice Fiscale"
                value={staffForm.tax_code}
                onChange={(e) => setStaffForm({ ...staffForm, tax_code: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
              />
              <input
                placeholder={staffForm.category === 'managerial' ? 'Carica (es. Consigliere)' : 'Ruolo (es. Capo allenatore)'}
                value={staffForm.role_title}
                onChange={(e) => setStaffForm({ ...staffForm, role_title: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                type="email"
                placeholder="Email"
                value={staffForm.email}
                onChange={(e) => setStaffForm({ ...staffForm, email: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                placeholder="Telefono"
                value={staffForm.phone}
                onChange={(e) => setStaffForm({ ...staffForm, phone: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                placeholder="Qualifica / Brevetto (es. FIPAV 1° grado)"
                value={staffForm.qualification}
                onChange={(e) => setStaffForm({ ...staffForm, qualification: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <div>
                <input
                  type="date"
                  title="Scadenza qualifica"
                  value={staffForm.qualification_expires_at}
                  onChange={(e) => setStaffForm({ ...staffForm, qualification_expires_at: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                />
              </div>
            </div>

            {staffForm.category === 'technical' && groups.length > 0 && (
              <div className="pt-2 border-t border-slate-100">
                <p className="text-xs font-semibold text-slate-500 uppercase mb-2">Gruppi assegnati</p>
                <div className="flex flex-wrap gap-2">
                  {groups.map((g) => {
                    const active = staffForm.group_ids.includes(g.id)
                    return (
                      <button
                        type="button"
                        key={g.id}
                        onClick={() =>
                          setStaffForm({
                            ...staffForm,
                            group_ids: active
                              ? staffForm.group_ids.filter((id) => id !== g.id)
                              : [...staffForm.group_ids, g.id],
                          })
                        }
                        className={`px-2.5 py-1 rounded-lg text-xs border ${
                          active
                            ? 'bg-emerald-50 border-emerald-500 text-emerald-800 font-medium'
                            : 'border-slate-200 text-slate-600'
                        }`}
                      >
                        {g.name}
                      </button>
                    )
                  })}
                </div>
              </div>
            )}

            {error && <div className="text-xs text-red-600">{error}</div>}
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setShowNewStaff(false)} className="px-3 py-2 text-sm text-slate-600">
                Annulla
              </button>
              <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Salva</button>
            </div>
          </form>
        </div>
      )}

      {/* Invite User Modal */}
      {showInvite && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50">
          <form onSubmit={createInvite} className="bg-white rounded-2xl max-w-sm w-full p-6 space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-lg">Invita nuovo utente</h3>
              <button type="button" onClick={() => setShowInvite(false)}>
                <X className="w-5 h-5 text-slate-400" />
              </button>
            </div>
            <input
              required
              placeholder="Nome e cognome *"
              value={invForm.name}
              onChange={(e) => setInvForm({ ...invForm, name: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              type="email"
              required
              placeholder="Email *"
              value={invForm.email}
              onChange={(e) => setInvForm({ ...invForm, email: e.target.value })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <select
              value={invForm.role}
              onChange={(e) => setInvForm({ ...invForm, role: e.target.value as 'admin' | 'secretary' | 'coach' })}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              <option value="coach">Allenatore (calendario + presenze + gruppi assegnati)</option>
              <option value="secretary">Segreteria (anagrafiche + quote + calendario)</option>
              <option value="admin">Amministratore (accesso completo)</option>
            </select>
            {staff.length > 0 && (
              <select
                value={invForm.staff_id}
                onChange={(e) => setInvForm({ ...invForm, staff_id: e.target.value })}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Collega a membro staff (opzionale)</option>
                {staff.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.last_name} {s.first_name} ({s.category === 'technical' ? 'Tecnico' : 'Dirigente'})
                  </option>
                ))}
              </select>
            )}
            {error && <div className="text-xs text-red-600">{error}</div>}
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setShowInvite(false)} className="px-3 py-2 text-sm text-slate-600">
                Annulla
              </button>
              <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">
                Genera link invito
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}
