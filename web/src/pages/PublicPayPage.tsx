import { useEffect, useState } from 'react'
import { CheckCircle2, CreditCard, Receipt as ReceiptIcon, AlertCircle } from 'lucide-react'
import { apiFetch, calculateStripeFee, formatDateIT, formatEuro } from '../lib/api'

interface PublicReceipt {
  id: string
  receipt_number: string
  amount_cents: number
  fee_cents?: number
  method: string
  paid_at: string
}

interface PublicPayData {
  club_name: string
  brand_color: string
  logo_url: string
  athlete_name: string
  order_id: string
  title: string
  due_date: string
  amount_cents: number
  paid_cents: number
  remaining_cents: number
  status: 'unpaid' | 'partial' | 'paid'
  stripe_enabled: boolean
  fee_mode: 'club_absorbs' | 'member_pays'
  fee_percent_bps: number
  fee_fixed_cents: number
  fee_cents_for_remaining: number
  total_cents_for_remaining: number
  receipts: PublicReceipt[]
}

export function PublicPayPage({ token }: { token: string }) {
  const [data, setData] = useState<PublicPayData | null>(null)
  const [error, setError] = useState('')
  const [payError, setPayError] = useState('')
  const [busy, setBusy] = useState(false)
  const [partialMode, setPartialMode] = useState(false)
  const [partialEuro, setPartialEuro] = useState('')

  const query = new URLSearchParams(window.location.search)
  const paymentReturn = query.get('payment')

  function load() {
    apiFetch<PublicPayData>(`/api/public/pay/${token}`)
      .then((res) => {
        setData(res)
        setPartialEuro(((res.remaining_cents || 0) / 100).toFixed(2))
      })
      .catch((e) => setError(e.message || 'Link di pagamento non valido o scaduto'))
  }

  useEffect(load, [token])

  async function startCheckout() {
    if (!data) return
    setPayError('')
    let amountCents = data.remaining_cents
    if (partialMode) {
      const parsed = Math.round(parseFloat(partialEuro.replace(',', '.')) * 100)
      if (!Number.isFinite(parsed) || parsed <= 0 || parsed > data.remaining_cents) {
        setPayError(`Inserisci un importo valido tra €0,01 e ${formatEuro(data.remaining_cents)}`)
        return
      }
      amountCents = parsed
    }
    setBusy(true)
    try {
      const res = await apiFetch<{ checkout_url: string }>(`/api/public/pay/${token}/checkout`, {
        method: 'POST',
        body: JSON.stringify({ amount_cents: amountCents }),
      })
      window.location.href = res.checkout_url
    } catch (e: any) {
      setPayError(e.message || 'Impossibile avviare il pagamento Stripe')
      setBusy(false)
    }
  }

  if (error) {
    return (
      <div className="min-h-screen bg-slate-50 flex items-center justify-center p-6">
        <div className="max-w-md w-full bg-white rounded-2xl border border-slate-200 p-6 text-center space-y-2">
          <AlertCircle className="w-8 h-8 text-red-500 mx-auto" />
          <div className="text-sm font-medium text-red-700">{error}</div>
        </div>
      </div>
    )
  }

  if (!data) {
    return (
      <div className="min-h-screen bg-slate-50 flex items-center justify-center p-6 text-sm text-slate-500">
        Caricamento riepilogo quota...
      </div>
    )
  }

  const parsedPartial = Math.round(parseFloat(partialEuro.replace(',', '.')) * 100)
  const effectiveBase =
    partialMode && Number.isFinite(parsedPartial) && parsedPartial > 0 && parsedPartial <= data.remaining_cents
      ? parsedPartial
      : data.remaining_cents
  const { feeCents, totalCents } = calculateStripeFee(
    effectiveBase,
    data.fee_mode,
    data.fee_percent_bps,
    data.fee_fixed_cents
  )

  return (
    <div className="min-h-screen bg-slate-50 py-8 px-4">
      <div className="max-w-lg mx-auto space-y-4">
        {paymentReturn === 'success' && (
          <div className="bg-emerald-50 border border-emerald-200 text-emerald-900 rounded-xl p-4 text-sm flex items-start gap-2.5">
            <CheckCircle2 className="w-5 h-5 text-emerald-600 shrink-0 mt-0.5" />
            <div>
              <div className="font-semibold">Pagamento completato!</div>
              <p className="text-xs text-emerald-800 mt-0.5">
                La quota e la ricevuta vengono aggiornate automaticamente non appena Stripe conferma la transazione.
              </p>
            </div>
          </div>
        )}
        {paymentReturn === 'cancel' && (
          <div className="bg-amber-50 border border-amber-200 text-amber-900 rounded-xl p-4 text-xs">
            Pagamento annullato. Puoi riprovare in qualsiasi momento da questa pagina.
          </div>
        )}

        <div
          className="bg-white rounded-2xl border border-slate-200 p-6 space-y-5 shadow-2xs"
          style={{ borderTop: `4px solid ${data.brand_color || '#059669'}` }}
        >
          <div className="flex items-center gap-3">
            {data.logo_url && (
              <img src={data.logo_url} alt={data.club_name} className="w-11 h-11 rounded-lg object-contain border border-slate-100" />
            )}
            <div>
              <div className="text-xs font-semibold uppercase tracking-wide text-emerald-700">{data.club_name}</div>
              <h1 className="text-lg font-bold text-slate-900">{data.title}</h1>
              <div className="text-xs text-slate-500">
                Atleta: <strong className="text-slate-700">{data.athlete_name}</strong>
                {data.due_date ? ` · Scadenza ${formatDateIT(data.due_date)}` : ''}
              </div>
            </div>
          </div>

          <div className="grid grid-cols-3 gap-2 bg-slate-50 rounded-xl p-3.5 border border-slate-200/70 text-center">
            <div>
              <div className="text-[11px] text-slate-500">Importo quota</div>
              <div className="text-sm font-bold text-slate-900">{formatEuro(data.amount_cents)}</div>
            </div>
            <div>
              <div className="text-[11px] text-slate-500">Già versato</div>
              <div className="text-sm font-bold text-emerald-700">{formatEuro(data.paid_cents)}</div>
            </div>
            <div>
              <div className="text-[11px] text-slate-500">Residuo</div>
              <div className="text-sm font-bold text-slate-900">{formatEuro(data.remaining_cents)}</div>
            </div>
          </div>

          {data.status === 'paid' ? (
            <div className="bg-emerald-50 border border-emerald-200 rounded-xl p-4 text-center space-y-1">
              <CheckCircle2 className="w-6 h-6 text-emerald-600 mx-auto" />
              <div className="text-sm font-semibold text-emerald-900">Quota interamente saldata</div>
              <p className="text-xs text-emerald-700">Non è richiesto alcun altro pagamento.</p>
            </div>
          ) : !data.stripe_enabled ? (
            <div className="bg-slate-50 border border-slate-200 rounded-xl p-4 text-xs text-slate-600">
              I pagamenti online con carta non sono al momento attivi per questa società. Contatta la segreteria per il versamento.
            </div>
          ) : (
            <div className="space-y-4">
              <div className="flex items-center justify-between text-xs">
                <label className="inline-flex items-center gap-2 text-slate-700 font-medium cursor-pointer">
                  <input
                    type="checkbox"
                    checked={partialMode}
                    onChange={(e) => setPartialMode(e.target.checked)}
                    className="rounded border-slate-300"
                  />
                  Paga un acconto parziale
                </label>
                {partialMode && (
                  <div className="flex items-center gap-1.5">
                    <span className="text-slate-500">€</span>
                    <input
                      type="number"
                      step="0.01"
                      min="0.50"
                      max={(data.remaining_cents / 100).toFixed(2)}
                      value={partialEuro}
                      onChange={(e) => setPartialEuro(e.target.value)}
                      className="w-24 rounded-lg border border-slate-300 px-2 py-1 text-right text-sm font-medium"
                    />
                  </div>
                )}
              </div>

              <div className="rounded-xl border border-slate-200 p-3.5 space-y-1.5 text-xs">
                <div className="flex justify-between text-slate-600">
                  <span>Quota da accreditare alla società</span>
                  <span className="font-medium text-slate-900">{formatEuro(effectiveBase)}</span>
                </div>
                {feeCents > 0 && (
                  <div className="flex justify-between text-slate-600">
                    <span>Commissione pagamento online (Stripe)</span>
                    <span className="font-medium text-slate-900">{formatEuro(feeCents)}</span>
                  </div>
                )}
                <div className="flex justify-between border-t border-slate-100 pt-2 text-sm font-bold text-slate-900">
                  <span>Totale da pagare</span>
                  <span>{formatEuro(totalCents)}</span>
                </div>
                <div className="text-[11px] text-slate-500 pt-1">
                  Pagamento diretto sul conto Stripe della società · 0% commissioni MiaASD.
                </div>
              </div>

              {payError && (
                <div className="text-xs text-red-700 bg-red-50 border border-red-200 rounded-lg px-3 py-2">
                  {payError}
                </div>
              )}

              <button
                type="button"
                disabled={busy}
                onClick={startCheckout}
                className="w-full inline-flex items-center justify-center gap-2 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white px-4 py-3 rounded-xl text-sm font-semibold transition"
              >
                <CreditCard className="w-4 h-4" />
                {busy ? 'Reindirizzamento a Stripe...' : `Paga ${formatEuro(totalCents)} con Stripe`}
              </button>
            </div>
          )}
        </div>

        {data.receipts.length > 0 && (
          <div className="bg-white rounded-2xl border border-slate-200 p-5 space-y-2.5">
            <h2 className="text-sm font-semibold text-slate-900 flex items-center gap-1.5">
              <ReceiptIcon className="w-4 h-4 text-emerald-600" /> Ricevute emesse
            </h2>
            {data.receipts.map((rc) => (
              <div key={rc.id} className="flex items-center justify-between text-xs border-b border-slate-100 pb-2 last:border-0 last:pb-0">
                <div>
                  <div className="font-medium text-slate-900">Ricevuta n. {rc.receipt_number || '—'}</div>
                  <div className="text-slate-500">
                    {formatDateIT(rc.paid_at)} · {rc.method === 'stripe' ? 'Carta / Stripe' : rc.method}
                  </div>
                </div>
                <div className="font-semibold text-emerald-700">{formatEuro(rc.amount_cents)}</div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
