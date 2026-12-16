import { useEffect, useState, type FormEvent } from 'react'
import {
  Plus,
  Receipt as ReceiptIcon,
  Printer,
  X,
  CheckCircle2,
  Download,
  Trash2,
  Layers,
  Wallet as WalletIcon,
  FileSpreadsheet,
  Link2,
  MessageCircle,
} from 'lucide-react'
import { apiFetch, formatDateIT, formatEuro, type Athlete, type Group, type Order, type Receipt } from '../lib/api'
import {
  buildWaMeUrl,
  DEFAULT_WHATSAPP_TEMPLATES,
  fetchWhatsAppTemplates,
  renderWhatsAppTemplate,
  type WhatsAppTemplates,
} from '../lib/whatsapp'

const statusBadge = {
  paid: 'bg-emerald-100 text-emerald-700',
  partial: 'bg-amber-100 text-amber-700',
  unpaid: 'bg-red-100 text-red-700',
}

const statusLabel = {
  paid: 'Saldato',
  partial: 'Parziale',
  unpaid: 'Da incassare',
}

const CATEGORIES = [
  ['A.01', 'A.01 — Quote associative e tesseramenti'],
  ['A.02', 'A.02 — Quote di frequenza / corsi'],
  ['A.03', 'A.03 — Contributi privati e donazioni'],
  ['A.04', 'A.04 — Contributi pubblici'],
  ['A.05', 'A.05 — Sponsorizzazioni e pubblicità'],
  ['A.06', 'A.06 — Gare, manifestazioni e camp'],
  ['A.07', 'A.07 — Altri proventi istituzionali'],
  ['B.01', 'B.01 — Affitti palestre e impianti'],
  ['B.02', 'B.02 — Compensi istruttori e collaboratori'],
  ['B.03', 'B.03 — Rimborsi spese e trasferte'],
  ['B.04', 'B.04 — Tesseramenti federali e gare'],
  ['B.05', 'B.05 — Materiale sportivo e divise'],
  ['B.06', 'B.06 — Utenze e manutenzione'],
  ['B.07', 'B.07 — Assicurazioni e visite mediche'],
  ['B.08', 'B.08 — Consulenze e servizi bancari'],
  ['B.09', 'B.09 — Comunicazione e software'],
  ['B.10', 'B.10 — Spese manifestazioni ed eventi'],
  ['B.11', 'B.11 — Altri oneri generali'],
]

interface FeeTemplate {
  id: string
  group_id: string
  group_name: string
  name: string
  total_cents: number
  installments: { label: string; amount_cents: number; due_date: string }[]
}

interface DiscountItem {
  id: string
  name: string
  kind: 'fixed' | 'percent'
  value: number
}

interface PackageItem {
  id: string
  name: string
  kind: 'entries' | 'period'
  duration_days: number
  total_entries: number
  price_cents: number
}

interface AthletePkg {
  id: string
  athlete_name: string
  package_name: string
  package_kind: string
  remaining_entries: number
  expires_at: string
  status: string
}

interface WalletItem {
  id: string
  name: string
  kind: string
  current_balance_cents: number
  iban: string
}

interface PartnerItem {
  id: string
  name: string
  kind: string
  vat_number: string
}

interface LedgerItem {
  id: string
  entry_date: string
  entry_type: 'income' | 'expense' | 'transfer'
  category: string
  description: string
  wallet_name: string
  transfer_wallet_name: string
  partner_name: string
  amount_cents: number
  vat_rate: number
  vat_cents: number
  method: string
  receipt_number: string
}

interface Tax730SummaryRow {
  athlete_id: string
  athlete_name: string
  athlete_tax_code: string
  guardian_name: string
  payments_count: number
  total_cents: number
}

interface Tax730Cert {
  year: number
  athlete_name: string
  athlete_tax_code: string
  guardian_name: string
  guardian_tax_code: string
  total_cents: number
  payments: { receipt_number: string; paid_at: string; method: string; order_title: string; amount_cents: number }[]
  club: Receipt['club']
}

export function FinancePage() {
  const [subtab, setSubtab] = useState<'orders' | 'plans' | 'accounting' | 'reports'>('orders')
  const [copiedPayOrderId, setCopiedPayOrderId] = useState('')
  const [orders, setOrders] = useState<Order[]>([])
  const [athletes, setAthletes] = useState<Athlete[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [feeTemplates, setFeeTemplates] = useState<FeeTemplate[]>([])
  const [discounts, setDiscounts] = useState<DiscountItem[]>([])
  const [packages, setPackages] = useState<PackageItem[]>([])
  const [athletePackages, setAthletePackages] = useState<AthletePkg[]>([])
  const [wallets, setWallets] = useState<WalletItem[]>([])
  const [partners, setPartners] = useState<PartnerItem[]>([])
  const [ledger, setLedger] = useState<LedgerItem[]>([])
  const [year, setYear] = useState(String(new Date().getFullYear()))
  const [tax730Rows, setTax730Rows] = useState<Tax730SummaryRow[]>([])
  const [tax730Cert, setTax730Cert] = useState<Tax730Cert | null>(null)
  const [receiptCfg, setReceiptCfg] = useState({ receipt_prefix: '', receipt_start_number: 1, receipt_yearly_reset: true })

  // Modals
  const [showNew, setShowNew] = useState(false)
  const [payOrder, setPayOrder] = useState<Order | null>(null)
  const [receipt, setReceipt] = useState<Receipt | null>(null)
  const [waTpl, setWaTpl] = useState<WhatsAppTemplates>(DEFAULT_WHATSAPP_TEMPLATES)

  useEffect(() => {
    fetchWhatsAppTemplates().then(setWaTpl).catch(() => {})
  }, [])

  // New order form
  const [athleteId, setAthleteId] = useState('')
  const [title, setTitle] = useState('Quota iscrizione annuale')
  const [amountEuro, setAmountEuro] = useState('250')
  const [dueDate, setDueDate] = useState('')
  const [discountId, setDiscountId] = useState('')

  // Payment form
  const [payEuro, setPayEuro] = useState('')
  const [payMethod, setPayMethod] = useState('bonifico')
  const [payDate, setPayDate] = useState(new Date().toISOString().slice(0, 10))
  const [payWalletId, setPayWalletId] = useState('')

  // Fee template form
  const [tplName, setTplName] = useState('')
  const [tplGroupId, setTplGroupId] = useState('')
  const [tplInst1, setTplInst1] = useState({ label: '1ª Rata (Settembre)', euro: '150', due: '' })
  const [tplInst2, setTplInst2] = useState({ label: '2ª Rata (Gennaio)', euro: '150', due: '' })

  // Discount & package forms
  const [discName, setDiscName] = useState('')
  const [discKind, setDiscKind] = useState<'fixed' | 'percent'>('percent')
  const [discVal, setDiscVal] = useState('10')
  const [pkgName, setPkgName] = useState('')
  const [pkgKind, setPkgKind] = useState<'entries' | 'period'>('entries')
  const [pkgCount, setPkgCount] = useState('10')
  const [pkgPrice, setPkgPrice] = useState('100')

  // Wallet, partner & ledger forms
  const [walletName, setWalletName] = useState('')
  const [walletKind, setWalletKind] = useState<'bank' | 'cash' | 'card'>('bank')
  const [partnerName, setPartnerName] = useState('')
  const [ledgerType, setLedgerType] = useState<'income' | 'expense' | 'transfer'>('expense')
  const [ledgerCat, setLedgerCat] = useState('B.01')
  const [ledgerDesc, setLedgerDesc] = useState('')
  const [ledgerEuro, setLedgerEuro] = useState('')
  const [ledgerVat, setLedgerVat] = useState('0')
  const [ledgerWallet, setLedgerWallet] = useState('')
  const [ledgerTargetWallet, setLedgerTargetWallet] = useState('')
  const [ledgerPartner, setLedgerPartner] = useState('')
  const [ledgerDate, setLedgerDate] = useState(new Date().toISOString().slice(0, 10))
  const [reportWalletId, setReportWalletId] = useState('')

  function load() {
    apiFetch<Order[]>('/api/orders').then(setOrders).catch(() => {})
    apiFetch<Athlete[]>('/api/athletes').then(setAthletes).catch(() => {})
    apiFetch<Group[]>('/api/groups').then(setGroups).catch(() => {})
    apiFetch<FeeTemplate[]>('/api/fee-templates').then(setFeeTemplates).catch(() => {})
    apiFetch<DiscountItem[]>('/api/discounts').then(setDiscounts).catch(() => {})
    apiFetch<PackageItem[]>('/api/packages').then(setPackages).catch(() => {})
    apiFetch<AthletePkg[]>('/api/athlete-packages').then(setAthletePackages).catch(() => {})
    apiFetch<WalletItem[]>('/api/wallets').then(setWallets).catch(() => {})
    apiFetch<PartnerItem[]>('/api/partners').then(setPartners).catch(() => {})
    apiFetch<LedgerItem[]>(`/api/ledger?year=${year}`).then(setLedger).catch(() => {})
    apiFetch<Tax730SummaryRow[]>(`/api/finance/730?year=${year}`).then(setTax730Rows).catch(() => {})
    apiFetch<typeof receiptCfg>('/api/finance/receipt-settings').then(setReceiptCfg).catch(() => {})
  }
  useEffect(load, [year])

  async function createOrder(e: FormEvent) {
    e.preventDefault()
    const cents = Math.round(parseFloat(amountEuro.replace(',', '.')) * 100)
    await apiFetch('/api/orders', {
      method: 'POST',
      body: JSON.stringify({ athlete_id: athleteId, title, amount_cents: cents, due_date: dueDate, discount_id: discountId }),
    })
    setShowNew(false)
    load()
  }

  async function recordPayment(e: FormEvent) {
    e.preventDefault()
    if (!payOrder) return
    const cents = Math.round(parseFloat(payEuro.replace(',', '.')) * 100)
    await apiFetch(`/api/orders/${payOrder.id}/payments`, {
      method: 'POST',
      body: JSON.stringify({ amount_cents: cents, method: payMethod, paid_at: payDate, wallet_id: payWalletId }),
    })
    setPayOrder(null)
    load()
  }

  async function openReceipt(txId: string) {
    const r = await apiFetch<Receipt>(`/api/receipts/${txId}`)
    setReceipt(r)
  }

  async function createFeeTemplate(e: FormEvent) {
    e.preventDefault()
    const installments = [tplInst1, tplInst2]
      .filter((x) => parseFloat(x.euro) > 0)
      .map((x) => ({ label: x.label, amount_cents: Math.round(parseFloat(x.euro) * 100), due_date: x.due }))
    await apiFetch('/api/fee-templates', {
      method: 'POST',
      body: JSON.stringify({ name: tplName, group_id: tplGroupId, installments }),
    })
    setTplName('')
    load()
  }

  async function assignTemplate(tpl: FeeTemplate) {
    const res = await apiFetch<{ athletes_count: number; orders_created: number }>(`/api/fee-templates/${tpl.id}/assign`, {
      method: 'POST',
      body: JSON.stringify({ group_id: tpl.group_id }),
    })
    alert(`Create ${res.orders_created} quote per ${res.athletes_count} atleti del gruppo.`)
    load()
  }

  async function createDiscount(e: FormEvent) {
    e.preventDefault()
    const v = discKind === 'fixed' ? Math.round(parseFloat(discVal) * 100) : parseInt(discVal, 10)
    await apiFetch('/api/discounts', { method: 'POST', body: JSON.stringify({ name: discName, kind: discKind, value: v }) })
    setDiscName('')
    load()
  }

  async function createPackage(e: FormEvent) {
    e.preventDefault()
    const price = Math.round(parseFloat(pkgPrice) * 100)
    const n = parseInt(pkgCount, 10) || 10
    await apiFetch('/api/packages', {
      method: 'POST',
      body: JSON.stringify({
        name: pkgName,
        kind: pkgKind,
        total_entries: pkgKind === 'entries' ? n : 0,
        duration_days: pkgKind === 'period' ? n : 0,
        price_cents: price,
      }),
    })
    setPkgName('')
    load()
  }

  async function createWallet(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/wallets', { method: 'POST', body: JSON.stringify({ name: walletName, kind: walletKind }) })
    setWalletName('')
    load()
  }

  async function createPartner(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/partners', { method: 'POST', body: JSON.stringify({ name: partnerName, kind: 'supplier' }) })
    setPartnerName('')
    load()
  }

  async function createLedger(e: FormEvent) {
    e.preventDefault()
    const cents = Math.round(parseFloat(ledgerEuro.replace(',', '.')) * 100)
    await apiFetch('/api/ledger', {
      method: 'POST',
      body: JSON.stringify({
        wallet_id: ledgerWallet,
        transfer_wallet_id: ledgerType === 'transfer' ? ledgerTargetWallet : '',
        partner_id: ledgerPartner,
        entry_type: ledgerType,
        category: ledgerType === 'transfer' ? 'GIROCONTO' : ledgerCat,
        description: ledgerDesc,
        amount_cents: cents,
        vat_rate: parseInt(ledgerVat, 10) || 0,
        entry_date: ledgerDate,
        issue_receipt: ledgerType !== 'transfer',
      }),
    })
    setLedgerDesc('')
    setLedgerEuro('')
    load()
  }

  async function saveReceiptCfg(e: FormEvent) {
    e.preventDefault()
    await apiFetch('/api/finance/receipt-settings', { method: 'PUT', body: JSON.stringify(receiptCfg) })
    alert('Impostazioni numerazione salvate')
  }

  async function open730Cert(aid: string) {
    const cert = await apiFetch<Tax730Cert>(`/api/finance/730/${aid}?year=${year}`)
    setTax730Cert(cert)
  }

  async function copyPaymentLink(orderId: string) {
    const res = await apiFetch<{ pay_url: string }>(`/api/orders/${orderId}/payment-link`, { method: 'POST' })
    const fullURL = `${window.location.origin}${res.pay_url}`
    await navigator.clipboard?.writeText(fullURL).catch(() => {})
    setCopiedPayOrderId(orderId)
    setTimeout(() => setCopiedPayOrderId((cur) => (cur === orderId ? '' : cur)), 2500)
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4 no-print">
        <div>
          <h2 className="text-2xl font-bold text-slate-900">Finanza, Contabilità & 730</h2>
          <p className="text-sm text-slate-500">
            Quote, rate di gruppo, pacchetti, conti/cassa, prima nota A.01–B.11, 730 cumulativo e report fiscali
          </p>
        </div>
        <button
          onClick={() => setShowNew(true)}
          className="inline-flex items-center gap-2 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium"
        >
          <Plus className="w-4 h-4" /> Nuova quota
        </button>
      </div>

      {/* Subtabs */}
      <div className="flex flex-wrap gap-2 border-b border-slate-200 pb-2 no-print">
        {[
          ['orders', 'Quote & Ricevute', ReceiptIcon],
          ['plans', 'Rate, Pacchetti & Sconti', Layers],
          ['accounting', 'Conti & Prima Nota', WalletIcon],
          ['reports', '730 & Report Fiscali', FileSpreadsheet],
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

      {/* TAB 1: ORDERS */}
      {subtab === 'orders' && (
        <div className="bg-white rounded-xl border border-slate-200 overflow-x-auto no-print">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50 text-slate-600 border-b border-slate-200">
              <tr>
                <th className="px-4 py-3 font-medium">Atleta</th>
                <th className="px-4 py-3 font-medium">Causale</th>
                <th className="px-4 py-3 font-medium">Totale / Incassato</th>
                <th className="px-4 py-3 font-medium">Stato</th>
                <th className="px-4 py-3 font-medium text-right">Azioni / Ricevute</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {orders.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-4 py-8 text-center text-slate-500">
                    Nessuna quota registrata per questa stagione.
                  </td>
                </tr>
              ) : (
                orders.map((o) => {
                  const remCents = Math.max(0, o.amount_cents - o.paid_cents)
                  const waUrl =
                    o.status !== 'paid' && o.athlete_phone
                      ? buildWaMeUrl(
                          o.athlete_phone,
                          renderWhatsAppTemplate(waTpl.fee_body, {
                            athlete_name: o.athlete_name,
                            club_name: waTpl.club_name || 'la società',
                            order_title: o.title,
                            amount: formatEuro(remCents),
                            due_date: o.due_date ? formatDateIT(o.due_date) : 'da definire',
                          }),
                          waTpl.default_country_code
                        )
                      : null
                  return (
                    <tr key={o.id}>
                      <td className="px-4 py-3 font-medium text-slate-900">{o.athlete_name}</td>
                      <td className="px-4 py-3">
                        <div>{o.title}</div>
                        {o.due_date && <div className="text-xs text-slate-500">Scad. {formatDateIT(o.due_date)}</div>}
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-medium">{formatEuro(o.amount_cents)}</div>
                        <div className="text-xs text-emerald-700">Incassato: {formatEuro(o.paid_cents)}</div>
                      </td>
                      <td className="px-4 py-3">
                        <span className={`px-2 py-0.5 rounded-full text-xs font-medium ${statusBadge[o.status]}`}>
                          {statusLabel[o.status]}
                        </span>
                      </td>
                      <td className="px-4 py-3 text-right space-x-2 whitespace-nowrap">
                        {o.status !== 'paid' && (
                          <>
                            {waUrl && (
                              <a
                                href={waUrl}
                                target="_blank"
                                rel="noreferrer"
                                title="Invia promemoria quota su WhatsApp"
                                className="inline-flex items-center gap-1 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-2.5 py-1 rounded-lg text-xs font-medium"
                              >
                                <MessageCircle className="w-3.5 h-3.5" /> WhatsApp
                              </a>
                            )}
                            <button
                              onClick={() => copyPaymentLink(o.id)}
                              title="Genera e copia link di pagamento Stripe"
                              className="inline-flex items-center gap-1 bg-indigo-50 hover:bg-indigo-100 text-indigo-800 px-2.5 py-1 rounded-lg text-xs font-medium"
                            >
                              <Link2 className="w-3.5 h-3.5" /> {copiedPayOrderId === o.id ? 'Link copiato!' : 'Link paga'}
                            </button>
                            <button
                              onClick={() => {
                                setPayOrder(o)
                                setPayEuro(String((o.amount_cents - o.paid_cents) / 100))
                              }}
                              className="inline-flex items-center gap-1 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-2.5 py-1 rounded-lg text-xs font-medium"
                            >
                              <CheckCircle2 className="w-3.5 h-3.5" /> Incassa
                            </button>
                          </>
                        )}
                        {o.transactions.map((tx) => (
                          <button
                            key={tx.id}
                            onClick={() => openReceipt(tx.id)}
                            title={tx.external_ref ? `Stripe: ${tx.external_ref}` : undefined}
                            className="inline-flex items-center gap-1 bg-slate-100 hover:bg-slate-200 text-slate-700 px-2.5 py-1 rounded-lg text-xs"
                          >
                            <ReceiptIcon className="w-3.5 h-3.5" /> {tx.receipt_number}
                            {tx.external_provider === 'stripe' && (
                              <span className="text-[10px] font-semibold text-indigo-700">Stripe</span>
                            )}
                          </button>
                        ))}
                      </td>
                    </tr>
                  )
                })
              )}
            </tbody>
          </table>
        </div>
      )}

      {/* TAB 2: PLANS, PACKAGES, DISCOUNTS (#9) */}
      {subtab === 'plans' && (
        <div className="space-y-6 no-print">
          <div className="bg-white rounded-xl border border-slate-200 p-5 space-y-4">
            <h3 className="font-semibold text-slate-900">Piani quota a rate per gruppo</h3>
            <form onSubmit={createFeeTemplate} className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <input
                required
                placeholder="Nome piano (es. Stagione U14)"
                value={tplName}
                onChange={(e) => setTplName(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <select
                value={tplGroupId}
                onChange={(e) => setTplGroupId(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Gruppo di default...</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
              <button className="bg-emerald-600 text-white rounded-lg px-4 py-2 text-sm font-medium">Crea piano</button>
              <input
                placeholder="Etichetta 1ª rata"
                value={tplInst1.label}
                onChange={(e) => setTplInst1({ ...tplInst1, label: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
              />
              <input
                type="number"
                placeholder="Importo 1ª rata (€)"
                value={tplInst1.euro}
                onChange={(e) => setTplInst1({ ...tplInst1, euro: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
              />
              <input
                type="date"
                value={tplInst1.due}
                onChange={(e) => setTplInst1({ ...tplInst1, due: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
              />
              <input
                placeholder="Etichetta 2ª rata (opz.)"
                value={tplInst2.label}
                onChange={(e) => setTplInst2({ ...tplInst2, label: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
              />
              <input
                type="number"
                placeholder="Importo 2ª rata (€)"
                value={tplInst2.euro}
                onChange={(e) => setTplInst2({ ...tplInst2, euro: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
              />
              <input
                type="date"
                value={tplInst2.due}
                onChange={(e) => setTplInst2({ ...tplInst2, due: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
              />
            </form>
            <div className="space-y-2">
              {feeTemplates.map((ft) => (
                <div key={ft.id} className="flex flex-wrap items-center justify-between gap-2 bg-slate-50 border border-slate-200 rounded-lg px-4 py-2.5 text-sm">
                  <div>
                    <span className="font-semibold">{ft.name}</span> · {formatEuro(ft.total_cents)} ({ft.installments.length} rate)
                    {ft.group_name && <span className="text-xs text-slate-500"> · Gruppo {ft.group_name}</span>}
                  </div>
                  <div className="flex gap-2">
                    {ft.group_id && (
                      <button
                        onClick={() => assignTemplate(ft)}
                        className="bg-emerald-600 hover:bg-emerald-700 text-white px-3 py-1 rounded-lg text-xs font-medium"
                      >
                        Assegna a tutto il gruppo
                      </button>
                    )}
                    <button
                      onClick={() => apiFetch(`/api/fee-templates/${ft.id}`, { method: 'DELETE' }).then(load)}
                      className="text-slate-400 hover:text-red-600 p-1"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </div>

          <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
            {/* Packages */}
            <div className="bg-white rounded-xl border border-slate-200 p-5 space-y-3">
              <h3 className="font-semibold text-slate-900">Pacchetti ingressi & Abbonamenti</h3>
              <form onSubmit={createPackage} className="grid grid-cols-2 gap-2">
                <input
                  required
                  placeholder="Nome (es. 10 ingressi)"
                  value={pkgName}
                  onChange={(e) => setPkgName(e.target.value)}
                  className="col-span-2 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                />
                <select
                  value={pkgKind}
                  onChange={(e) => setPkgKind(e.target.value as 'entries' | 'period')}
                  className="rounded-lg border border-slate-300 px-2 py-1.5 text-xs"
                >
                  <option value="entries">A ingressi (lezioni)</option>
                  <option value="period">A periodo (giorni)</option>
                </select>
                <input
                  type="number"
                  placeholder={pkgKind === 'entries' ? 'N. ingressi' : 'Giorni'}
                  value={pkgCount}
                  onChange={(e) => setPkgCount(e.target.value)}
                  className="rounded-lg border border-slate-300 px-2 py-1.5 text-xs"
                />
                <input
                  type="number"
                  placeholder="Prezzo (€)"
                  value={pkgPrice}
                  onChange={(e) => setPkgPrice(e.target.value)}
                  className="rounded-lg border border-slate-300 px-2 py-1.5 text-xs"
                />
                <button className="bg-slate-900 text-white rounded-lg px-3 py-1.5 text-xs font-medium">Aggiungi</button>
              </form>
              <div className="space-y-1.5 text-xs">
                {packages.map((pk) => (
                  <div key={pk.id} className="flex justify-between items-center bg-slate-50 px-3 py-2 rounded-lg">
                    <span>
                      <strong>{pk.name}</strong> ·{' '}
                      {pk.kind === 'entries' ? `${pk.total_entries} ingressi` : `${pk.duration_days} giorni`} ·{' '}
                      {formatEuro(pk.price_cents)}
                    </span>
                    <button onClick={() => apiFetch(`/api/packages/${pk.id}`, { method: 'DELETE' }).then(load)} className="text-slate-400 hover:text-red-600">
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                ))}
                {athletePackages.map((ap) => (
                  <div key={ap.id} className="flex justify-between items-center border border-slate-200 px-3 py-2 rounded-lg">
                    <span>
                      {ap.athlete_name} — {ap.package_name} ({ap.remaining_entries} residui)
                    </span>
                    {ap.package_kind === 'entries' && ap.remaining_entries > 0 && (
                      <button
                        onClick={() => apiFetch(`/api/athlete-packages/${ap.id}/consume`, { method: 'POST' }).then(load)}
                        className="bg-emerald-100 text-emerald-800 px-2 py-0.5 rounded font-medium"
                      >
                        -1 ingresso
                      </button>
                    )}
                  </div>
                ))}
              </div>
            </div>

            {/* Discounts */}
            <div className="bg-white rounded-xl border border-slate-200 p-5 space-y-3">
              <h3 className="font-semibold text-slate-900">Sconti riutilizzabili</h3>
              <form onSubmit={createDiscount} className="grid grid-cols-2 gap-2">
                <input
                  required
                  placeholder="Nome (es. Sconto fratelli)"
                  value={discName}
                  onChange={(e) => setDiscName(e.target.value)}
                  className="col-span-2 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
                />
                <select
                  value={discKind}
                  onChange={(e) => setDiscKind(e.target.value as 'fixed' | 'percent')}
                  className="rounded-lg border border-slate-300 px-2 py-1.5 text-xs"
                >
                  <option value="percent">Percentuale (%)</option>
                  <option value="fixed">Importo fisso (€)</option>
                </select>
                <input
                  type="number"
                  value={discVal}
                  onChange={(e) => setDiscVal(e.target.value)}
                  className="rounded-lg border border-slate-300 px-2 py-1.5 text-xs"
                />
                <button className="col-span-2 bg-slate-900 text-white rounded-lg px-3 py-1.5 text-xs font-medium">
                  Crea sconto
                </button>
              </form>
              <div className="space-y-1.5 text-xs">
                {discounts.map((d) => (
                  <div key={d.id} className="flex justify-between items-center bg-slate-50 px-3 py-2 rounded-lg">
                    <span>
                      <strong>{d.name}</strong> — {d.kind === 'percent' ? `${d.value}%` : formatEuro(d.value)}
                    </span>
                    <button onClick={() => apiFetch(`/api/discounts/${d.id}`, { method: 'DELETE' }).then(load)} className="text-slate-400 hover:text-red-600">
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* TAB 3: WALLETS, PARTNERS, LEDGER (#10) */}
      {subtab === 'accounting' && (
        <div className="space-y-6 no-print">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            {wallets.map((w) => (
              <div key={w.id} className="bg-white rounded-xl border border-slate-200 p-4">
                <div className="text-xs uppercase text-slate-500">{w.kind}</div>
                <div className="font-semibold text-slate-900">{w.name}</div>
                <div className="text-xl font-bold text-emerald-700 mt-1">{formatEuro(w.current_balance_cents)}</div>
              </div>
            ))}
          </div>

          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            <form onSubmit={createWallet} className="bg-white rounded-xl border border-slate-200 p-4 flex gap-2">
              <input
                required
                placeholder="Nuovo conto / cassa (es. Conto Banca)"
                value={walletName}
                onChange={(e) => setWalletName(e.target.value)}
                className="flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
              <select
                value={walletKind}
                onChange={(e) => setWalletKind(e.target.value as 'bank' | 'cash' | 'card')}
                className="rounded-lg border border-slate-300 px-2 py-1.5 text-xs"
              >
                <option value="bank">Banca</option>
                <option value="cash">Cassa</option>
                <option value="card">Carta</option>
              </select>
              <button className="bg-slate-900 text-white px-3 py-1.5 rounded-lg text-xs font-medium">Aggiungi</button>
            </form>

            <form onSubmit={createPartner} className="bg-white rounded-xl border border-slate-200 p-4 flex gap-2">
              <input
                required
                placeholder="Nuovo fornitore / sponsor"
                value={partnerName}
                onChange={(e) => setPartnerName(e.target.value)}
                className="flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
              <button className="bg-slate-900 text-white px-3 py-1.5 rounded-lg text-xs font-medium">Aggiungi</button>
            </form>
          </div>

          <form onSubmit={createLedger} className="bg-white rounded-xl border border-slate-200 p-5 space-y-3">
            <h3 className="font-semibold text-slate-900">Registra movimento (Entrata, Spesa o Giroconto)</h3>
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
              <select
                value={ledgerType}
                onChange={(e) => setLedgerType(e.target.value as 'income' | 'expense' | 'transfer')}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="expense">Uscita / Spesa</option>
                <option value="income">Entrata generica</option>
                <option value="transfer">Giroconto tra conti</option>
              </select>
              <input
                required
                placeholder="Descrizione *"
                value={ledgerDesc}
                onChange={(e) => setLedgerDesc(e.target.value)}
                className="sm:col-span-2 rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                required
                type="number"
                step="0.01"
                placeholder="Importo (€) *"
                value={ledgerEuro}
                onChange={(e) => setLedgerEuro(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              {ledgerType !== 'transfer' ? (
                <select
                  value={ledgerCat}
                  onChange={(e) => setLedgerCat(e.target.value)}
                  className="sm:col-span-2 rounded-lg border border-slate-300 px-3 py-2 text-xs"
                >
                  {CATEGORIES.map(([c, lbl]) => (
                    <option key={c} value={c}>
                      {lbl}
                    </option>
                  ))}
                </select>
              ) : (
                <select
                  required
                  value={ledgerTargetWallet}
                  onChange={(e) => setLedgerTargetWallet(e.target.value)}
                  className="sm:col-span-2 rounded-lg border border-slate-300 px-3 py-2 text-sm"
                >
                  <option value="">Conto destinazione *</option>
                  {wallets.map((w) => (
                    <option key={w.id} value={w.id}>
                      {w.name}
                    </option>
                  ))}
                </select>
              )}
              <select
                value={ledgerWallet}
                onChange={(e) => setLedgerWallet(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Conto / Cassa</option>
                {wallets.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                  </option>
                ))}
              </select>
              <input
                type="date"
                value={ledgerDate}
                onChange={(e) => setLedgerDate(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <select
                value={ledgerPartner}
                onChange={(e) => setLedgerPartner(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Fornitore / Sponsor (opz.)</option>
                {partners.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
              <select
                value={ledgerVat}
                onChange={(e) => setLedgerVat(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="0">IVA Esente / 0%</option>
                <option value="22">IVA 22%</option>
                <option value="10">IVA 10%</option>
                <option value="4">IVA 4%</option>
              </select>
              <button className="sm:col-span-2 bg-emerald-600 hover:bg-emerald-700 text-white rounded-lg px-4 py-2 text-sm font-medium">
                Registra in Prima Nota
              </button>
            </div>
          </form>

          <div className="bg-white rounded-xl border border-slate-200 overflow-x-auto">
            <table className="w-full text-xs text-left">
              <thead className="bg-slate-50 text-slate-600 border-b border-slate-200">
                <tr>
                  <th className="px-3 py-2">Data</th>
                  <th className="px-3 py-2">Voce</th>
                  <th className="px-3 py-2">Descrizione</th>
                  <th className="px-3 py-2">Conto</th>
                  <th className="px-3 py-2 text-right">Importo</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {ledger.map((l) => (
                  <tr key={l.id}>
                    <td className="px-3 py-2 whitespace-nowrap">{formatDateIT(l.entry_date)}</td>
                    <td className="px-3 py-2 font-mono">{l.category}</td>
                    <td className="px-3 py-2">
                      {l.description}
                      {l.partner_name && <span className="text-slate-400"> · {l.partner_name}</span>}
                    </td>
                    <td className="px-3 py-2">
                      {l.wallet_name}
                      {l.transfer_wallet_name && ` → ${l.transfer_wallet_name}`}
                    </td>
                    <td
                      className={`px-3 py-2 text-right font-semibold ${
                        l.entry_type === 'income'
                          ? 'text-emerald-700'
                          : l.entry_type === 'expense'
                          ? 'text-red-600'
                          : 'text-slate-600'
                      }`}
                    >
                      {l.entry_type === 'income' ? '+' : l.entry_type === 'expense' ? '-' : ''}
                      {formatEuro(l.amount_cents)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* TAB 4: 730 & FISCAL REPORTS (#11) */}
      {subtab === 'reports' && (
        <div className="space-y-6 no-print">
          <div className="flex flex-wrap items-center gap-3 bg-white p-4 rounded-xl border border-slate-200">
            <label className="text-sm font-medium text-slate-700">Anno fiscale:</label>
            <input
              type="number"
              value={year}
              onChange={(e) => setYear(e.target.value)}
              className="w-24 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
            />
            <select
              value={reportWalletId}
              onChange={(e) => setReportWalletId(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
            >
              <option value="">Tutti i conti (per Estratto Conto)</option>
              {wallets.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.name}
                </option>
              ))}
            </select>
          </div>

          {/* 4 Fiscal Reports */}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            {[
              ['prima_nota', '1. Prima Nota', 'Registro cronologico entrate e uscite di cassa/banca'],
              ['estratto_conto', '2. Estratto Conto', 'Movimenti e saldo progressivo per conto/cassa'],
              ['rendiconto', '3. Rendiconto Economico (A.01–B.11)', 'Aggregazione per voci ministeriali ASD/ETS'],
              ['iva', '4. Saldo IVA Trimestrale per cassa', 'Riepilogo IVA a debito e credito Q1–Q4'],
            ].map(([type, name, desc]) => (
              <div key={type} className="bg-white rounded-xl border border-slate-200 p-4 flex flex-col justify-between gap-3">
                <div>
                  <div className="font-semibold text-slate-900 text-sm">{name}</div>
                  <div className="text-xs text-slate-500">{desc}</div>
                </div>
                <div className="flex gap-2">
                  <a
                    href={`/api/finance/reports?type=${type}&year=${year}&wallet_id=${reportWalletId}&format=xlsx`}
                    className="inline-flex items-center gap-1 bg-slate-900 text-white px-3 py-1.5 rounded-lg text-xs font-medium"
                  >
                    <Download className="w-3.5 h-3.5" /> Excel (.xlsx)
                  </a>
                  <a
                    href={`/api/finance/reports?type=${type}&year=${year}&wallet_id=${reportWalletId}&format=csv`}
                    className="inline-flex items-center gap-1 border border-slate-300 text-slate-700 px-3 py-1.5 rounded-lg text-xs font-medium"
                  >
                    CSV
                  </a>
                </div>
              </div>
            ))}
          </div>

          {/* Receipt numbering settings */}
          <form onSubmit={saveReceiptCfg} className="bg-white rounded-xl border border-slate-200 p-5 space-y-3">
            <h3 className="font-semibold text-slate-900 text-sm">Impostazioni numerazione ricevute</h3>
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 items-center">
              <input
                placeholder="Prefisso (es. RIC-)"
                value={receiptCfg.receipt_prefix}
                onChange={(e) => setReceiptCfg({ ...receiptCfg, receipt_prefix: e.target.value })}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
              <input
                type="number"
                min={1}
                placeholder="Numero iniziale"
                value={receiptCfg.receipt_start_number}
                onChange={(e) => setReceiptCfg({ ...receiptCfg, receipt_start_number: parseInt(e.target.value, 10) || 1 })}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
              <label className="inline-flex items-center gap-1.5 text-xs text-slate-700">
                <input
                  type="checkbox"
                  checked={receiptCfg.receipt_yearly_reset}
                  onChange={(e) => setReceiptCfg({ ...receiptCfg, receipt_yearly_reset: e.target.checked })}
                />
                Azzera ogni anno solare
              </label>
              <button className="bg-emerald-600 text-white px-3 py-1.5 rounded-lg text-xs font-medium">Salva numerazione</button>
            </div>
          </form>

          {/* Cumulative 730 Certificates */}
          <div className="bg-white rounded-xl border border-slate-200 p-5 space-y-3">
            <h3 className="font-semibold text-slate-900 text-sm">
              Certificati cumulativi 730 — Anno {year} (pagamenti tracciabili)
            </h3>
            {tax730Rows.length === 0 ? (
              <p className="text-xs text-slate-500">Nessun pagamento tracciabile detraibile trovato per il {year}.</p>
            ) : (
              <div className="divide-y divide-slate-100">
                {tax730Rows.map((row) => (
                  <div key={row.athlete_id} className="py-2.5 flex items-center justify-between text-sm">
                    <div>
                      <span className="font-medium text-slate-900">{row.athlete_name}</span>
                      {row.guardian_name && <span className="text-xs text-slate-500"> · Genitore: {row.guardian_name}</span>}
                      <div className="text-xs text-slate-500">
                        {row.payments_count} pagamenti tracciabili · Totale <strong>{formatEuro(row.total_cents)}</strong>
                      </div>
                    </div>
                    <button
                      onClick={() => open730Cert(row.athlete_id)}
                      className="inline-flex items-center gap-1 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-3 py-1.5 rounded-lg text-xs font-medium"
                    >
                      <Printer className="w-3.5 h-3.5" /> Stampa Certificato 730
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* New Order Modal */}
      {showNew && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50 no-print">
          <form onSubmit={createOrder} className="bg-white rounded-2xl max-w-md w-full p-6 space-y-4">
            <h3 className="font-bold text-lg">Nuova quota</h3>
            <select
              required
              value={athleteId}
              onChange={(e) => setAthleteId(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              <option value="">Seleziona atleta *</option>
              {athletes.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.last_name} {a.first_name}
                </option>
              ))}
            </select>
            <input
              required
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Causale"
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <div className="grid grid-cols-2 gap-3">
              <input
                required
                type="number"
                step="0.01"
                value={amountEuro}
                onChange={(e) => setAmountEuro(e.target.value)}
                placeholder="Importo (€)"
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <input
                type="date"
                value={dueDate}
                onChange={(e) => setDueDate(e.target.value)}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            {discounts.length > 0 && (
              <select
                value={discountId}
                onChange={(e) => setDiscountId(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Nessuno sconto</option>
                {discounts.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.name} ({d.kind === 'percent' ? `-${d.value}%` : `-${formatEuro(d.value)}`})
                  </option>
                ))}
              </select>
            )}
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setShowNew(false)} className="px-3 py-2 text-sm text-slate-600">
                Annulla
              </button>
              <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">Crea quota</button>
            </div>
          </form>
        </div>
      )}

      {/* Record Payment Modal */}
      {payOrder && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center p-4 z-50 no-print">
          <form onSubmit={recordPayment} className="bg-white rounded-2xl max-w-sm w-full p-6 space-y-4">
            <h3 className="font-bold text-lg">Registra incasso</h3>
            <p className="text-xs text-slate-500">
              {payOrder.athlete_name} · {payOrder.title}
            </p>
            <input
              required
              type="number"
              step="0.01"
              value={payEuro}
              onChange={(e) => setPayEuro(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <select
              value={payMethod}
              onChange={(e) => setPayMethod(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              <option value="bonifico">Bonifico bancario (tracciabile 730)</option>
              <option value="pos">Carta / POS (tracciabile 730)</option>
              <option value="stripe">Pagamento online / Stripe</option>
              <option value="contanti">Contanti</option>
            </select>
            {wallets.length > 0 && (
              <select
                value={payWalletId}
                onChange={(e) => setPayWalletId(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="">Conto di accredito (automatico)</option>
                {wallets.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                  </option>
                ))}
              </select>
            )}
            <input
              type="date"
              required
              value={payDate}
              onChange={(e) => setPayDate(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setPayOrder(null)} className="px-3 py-2 text-sm text-slate-600">
                Annulla
              </button>
              <button className="bg-emerald-600 text-white px-4 py-2 rounded-lg text-sm font-medium">
                Conferma e genera ricevuta
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Printable Receipt Modal */}
      {receipt && (
        <div className="fixed inset-0 bg-black/50 flex items-center justify-center p-4 z-50">
          <div className="bg-white rounded-2xl max-w-2xl w-full p-8 space-y-6 shadow-xl">
            <div
              className="flex justify-between items-start border-b-2 pb-4 gap-4"
              style={{ borderColor: receipt.club.brand_color || '#059669' }}
            >
              <div className="flex items-start gap-3">
                {receipt.club.logo_url && (
                  <img src={receipt.club.logo_url} alt="Logo" className="h-14 w-14 object-contain shrink-0 rounded" />
                )}
                <div>
                  <h3 className="text-xl font-bold text-slate-900">{receipt.club.name}</h3>
                  <p className="text-xs text-slate-600">
                    {[receipt.club.legal_form, receipt.club.address, receipt.club.city].filter(Boolean).join(' · ')}
                  </p>
                  <p className="text-xs text-slate-600">
                    {receipt.club.tax_code && `C.F. ${receipt.club.tax_code}`}{' '}
                    {receipt.club.vat_number && `· P.IVA ${receipt.club.vat_number}`}
                  </p>
                </div>
              </div>
              <div className="text-right shrink-0">
                <div className="text-sm font-bold" style={{ color: receipt.club.brand_color || '#059669' }}>
                  RICEVUTA N. {receipt.receipt_number}
                </div>
                <div className="text-xs text-slate-500">Data: {formatDateIT(receipt.paid_at)}</div>
                <div className="text-xs text-slate-500">Stagione {receipt.season_name}</div>
              </div>
            </div>
            <div className="space-y-2 text-sm">
              <p>
                Si dichiara di aver ricevuto da <strong>{receipt.guardian_name || receipt.athlete_name}</strong>
                {receipt.guardian_tax_code && ` (C.F. ${receipt.guardian_tax_code})`} la somma di{' '}
                <strong className="text-base">{formatEuro(receipt.amount_cents)}</strong> tramite{' '}
                <strong className="uppercase">{receipt.method}</strong>.
              </p>
              <p>
                <strong>Causale:</strong> {receipt.order_title} — per l'attività sportiva dilettantistica dell'atleta{' '}
                <strong>{receipt.athlete_name}</strong>
                {receipt.athlete_tax_code && ` (C.F. ${receipt.athlete_tax_code})`}.
              </p>
              <p className="text-xs text-slate-500 pt-2">
                Quietanza rilasciata ai sensi dell'art. 15, comma 1, lett. i-quinquies) del DPR 917/1986. Esente IVA ai
                sensi art. 4 DPR 633/72.
              </p>
            </div>
            <div className="flex justify-between items-end pt-6 border-t border-slate-100 text-xs text-slate-600">
              <div>{receipt.club.federation && `Affiliata ${receipt.club.federation}`}</div>
              <div className="text-right">
                <div>Il Presidente</div>
                {receipt.club.signature_url && (
                  <img src={receipt.club.signature_url} alt="Firma" className="h-14 max-w-[180px] object-contain ml-auto my-1" />
                )}
                <div className="font-semibold text-slate-900 mt-1">{receipt.club.president_name || receipt.club.name}</div>
              </div>
            </div>
            <div className="flex justify-end gap-2 pt-2 no-print">
              <button onClick={() => setReceipt(null)} className="inline-flex items-center gap-1 px-3 py-2 text-sm text-slate-600">
                <X className="w-4 h-4" /> Chiudi
              </button>
              <button
                onClick={() => window.print()}
                className="inline-flex items-center gap-2 bg-slate-900 text-white px-4 py-2 rounded-lg text-sm font-medium"
              >
                <Printer className="w-4 h-4" /> Stampa / Salva PDF
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Printable Annual 730 Certificate Modal */}
      {tax730Cert && (
        <div className="fixed inset-0 bg-black/50 flex items-center justify-center p-4 z-50">
          <div className="bg-white rounded-2xl max-w-2xl w-full p-8 space-y-5 shadow-xl max-h-[90vh] overflow-y-auto">
            <div className="flex justify-between items-start border-b-2 pb-4" style={{ borderColor: tax730Cert.club.brand_color || '#059669' }}>
              <div className="flex items-start gap-3">
                {tax730Cert.club.logo_url && <img src={tax730Cert.club.logo_url} alt="Logo" className="h-12 w-12 object-contain" />}
                <div>
                  <h3 className="text-lg font-bold text-slate-900">{tax730Cert.club.name}</h3>
                  <div className="text-xs text-slate-600">
                    {tax730Cert.club.tax_code && `C.F. ${tax730Cert.club.tax_code}`} · {tax730Cert.club.address} {tax730Cert.club.city}
                  </div>
                </div>
              </div>
              <div className="text-right">
                <div className="text-sm font-bold" style={{ color: tax730Cert.club.brand_color || '#059669' }}>
                  ATTESTAZIONE SPESE SPORTIVE 730
                </div>
                <div className="text-xs text-slate-500">Anno fiscale {tax730Cert.year}</div>
              </div>
            </div>
            <p className="text-sm">
              Si certifica che nell'anno solare <strong>{tax730Cert.year}</strong> sono state corrisposte con mezzi
              tracciabili per la pratica sportiva dilettantistica dell'atleta <strong>{tax730Cert.athlete_name}</strong>
              {tax730Cert.athlete_tax_code && ` (C.F. ${tax730Cert.athlete_tax_code})`}
              {tax730Cert.guardian_name && ` — genitore/tutore ${tax730Cert.guardian_name}`} le seguenti somme, per un
              totale complessivo di <strong>{formatEuro(tax730Cert.total_cents)}</strong>:
            </p>
            <table className="w-full text-xs border border-slate-200">
              <thead className="bg-slate-50">
                <tr>
                  <th className="px-2 py-1.5 text-left">Data</th>
                  <th className="px-2 py-1.5 text-left">Ricevuta</th>
                  <th className="px-2 py-1.5 text-left">Causale</th>
                  <th className="px-2 py-1.5 text-left">Metodo</th>
                  <th className="px-2 py-1.5 text-right">Importo</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {tax730Cert.payments.map((pm, idx) => (
                  <tr key={idx}>
                    <td className="px-2 py-1.5">{formatDateIT(pm.paid_at)}</td>
                    <td className="px-2 py-1.5">{pm.receipt_number}</td>
                    <td className="px-2 py-1.5">{pm.order_title}</td>
                    <td className="px-2 py-1.5 uppercase">{pm.method}</td>
                    <td className="px-2 py-1.5 text-right font-medium">{formatEuro(pm.amount_cents)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <div className="flex justify-between items-end pt-4 border-t border-slate-100 text-xs text-slate-600">
              <div>Ai sensi dell'art. 15, c. 1, lett. i-quinquies) DPR 917/1986</div>
              <div className="text-right">
                <div>Il Presidente</div>
                {tax730Cert.club.signature_url && (
                  <img src={tax730Cert.club.signature_url} alt="Firma" className="h-12 max-w-[160px] object-contain ml-auto my-1" />
                )}
                <div className="font-semibold text-slate-900">{tax730Cert.club.president_name || tax730Cert.club.name}</div>
              </div>
            </div>
            <div className="flex justify-end gap-2 no-print">
              <button onClick={() => setTax730Cert(null)} className="px-3 py-2 text-sm text-slate-600">
                Chiudi
              </button>
              <button onClick={() => window.print()} className="inline-flex items-center gap-2 bg-slate-900 text-white px-4 py-2 rounded-lg text-sm font-medium">
                <Printer className="w-4 h-4" /> Stampa / PDF
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
