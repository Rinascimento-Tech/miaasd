import { useEffect, useState, type FormEvent } from 'react'
import { Plus, Receipt as ReceiptIcon, Printer, X, CheckCircle2 } from 'lucide-react'
import { apiFetch, formatDateIT, formatEuro, type Athlete, type Order, type Receipt } from '../lib/api'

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

export function FinancePage() {
  const [orders, setOrders] = useState<Order[]>([])
  const [athletes, setAthletes] = useState<Athlete[]>([])
  const [showNew, setShowNew] = useState(false)
  const [payOrder, setPayOrder] = useState<Order | null>(null)
  const [receipt, setReceipt] = useState<Receipt | null>(null)

  const [athleteId, setAthleteId] = useState('')
  const [title, setTitle] = useState('Quota iscrizione annuale')
  const [amountEuro, setAmountEuro] = useState('250')
  const [dueDate, setDueDate] = useState('')

  const [payEuro, setPayEuro] = useState('')
  const [payMethod, setPayMethod] = useState('bonifico')
  const [payDate, setPayDate] = useState(new Date().toISOString().slice(0, 10))

  function load() {
    apiFetch<Order[]>('/api/orders').then(setOrders).catch(() => {})
    apiFetch<Athlete[]>('/api/athletes').then(setAthletes).catch(() => {})
  }
  useEffect(load, [])

  async function createOrder(e: FormEvent) {
    e.preventDefault()
    const cents = Math.round(parseFloat(amountEuro.replace(',', '.')) * 100)
    await apiFetch('/api/orders', {
      method: 'POST',
      body: JSON.stringify({ athlete_id: athleteId, title, amount_cents: cents, due_date: dueDate }),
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
      body: JSON.stringify({ amount_cents: cents, method: payMethod, paid_at: payDate }),
    })
    setPayOrder(null)
    load()
  }

  async function openReceipt(txId: string) {
    const r = await apiFetch<Receipt>(`/api/receipts/${txId}`)
    setReceipt(r)
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4 no-print">
        <div>
          <h2 className="text-2xl font-bold text-slate-900">Quote e Ricevute</h2>
          <p className="text-sm text-slate-500">Gestione quote, incassi parziali e ricevute stampabili valide per 730</p>
        </div>
        <button
          onClick={() => setShowNew(true)}
          className="inline-flex items-center gap-2 bg-emerald-600 hover:bg-emerald-700 text-white px-4 py-2 rounded-lg text-sm font-medium"
        >
          <Plus className="w-4 h-4" /> Nuova quota
        </button>
      </div>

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
              orders.map((o) => (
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
                      <button
                        onClick={() => {
                          setPayOrder(o)
                          setPayEuro(String((o.amount_cents - o.paid_cents) / 100))
                        }}
                        className="inline-flex items-center gap-1 bg-emerald-50 hover:bg-emerald-100 text-emerald-800 px-2.5 py-1 rounded-lg text-xs font-medium"
                      >
                        <CheckCircle2 className="w-3.5 h-3.5" /> Incassa
                      </button>
                    )}
                    {o.transactions.map((tx) => (
                      <button
                        key={tx.id}
                        onClick={() => openReceipt(tx.id)}
                        className="inline-flex items-center gap-1 bg-slate-100 hover:bg-slate-200 text-slate-700 px-2.5 py-1 rounded-lg text-xs"
                        title={`Ricevuta ${tx.receipt_number}`}
                      >
                        <ReceiptIcon className="w-3.5 h-3.5" /> {tx.receipt_number}
                      </button>
                    ))}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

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
                  <img
                    src={receipt.club.logo_url}
                    alt="Logo"
                    className="h-14 w-14 object-contain shrink-0 rounded"
                  />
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
                  {(receipt.club.email || receipt.club.pec) && (
                    <p className="text-xs text-slate-500">
                      {[receipt.club.email, receipt.club.pec && `PEC: ${receipt.club.pec}`].filter(Boolean).join(' · ')}
                    </p>
                  )}
                </div>
              </div>
              <div className="text-right shrink-0">
                <div
                  className="text-sm font-bold"
                  style={{ color: receipt.club.brand_color || '#059669' }}
                >
                  RICEVUTA N. {receipt.receipt_number}
                </div>
                <div className="text-xs text-slate-500">Data: {formatDateIT(receipt.paid_at)}</div>
                <div className="text-xs text-slate-500">Stagione {receipt.season_name}</div>
              </div>
            </div>

            <div className="space-y-2 text-sm">
              <p>
                Si dichiara di aver ricevuto da{' '}
                <strong>{receipt.guardian_name || receipt.athlete_name}</strong>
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
                Quietanza rilasciata ai sensi dell'art. 15, comma 1, lett. i-quinquies) del DPR 917/1986 (detrazione spese
                sportive per ragazzi tra 5 e 18 anni, se pagata con mezzo tracciabile). Esente IVA ai sensi art. 4 DPR
                633/72.
              </p>
            </div>

            <div className="flex justify-between items-end pt-6 border-t border-slate-100 text-xs text-slate-600 gap-4">
              <div className="space-y-0.5">
                {receipt.club.federation && <div>Affiliata {receipt.club.federation}</div>}
                {receipt.club.iban && (
                  <div className="text-slate-500">
                    {receipt.club.bank_name && `${receipt.club.bank_name} · `}IBAN {receipt.club.iban}
                  </div>
                )}
              </div>
              <div className="text-right">
                <div>Il Presidente</div>
                {receipt.club.signature_url && (
                  <img
                    src={receipt.club.signature_url}
                    alt="Firma del Presidente"
                    className="h-14 max-w-[180px] object-contain ml-auto my-1"
                  />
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
    </div>
  )
}
