import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { api, type PaymentSettings } from '../lib/api.ts'
import { fieldError } from '../lib/errors.ts'
import { formatMoney } from '../lib/money.ts'
import { usePayment } from '../lib/payment.ts'
import { Badge, Button, Card, Field } from './ui.tsx'

// The dollar moves every day in Sudan, so the rate is something a center
// updates daily, not a setting it fills in once.

const dayFmt = new Intl.DateTimeFormat('en-CA', { timeZone: 'Africa/Khartoum' })
const timeFmt = new Intl.DateTimeFormat('ar', { timeStyle: 'short', timeZone: 'Africa/Khartoum' })
const dateFmt = new Intl.DateTimeFormat('ar', { dateStyle: 'medium', timeZone: 'Africa/Khartoum' })

// daysOld counts Sudan calendar days between the update and now.
function daysOld(updatedAt: string, now: number) {
  const day = (t: number) => Date.parse(dayFmt.format(t))
  return Math.round((day(now) - day(Date.parse(updatedAt))) / 86_400_000)
}

// rateIsStale reports whether the rate was not set today, Sudan time.
function rateIsStale(settings: PaymentSettings | undefined, now: number) {
  return !settings?.usd_rate_updated_at || daysOld(settings.usd_rate_updated_at, now) > 0
}

function Freshness({ updatedAt, now }: { updatedAt: string | null; now: number }) {
  if (!updatedAt) return <Badge tone="bg-amber-100 text-amber-800">ما اتحدد</Badge>
  const days = daysOld(updatedAt, now)
  if (days === 0) return <Badge tone="bg-emerald-100 text-emerald-800">اتحدث اليوم {timeFmt.format(new Date(updatedAt))}</Badge>
  const text = days === 1 ? 'آخر تحديث أمس' : `آخر تحديث ${dateFmt.format(new Date(updatedAt))}`
  return <Badge tone="bg-amber-100 text-amber-800">{text}</Badge>
}

// DailyRate shows today's dollar rate with a form to update it.
export function DailyRate({ compact = false }: { compact?: boolean }) {
  const payment = usePayment()
  // Read the clock once per mount, as on the devices page.
  const [now] = useState(() => Date.now())
  if (!payment.data) return null
  return <RateForm settings={payment.data} now={now} compact={compact} />
}

function RateForm({ settings, now, compact }: { settings: PaymentSettings; now: number; compact: boolean }) {
  const qc = useQueryClient()
  const [rate, setRate] = useState(settings.usd_rate)
  const save = useMutation({
    mutationFn: (usd_rate: string) => api<PaymentSettings>('/payment/rate', { method: 'PUT', body: { usd_rate } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['payment'] }),
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate(rate)
  }
  const stale = rateIsStale(settings, now)

  return (
    <Card className={`space-y-4 ${stale ? 'border-amber-300' : ''}`}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="font-semibold">سعر الدولار اليوم</h2>
          {settings.usd_rate ? (
            <p className="mt-1 text-2xl font-semibold">{formatMoney(settings.usd_rate, 'SDG')}</p>
          ) : (
            <p className="mt-1 text-sm text-stone-600">لسه ما حددت سعر الدولار.</p>
          )}
        </div>
        <Freshness updatedAt={settings.usd_rate_updated_at} now={now} />
      </div>
      {!compact && (
        <p className="text-sm text-stone-500">
          الدورات المسعّرة بالدولار بتتعرض للطالب بالجنيه حسب السعر ده. المبلغ بيتثبّت لحظة بداية التسجيل، فتغيير السعر ما بيأثر
          على طالب بدأ يسجّل.
        </p>
      )}
      {stale && settings.usd_rate && (
        <p className="text-sm text-amber-800">السعر ما اتحدث اليوم. البوت بيستخدم آخر سعر لحدي ما تحدثه.</p>
      )}
      <form onSubmit={submit} className="flex flex-wrap items-end gap-3" noValidate>
        <div className="w-44">
          <Field
            label="السعر الجديد بالجنيه"
            name="usd_rate"
            inputMode="decimal"
            dir="ltr"
            value={rate}
            onChange={(e) => setRate(e.target.value)}
            error={fieldError(save.error, 'usd_rate', { invalid: 'اكتب رقم أكبر من صفر' })}
          />
        </div>
        {/* Saving the same number is allowed: it confirms the rate for today. */}
        <Button type="submit" disabled={save.isPending || rate.trim() === ''}>
          {rate === settings.usd_rate && settings.usd_rate ? 'تأكيد سعر اليوم' : 'حفظ السعر'}
        </Button>
      </form>
    </Card>
  )
}
