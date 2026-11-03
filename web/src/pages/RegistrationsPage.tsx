import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { Alert, Badge, Button, Card, Field, Select, TextArea } from '../components/ui.tsx'
import {
  api,
  ApiError,
  type Course,
  type Registration,
  type RegistrationStatus,
  type RegistrationSummary,
  type UploadedFile,
} from '../lib/api.ts'
import { formatMoney } from '../lib/money.ts'

const tabs: { status: RegistrationStatus; label: string }[] = [
  { status: 'pending_review', label: 'بانتظار المراجعة' },
  { status: 'approved', label: 'المقبولين' },
  { status: 'rejected', label: 'المرفوضين' },
]

const statusBadges: Record<RegistrationStatus, { text: string; tone: string }> = {
  pending_review: { text: 'بانتظار المراجعة', tone: 'bg-amber-100 text-amber-800' },
  approved: { text: 'مقبول', tone: 'bg-emerald-100 text-emerald-800' },
  rejected: { text: 'مرفوض', tone: 'bg-red-100 text-red-800' },
}

const quickReasons = ['الإشعار مش واضح', 'المبلغ المحوّل ناقص', 'الإشعار مستخدم قبل كده', 'صورة الإثبات مش واضحة']

const dateFmt = new Intl.DateTimeFormat('ar', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Africa/Khartoum' })

type ListResponse = { registrations: RegistrationSummary[]; counts: Record<RegistrationStatus, number> }

export function RegistrationsPage() {
  const [params, setParams] = useSearchParams()
  const status = (params.get('status') as RegistrationStatus | null) ?? 'pending_review'
  const course = params.get('course') ?? ''
  const [query, setQuery] = useState(params.get('q') ?? '')
  const [openId, setOpenId] = useState<number | null>(null)

  const setParam = (key: string, value: string) => {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    setParams(next, { replace: true })
  }

  const qs = new URLSearchParams({ status, course, q: params.get('q') ?? '' }).toString()
  const list = useQuery({
    queryKey: ['registrations', qs],
    queryFn: () => api<ListResponse>(`/registrations?${qs}`),
    placeholderData: keepPreviousData,
  })
  const courses = useQuery({ queryKey: ['courses'], queryFn: () => api<{ courses: Course[] }>('/courses') })

  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">المسجلون</h1>
        <p className="text-stone-600">الطلبات البيجمعها البوت. راجع البيانات والإشعار، وبعدها اقبل أو ارفض.</p>
      </div>

      <div className="flex gap-1 overflow-x-auto border-b border-stone-200" role="tablist">
        {tabs.map((t) => (
          <button
            key={t.status}
            role="tab"
            aria-selected={status === t.status}
            onClick={() => setParam('status', t.status === 'pending_review' ? '' : t.status)}
            className={`-mb-px shrink-0 border-b-2 px-3 py-2 text-sm font-medium ${status === t.status ? 'border-brand-600 text-brand-700' : 'border-transparent text-stone-500 hover:text-stone-800'}`}
          >
            {t.label}
            {list.data && <span className="ms-1.5 rounded-full bg-stone-100 px-1.5 text-xs text-stone-600">{list.data.counts[t.status]}</span>}
          </button>
        ))}
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <form
          onSubmit={(e) => {
            e.preventDefault()
            setParam('q', query.trim())
          }}
        >
          <Field
            label="بحث"
            name="q"
            type="search"
            placeholder="الاسم أو رقم التلفون أو رقم الطلب"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onBlur={() => setParam('q', query.trim())}
          />
        </form>
        <Select label="الدورة" name="course" value={course} onChange={(e) => setParam('course', e.target.value)}>
          <option value="">كل الدورات</option>
          {courses.data?.courses.map((c) => (
            <option key={c.id} value={c.id}>
              {c.title}
            </option>
          ))}
        </Select>
      </div>

      {list.isError && <Alert tone="error">تعذّر تحميل الطلبات.</Alert>}
      {list.data && list.data.registrations.length === 0 && (
        <Card className="text-center text-stone-600">
          {status === 'pending_review' ? 'مافي طلبات بانتظار المراجعة.' : 'مافي طلبات هنا.'}
        </Card>
      )}

      <ul className="space-y-2">
        {list.data?.registrations.map((r) => (
          <li key={r.id}>
            <button
              onClick={() => setOpenId(r.id)}
              className="flex w-full flex-wrap items-center gap-x-4 gap-y-1 rounded-xl border border-stone-200 bg-white px-4 py-3 text-right shadow-xs hover:border-brand-500"
            >
              <span className="font-semibold text-stone-500" dir="ltr">
                #{r.number}
              </span>
              <span className="min-w-32 flex-1">
                <span className="block font-medium">{r.name || 'بدون اسم'}</span>
                <span className="block text-sm text-stone-500">{r.course_title}</span>
              </span>
              <span className="text-sm text-stone-600">{r.amount_sdg && formatMoney(r.amount_sdg, 'SDG')}</span>
              <span className="text-sm text-stone-500">{dateFmt.format(new Date(r.created_at))}</span>
              {r.duplicate_receipt && <Badge tone="bg-red-100 text-red-800">إشعار مكرر</Badge>}
            </button>
          </li>
        ))}
      </ul>

      {openId !== null && <RegistrationPanel id={openId} onClose={() => setOpenId(null)} />}
    </>
  )
}

function RegistrationPanel({ id, onClose }: { id: number; onClose: () => void }) {
  const qc = useQueryClient()
  const [rejecting, setRejecting] = useState(false)
  const [reason, setReason] = useState('')
  const reg = useQuery({ queryKey: ['registration', id], queryFn: () => api<Registration>(`/registrations/${id}`) })
  const onDecided = (r: Registration) => {
    qc.setQueryData(['registration', id], r)
    qc.invalidateQueries({ queryKey: ['registrations'] })
    setRejecting(false)
  }
  const approve = useMutation({
    mutationFn: () => api<Registration>(`/registrations/${id}/approve`, { method: 'POST' }),
    onSuccess: onDecided,
  })
  const reject = useMutation({
    mutationFn: () => api<Registration>(`/registrations/${id}/reject`, { method: 'POST', body: { reason } }),
    onSuccess: onDecided,
  })
  const decideError = approve.error ?? reject.error
  const r = reg.data

  return (
    <dialog
      ref={(el) => {
        if (el && !el.open) el.showModal()
      }}
      onClose={onClose}
      onClick={(e) => {
        if (e.target === e.currentTarget) e.currentTarget.close()
      }}
      className="ms-auto me-0 h-dvh max-h-none w-full max-w-xl bg-stone-50 p-0 shadow-xl backdrop:bg-stone-900/40"
    >
      <div className="flex h-full flex-col">
        <header className="flex items-center justify-between border-b border-stone-200 bg-white px-5 py-4">
          <h2 className="text-lg font-semibold">{r ? `طلب رقم #${r.number}` : 'الطلب'}</h2>
          <form method="dialog">
            <Button variant="secondary" aria-label="إغلاق">
              إغلاق
            </Button>
          </form>
        </header>

        <div className="flex-1 space-y-5 overflow-y-auto px-5 py-5">
          {reg.isError && <Alert tone="error">تعذّر تحميل الطلب.</Alert>}
          {r && (
            <>
              <div className="flex flex-wrap items-center gap-2">
                <Badge tone={statusBadges[r.status].tone}>{statusBadges[r.status].text}</Badge>
                <span className="text-sm text-stone-500">{dateFmt.format(new Date(r.created_at))}</span>
              </div>

              {r.duplicate_receipt && (
                <Alert tone="error">
                  الإشعار ده مطابق لملف تاني وصل المركز قبل كده. اتأكد إنه ما إشعار مستخدم أو مستلف.
                </Alert>
              )}

              <Card>
                <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
                  <dt className="text-stone-500">الدورة</dt>
                  <dd className="font-medium">{r.course_title}</dd>
                  <dt className="text-stone-500">المبلغ المطلوب</dt>
                  <dd className="font-medium">
                    {r.amount_sdg && formatMoney(r.amount_sdg, 'SDG')}
                    {r.price_shown.endsWith('USD') && <span className="ms-2 text-stone-500">({r.price_shown.replace(' USD', ' دولار')})</span>}
                  </dd>
                  <dt className="text-stone-500">الواتساب</dt>
                  <dd dir="ltr" className="text-right">
                    {r.phone ? (
                      <a href={`https://wa.me/${r.phone}`} target="_blank" rel="noreferrer" className="text-brand-700 hover:underline">
                        +{r.phone}
                      </a>
                    ) : (
                      'غير معروف'
                    )}
                  </dd>
                  {r.answers
                    ?.filter((a) => a.text !== undefined)
                    .map((a) => (
                      <Answer key={a.key} label={a.label} text={a.text!} />
                    ))}
                </dl>
              </Card>

              {r.answers
                ?.filter((a) => a.file)
                .map((a) => (
                  <Attachment key={a.key} label={a.label} file={a.file!} />
                ))}
              {r.receipts?.map((f) => (
                <Attachment key={f.id} label="إشعار التحويل" file={f} />
              ))}

              {r.status !== 'pending_review' && (
                <Card className="space-y-1 text-sm">
                  <p>
                    {r.status === 'approved' ? 'اتقبل' : 'اترفض'}
                    {r.reviewed_by && ` بواسطة ${r.reviewed_by}`}
                    {r.reviewed_at && `، ${dateFmt.format(new Date(r.reviewed_at))}`}.
                  </p>
                  {r.reject_reason && <p className="text-stone-600">السبب: {r.reject_reason}</p>}
                  <p className="text-stone-500">الطالب وصلته رسالة بالقرار في الواتساب.</p>
                </Card>
              )}
            </>
          )}
        </div>

        {r?.status === 'pending_review' && (
          <footer className="space-y-3 border-t border-stone-200 bg-white px-5 py-4">
            {decideError && (
              <Alert tone="error">
                {decideError instanceof ApiError && decideError.code === 'not_pending'
                  ? 'الطلب ده اتراجع قبل كده.'
                  : 'ما قدرنا نحفظ القرار، حاول تاني.'}
              </Alert>
            )}
            {rejecting ? (
              <>
                <div className="flex flex-wrap gap-2">
                  {quickReasons.map((q) => (
                    <button
                      key={q}
                      type="button"
                      onClick={() => setReason(q)}
                      className="rounded-full border border-stone-300 px-3 py-1 text-xs text-stone-700 hover:bg-stone-100"
                    >
                      {q}
                    </button>
                  ))}
                </div>
                <TextArea
                  label="سبب الرفض (بيوصل للطالب)"
                  name="reason"
                  rows={2}
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                  error={reject.error instanceof ApiError && reject.error.fields.reason ? 'اكتب سبب الرفض' : undefined}
                />
                <div className="flex gap-2">
                  <Button variant="danger" disabled={reject.isPending} onClick={() => reject.mutate()}>
                    رفض الطلب
                  </Button>
                  <Button variant="secondary" onClick={() => setRejecting(false)}>
                    رجوع
                  </Button>
                </div>
              </>
            ) : (
              <div className="flex gap-2">
                <Button disabled={approve.isPending} onClick={() => approve.mutate()}>
                  قبول وإرسال رابط القروب
                </Button>
                <Button variant="danger" onClick={() => setRejecting(true)}>
                  رفض
                </Button>
              </div>
            )}
          </footer>
        )}
      </div>
    </dialog>
  )
}

function Answer({ label, text }: { label: string; text: string }) {
  return (
    <>
      <dt className="text-stone-500">{label}</dt>
      <dd className="font-medium">{text}</dd>
    </>
  )
}

function Attachment({ label, file }: { label: string; file: UploadedFile }) {
  const url = `/api/files/${file.id}`
  return (
    <Card className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <p className="text-sm font-medium">{label}</p>
        {file.duplicate && <Badge tone="bg-red-100 text-red-800">ملف مكرر</Badge>}
      </div>
      {file.content_type.startsWith('image/') ? (
        <a href={url} target="_blank" rel="noreferrer">
          <img src={url} alt={label} className="max-h-96 w-full rounded-lg border border-stone-200 object-contain" />
        </a>
      ) : (
        <a href={url} target="_blank" rel="noreferrer" className="text-sm font-medium text-brand-700 hover:underline">
          فتح ملف PDF
        </a>
      )}
    </Card>
  )
}
