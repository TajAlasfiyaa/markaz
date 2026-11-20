import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Alert, Badge, Button, Card, Select } from '../components/ui.tsx'
import { api, ApiError, type SubscriptionOverview, type SubscriptionPayment } from '../lib/api.ts'
import { formatMoney } from '../lib/money.ts'

const moduleNames: Record<string, string> = {
  auto_reply: 'الرد الآلي والتسجيل',
  group_schedule: 'رسائل القروبات المجدولة',
  bulk_broadcast: 'النشر الجماعي',
}

const paymentStatus: Record<SubscriptionPayment['status'], { text: string; tone: string }> = {
  pending: { text: 'بانتظار المراجعة', tone: 'bg-amber-100 text-amber-800' },
  approved: { text: 'اتفعّل', tone: 'bg-emerald-100 text-emerald-800' },
  rejected: { text: 'مرفوض', tone: 'bg-red-100 text-red-800' },
}

const dayFmt = new Intl.DateTimeFormat('ar', { dateStyle: 'medium', timeZone: 'Africa/Khartoum' })
const MAX_RECEIPT = 5 * 1024 * 1024

export function SubscriptionPage() {
  const overview = useQuery({ queryKey: ['subscription'], queryFn: () => api<SubscriptionOverview>('/subscription') })
  const [now] = useState(() => Date.now())
  const o = overview.data

  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">الاشتراك</h1>
        <p className="text-stone-600">الميزات الشغالة عندك، والتجديد بتحويل ورفع الإشعار.</p>
      </div>
      {overview.isError && <Alert tone="error">تعذّر تحميل الاشتراك.</Alert>}
      {o && (
        <>
          <div className="grid gap-4 sm:grid-cols-3">
            {o.modules.map((m) => {
              const active = m.until && Date.parse(m.until) > now
              return (
                <Card key={m.module}>
                  <p className="text-sm text-stone-500">{moduleNames[m.module] ?? m.module}</p>
                  {active ? (
                    <p className="mt-1 font-semibold text-emerald-700">شغال لحدي {dayFmt.format(new Date(m.until!))}</p>
                  ) : m.until ? (
                    <p className="mt-1 font-semibold text-red-700">انتهى {dayFmt.format(new Date(m.until))}</p>
                  ) : (
                    <p className="mt-1 font-semibold text-stone-400">{m.module === 'bulk_broadcast' ? 'قريباً' : 'ما مفعّل'}</p>
                  )}
                </Card>
              )
            })}
          </div>
          <RenewCard o={o} />
          {o.payments.length > 0 && (
            <Card className="space-y-3">
              <h2 className="font-semibold">المدفوعات</h2>
              <ul className="divide-y divide-stone-200 text-sm">
                {o.payments.map((p) => (
                  <li key={p.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 py-2">
                    <span className="text-stone-500">{dayFmt.format(new Date(p.created_at))}</span>
                    <span className="font-medium">
                      {p.plan_name}، {p.months} {p.months === 1 ? 'شهر' : 'شهور'}
                    </span>
                    <span>{formatMoney(p.amount_sdg, 'SDG')}</span>
                    <Badge tone={paymentStatus[p.status].tone}>{paymentStatus[p.status].text}</Badge>
                    {p.reject_reason && <span className="text-red-700">السبب: {p.reject_reason}</span>}
                  </li>
                ))}
              </ul>
            </Card>
          )}
        </>
      )}
    </>
  )
}

function readBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result).split(',')[1] ?? '')
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

function RenewCard({ o }: { o: SubscriptionOverview }) {
  const qc = useQueryClient()
  const [planId, setPlanId] = useState(o.plans[0]?.id ?? 0)
  const [months, setMonths] = useState(1)
  const [file, setFile] = useState<File | null>(null)
  const [fileError, setFileError] = useState('')
  const submit = useMutation({
    mutationFn: async () => {
      const data = await readBase64(file!)
      return api('/subscription/payments', {
        method: 'POST',
        body: { plan_id: planId, months, receipt: { content_type: file!.type, data } },
      })
    },
    onSuccess: () => {
      setFile(null)
      qc.invalidateQueries({ queryKey: ['subscription'] })
    },
  })
  const plan = o.plans.find((p) => p.id === planId)
  const pending = o.payments.some((p) => p.status === 'pending')

  if (o.plans.length === 0 || o.accounts.length === 0) {
    return <Alert>التجديد من هنا لسه ما جاهز. تواصل معنا عشان نفعّل اشتراكك.</Alert>
  }
  if (pending) {
    return <Alert>إشعار الدفع وصلنا وبنراجعه. بعد المراجعة الاشتراك بيتفعّل براه.</Alert>
  }

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    if (!file) return setFileError('ارفع صورة الإشعار أو ملف PDF')
    submit.mutate()
  }
  const err = submit.error

  return (
    <Card className="space-y-4">
      <h2 className="font-semibold">تجديد الاشتراك</h2>
      <form onSubmit={onSubmit} className="space-y-4" noValidate>
        <div className="grid gap-3 sm:grid-cols-2">
          <Select label="الباقة" name="plan" value={planId} onChange={(e) => setPlanId(Number(e.target.value))}>
            {o.plans.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}: {formatMoney(p.price_sdg, 'SDG')} لكل {p.period_days} يوم
              </option>
            ))}
          </Select>
          <Select label="المدة" name="months" value={months} onChange={(e) => setMonths(Number(e.target.value))}>
            {[1, 2, 3, 6, 12].map((m) => (
              <option key={m} value={m}>
                {m} {m === 1 ? 'شهر' : m <= 10 ? 'شهور' : 'شهر'}
              </option>
            ))}
          </Select>
        </div>
        {plan && (
          <p className="text-lg">
            المبلغ: <span className="font-semibold">{formatMoney(String(Number(plan.price_sdg) * months), 'SDG')}</span>
          </p>
        )}
        <div className="space-y-2 rounded-lg bg-stone-50 p-3 text-sm">
          <p className="font-medium">حوّل على واحد من الحسابات دي:</p>
          {o.accounts.map((a, i) => (
            <p key={i}>
              🏦 <span className="font-medium">{a.label}</span>: {a.account_name} · <span dir="ltr">{a.account_number}</span>
            </p>
          ))}
        </div>
        <div className="space-y-1.5">
          <label htmlFor="receipt" className="block text-sm font-medium text-stone-700">
            صورة الإشعار أو PDF
          </label>
          <input
            id="receipt"
            type="file"
            accept="image/jpeg,image/png,image/webp,application/pdf"
            className="block w-full text-sm file:me-3 file:rounded-lg file:border-0 file:bg-brand-50 file:px-3 file:py-2 file:text-brand-700"
            onChange={(e) => {
              const f = e.target.files?.[0] ?? null
              setFileError(f && f.size > MAX_RECEIPT ? 'الملف أكبر من 5 ميقا' : '')
              setFile(f && f.size <= MAX_RECEIPT ? f : null)
            }}
          />
          {fileError && <p className="text-sm text-red-600">{fileError}</p>}
        </div>
        {err && (
          <Alert tone="error">
            {err instanceof ApiError && err.code === 'pending_exists'
              ? 'عندك إشعار لسه بانتظار المراجعة.'
              : err instanceof ApiError && err.fields.receipt
                ? 'نوع الملف غير مقبول. ارفع صورة أو PDF.'
                : 'ما قدرنا نرسل الإشعار، حاول تاني.'}
          </Alert>
        )}
        <Button type="submit" disabled={submit.isPending}>
          {submit.isPending ? 'جاري الإرسال…' : 'إرسال الإشعار'}
        </Button>
      </form>
    </Card>
  )
}
