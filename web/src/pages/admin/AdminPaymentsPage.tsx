import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { Alert, Badge, Button, Card, Field } from '../../components/ui.tsx'
import { api, type AdminPayment } from '../../lib/api.ts'
import { formatMoney } from '../../lib/money.ts'
import { modules, timeFmt } from './adminLabels.ts'

const statusBadge: Record<AdminPayment['status'], { text: string; tone: string }> = {
  pending: { text: 'بانتظار المراجعة', tone: 'bg-amber-100 text-amber-800' },
  approved: { text: 'اتفعّل', tone: 'bg-emerald-100 text-emerald-800' },
  rejected: { text: 'مرفوض', tone: 'bg-red-100 text-red-800' },
}

export function AdminPaymentsPage() {
  const [params, setParams] = useSearchParams()
  const status = params.get('status') ?? 'pending'
  const payments = useQuery({
    queryKey: ['admin', 'payments', status],
    queryFn: () => api<{ payments: AdminPayment[] }>(`/admin/payments?status=${status === 'all' ? '' : status}`),
  })

  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">إيصالات الاشتراكات</h1>
        <p className="text-stone-600">اتأكد إن المبلغ وصل حسابك قبل التفعيل. التفعيل بيمدد الاشتراك براه.</p>
      </div>
      <div className="flex gap-2">
        {[
          { value: 'pending', label: 'بانتظار المراجعة' },
          { value: 'all', label: 'الكل' },
        ].map((f) => (
          <button
            key={f.value}
            onClick={() => setParams(f.value === 'pending' ? {} : { status: f.value }, { replace: true })}
            className={`rounded-full border px-3 py-1 text-sm ${status === f.value ? 'border-brand-500 bg-brand-50 text-brand-700' : 'border-stone-300 text-stone-700 hover:bg-stone-100'}`}
          >
            {f.label}
          </button>
        ))}
      </div>
      {payments.isError && <Alert tone="error">تعذّر تحميل الإيصالات.</Alert>}
      {payments.data && payments.data.payments.length === 0 && <Card className="text-center text-stone-600">مافي إيصالات هنا.</Card>}
      <div className="space-y-4">
        {payments.data?.payments.map((p) => (
          <PaymentCard key={p.id} p={p} />
        ))}
      </div>
    </>
  )
}

function PaymentCard({ p }: { p: AdminPayment }) {
  const qc = useQueryClient()
  const [rejecting, setRejecting] = useState(false)
  const [reason, setReason] = useState('')
  const done = () => {
    qc.invalidateQueries({ queryKey: ['admin'] })
    setRejecting(false)
  }
  const approve = useMutation({ mutationFn: () => api<void>(`/admin/payments/${p.id}/approve`, { method: 'POST' }), onSuccess: done })
  const reject = useMutation({
    mutationFn: () => api<void>(`/admin/payments/${p.id}/reject`, { method: 'POST', body: { reason } }),
    onSuccess: done,
  })
  const url = `/api/admin/files/${p.receipt_file_id}`

  return (
    <Card className="grid gap-4 md:grid-cols-[1fr_16rem]">
      <div className="space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <Link to={`/admin/tenants/${p.tenant_id}`} className="text-lg font-semibold text-brand-700 hover:underline">
            {p.tenant_name}
          </Link>
          <Badge tone={statusBadge[p.status].tone}>{statusBadge[p.status].text}</Badge>
        </div>
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
          <dt className="text-stone-500">الباقة</dt>
          <dd>
            {p.plan_name} ({modules[p.module] ?? p.module})
          </dd>
          <dt className="text-stone-500">المدة</dt>
          <dd>{p.months} شهر</dd>
          <dt className="text-stone-500">المبلغ</dt>
          <dd className="font-semibold">{formatMoney(p.amount_sdg, 'SDG')}</dd>
          <dt className="text-stone-500">وصل</dt>
          <dd>{timeFmt.format(new Date(p.created_at))}</dd>
        </dl>
        {p.reject_reason && <p className="text-sm text-red-700">سبب الرفض: {p.reject_reason}</p>}
        {(approve.isError || reject.isError) && <Alert tone="error">ما اتحفظ القرار، حاول تاني.</Alert>}
        {p.status === 'pending' &&
          (rejecting ? (
            <div className="space-y-2">
              <Field label="سبب الرفض (بيظهر للمركز)" name={`reason-${p.id}`} value={reason} onChange={(e) => setReason(e.target.value)} />
              <div className="flex gap-2">
                <Button variant="danger" disabled={reject.isPending || !reason.trim()} onClick={() => reject.mutate()}>
                  رفض
                </Button>
                <Button variant="secondary" onClick={() => setRejecting(false)}>
                  رجوع
                </Button>
              </div>
            </div>
          ) : (
            <div className="flex gap-2">
              <Button disabled={approve.isPending} onClick={() => approve.mutate()}>
                تفعيل {p.months} شهر
              </Button>
              <Button variant="danger" onClick={() => setRejecting(true)}>
                رفض
              </Button>
            </div>
          ))}
      </div>
      {p.receipt_file_id > 0 && (
        <a href={url} target="_blank" rel="noreferrer" className="block">
          <img
            src={url}
            alt="إشعار الدفع"
            className="max-h-72 w-full rounded-lg border border-stone-200 object-contain"
            onError={(e) => {
              // A PDF cannot be an <img>; show a link instead.
              e.currentTarget.replaceWith(Object.assign(document.createElement('span'), { textContent: 'فتح الإشعار (PDF)' }))
            }}
          />
        </a>
      )}
    </Card>
  )
}
