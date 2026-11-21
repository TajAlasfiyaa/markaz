import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router'
import { Alert, Badge, Button, Card, Field, Select, TextArea } from '../components/ui.tsx'
import {
  api,
  ApiError,
  type CourseSchedule,
  type Device,
  type ScheduledMessage,
  type SubscriptionOverview,
  type WAGroup,
} from '../lib/api.ts'
import { fieldError } from '../lib/errors.ts'

const statusBadge: Record<ScheduledMessage['status'], { text: string; tone: string }> = {
  pending: { text: 'مجدولة', tone: 'bg-sky-100 text-sky-800' },
  sent: { text: 'اترسلت', tone: 'bg-emerald-100 text-emerald-800' },
  failed: { text: 'فشلت', tone: 'bg-red-100 text-red-800' },
  missed: { text: 'فاتت', tone: 'bg-amber-100 text-amber-800' },
}

const actions: Record<ScheduledMessage['group_action'], string> = {
  none: 'بدون تغيير',
  open: 'افتح القروب قبل الرسالة',
  close: 'اقفل القروب بعد الرسالة',
}

const timeFmt = new Intl.DateTimeFormat('ar', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'Africa/Khartoum' })

// dayLabel names an offset from the course start the way a person says it.
function dayLabel(offset: number) {
  if (offset === 0) return 'يوم البداية'
  if (offset === -1) return 'قبل البداية بيوم'
  if (offset < 0) return `قبل البداية بـ ${-offset} أيام`
  if (offset === 1) return 'اليوم التاني'
  return `بعد البداية بـ ${offset} أيام`
}

const offsets = Array.from({ length: 38 }, (_, i) => i - 7)

export function SchedulePage() {
  const courseId = Number(useParams().id)
  const schedule = useQuery({
    queryKey: ['schedule', courseId],
    queryFn: () => api<CourseSchedule>(`/courses/${courseId}/schedule`),
    refetchInterval: 60_000,
  })
  const sub = useQuery({ queryKey: ['subscription'], queryFn: () => api<SubscriptionOverview>('/subscription') })
  const [now] = useState(() => Date.now())
  const s = schedule.data
  const groupSub = sub.data?.modules.find((m) => m.module === 'group_schedule')
  const subscribed = groupSub?.until ? Date.parse(groupSub.until) > now : false

  return (
    <>
      <Link to="/courses" className="text-sm text-brand-700 hover:underline">
        → الدورات
      </Link>
      {schedule.isError && <Alert tone="error">تعذّر تحميل الرسائل المجدولة.</Alert>}
      {s && (
        <>
          <div>
            <h1 className="text-2xl font-semibold">الرسائل المجدولة: {s.title}</h1>
            <p className="text-stone-600">
              سلسلة رسائل لقروب الدورة، مواعيدها محسوبة من تاريخ البداية. لو غيّرت التاريخ، الرسائل الما اترسلت بتتحرك معاه.
            </p>
          </div>
          {sub.data && !subscribed && (
            <Alert tone="warning">اشتراك «الرسائل المجدولة» ما شغال، فالرسائل ما بتترسل. فعّله من صفحة الاشتراك.</Alert>
          )}
          {!s.starts_on && (
            <Alert tone="warning">
              الدورة ما عندها تاريخ بداية.{' '}
              <Link to="/courses" className="font-medium underline">
                حدده من صفحة الدورات
              </Link>{' '}
              عشان نقدر نجدول الرسائل.
            </Alert>
          )}
          <TargetCard s={s} />
          {s.starts_on && s.group_jid && <MessagesCard s={s} />}
        </>
      )}
    </>
  )
}

function TargetCard({ s }: { s: CourseSchedule }) {
  const qc = useQueryClient()
  const devices = useQuery({ queryKey: ['devices'], queryFn: () => api<{ devices: Device[] }>('/devices') })
  const linked = devices.data?.devices.filter((d) => d.jid) ?? []
  const [deviceId, setDeviceId] = useState(s.device_id || 0)
  const effectiveDevice = deviceId || linked[0]?.id || 0
  const [groupJID, setGroupJID] = useState(s.group_jid)
  const groups = useQuery({
    queryKey: ['groups', effectiveDevice],
    queryFn: () => api<{ groups: WAGroup[] }>(`/devices/${effectiveDevice}/groups`),
    enabled: effectiveDevice > 0,
  })
  const refresh = useMutation({
    mutationFn: () => api<{ groups: WAGroup[] }>(`/devices/${effectiveDevice}/groups/refresh`, { method: 'POST' }),
    onSuccess: (data) => qc.setQueryData(['groups', effectiveDevice], data),
  })
  const save = useMutation({
    mutationFn: () =>
      api<CourseSchedule>(`/courses/${s.course_id}/schedule/target`, {
        method: 'PUT',
        body: { device_id: effectiveDevice, group_jid: groupJID },
      }),
    onSuccess: (data) => qc.setQueryData(['schedule', s.course_id], data),
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const list = groups.data?.groups ?? []
  const chosen = list.find((g) => g.jid === groupJID)

  if (devices.data && linked.length === 0) {
    return (
      <Alert tone="warning">
        محتاج رقم مربوط عشان يرسل للقروب.{' '}
        <Link to="/devices" className="font-medium underline">
          اربط رقم
        </Link>
        .
      </Alert>
    )
  }

  return (
    <Card className="space-y-4">
      <h2 className="font-semibold">القروب</h2>
      <form onSubmit={submit} className="space-y-3" noValidate>
        <div className="grid gap-3 sm:grid-cols-2">
          <Select
            label="الرقم البيرسل"
            name="device"
            value={effectiveDevice}
            onChange={(e) => {
              const next = Number(e.target.value)
              setDeviceId(next)
              setGroupJID(next === s.device_id ? s.group_jid : '')
            }}
          >
            {linked.map((d) => (
              <option key={d.id} value={d.id}>
                {d.role === 'registration' ? 'رقم التسجيل' : 'رقم النشر'} ({`\u2066+${d.jid.split(/[@:]/)[0]}\u2069`})
              </option>
            ))}
          </Select>
          <Select
            label="القروب"
            name="group"
            value={groupJID}
            onChange={(e) => setGroupJID(e.target.value)}
            error={fieldError(save.error, 'group_jid', { unknown: 'حدّث القروبات واختار تاني' })}
          >
            <option value="">{list.length ? 'اختار القروب' : 'اضغط «تحديث القروبات»'}</option>
            {list.map((g) => (
              <option key={g.jid} value={g.jid}>
                {g.name || g.jid} {g.is_admin ? '(أدمن)' : ''}
              </option>
            ))}
          </Select>
        </div>
        {chosen && !chosen.is_admin && (
          <Alert tone="warning">
            الرقم ما أدمن في القروب ده، فما بقدر يفتحه أو يقفله.
            {chosen.is_announce ? ' والقروب مقفول للمشرفين، فما بقدر يرسل فيه كمان.' : ' الرسائل العادية بتترسل.'}
          </Alert>
        )}
        {refresh.isError && (
          <Alert tone="error">
            {refresh.error instanceof ApiError && refresh.error.code === 'not_connected'
              ? 'الرقم ما متصل هسع.'
              : 'ما قدرنا نجيب القروبات، حاول تاني.'}
          </Alert>
        )}
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="secondary" disabled={refresh.isPending || !effectiveDevice} onClick={() => refresh.mutate()}>
            {refresh.isPending ? 'جاري التحديث…' : 'تحديث القروبات'}
          </Button>
          <Button type="submit" disabled={save.isPending || !groupJID || (groupJID === s.group_jid && effectiveDevice === s.device_id)}>
            حفظ القروب
          </Button>
        </div>
      </form>
    </Card>
  )
}

function MessagesCard({ s }: { s: CourseSchedule }) {
  const qc = useQueryClient()
  const [editing, setEditing] = useState<number | 'new' | null>(null)
  const refresh = () => qc.invalidateQueries({ queryKey: ['schedule', s.course_id] })
  const applyDefault = useMutation({
    mutationFn: () => api<CourseSchedule>(`/courses/${s.course_id}/schedule/default`, { method: 'POST' }),
    onSuccess: (data) => qc.setQueryData(['schedule', s.course_id], data),
  })
  const resend = useMutation({
    mutationFn: (id: number) => api<void>(`/schedule/messages/${id}/resend`, { method: 'POST' }),
    onSettled: refresh,
  })

  return (
    <Card className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-semibold">الرسائل</h2>
        <Button variant="secondary" onClick={() => setEditing('new')}>
          إضافة رسالة
        </Button>
      </div>

      {s.messages.length === 0 && (
        <div className="space-y-3 rounded-lg bg-stone-50 p-4 text-sm">
          <p>
            ابدأ بالسلسلة الجاهزة: تذكير قبل البداية بيوم، ورسالة يوم البداية بتفتح القروب، وقفل القروب بعدها بساعتين، ورسالة
            تانية يوم برابط رقم التسجيل. بعدها عدّل النصوص والمواعيد.
          </p>
          <Button disabled={applyDefault.isPending} onClick={() => applyDefault.mutate()}>
            استخدم السلسلة الجاهزة
          </Button>
        </div>
      )}

      {editing === 'new' && <MessageForm courseId={s.course_id} onDone={() => setEditing(null)} />}

      <ol className="space-y-3 border-s-2 border-stone-200 ps-4">
        {s.messages.map((m) => (
          <li key={m.id} className="relative">
            <span className="absolute -start-[23px] top-3 size-3 rounded-full border-2 border-white bg-brand-500" />
            {editing === m.id ? (
              <MessageForm courseId={s.course_id} message={m} onDone={() => setEditing(null)} />
            ) : (
              <div className="space-y-2 rounded-lg border border-stone-200 p-3">
                <div className="flex flex-wrap items-center gap-2 text-sm">
                  <span className="font-semibold">
                    {dayLabel(m.offset_days)}، {m.time_of_day}
                  </span>
                  <span className="text-stone-500">{timeFmt.format(new Date(m.send_at))}</span>
                  <Badge tone={statusBadge[m.status].tone}>{statusBadge[m.status].text}</Badge>
                  {m.group_action !== 'none' && (
                    <Badge tone="bg-stone-100 text-stone-700">{m.group_action === 'open' ? 'بيفتح القروب' : 'بيقفل القروب'}</Badge>
                  )}
                </div>
                <p className="line-clamp-3 text-sm whitespace-pre-wrap text-stone-700">{m.body}</p>
                {m.error && <p className="text-sm text-red-700">{m.error}</p>}
                <div className="flex gap-2">
                  {m.status !== 'sent' && (
                    <Button variant="secondary" onClick={() => setEditing(m.id)}>
                      تعديل
                    </Button>
                  )}
                  {(m.status === 'failed' || m.status === 'missed') && (
                    <Button disabled={resend.isPending} onClick={() => resend.mutate(m.id)}>
                      إرسال هسع
                    </Button>
                  )}
                </div>
              </div>
            )}
          </li>
        ))}
      </ol>
    </Card>
  )
}

function MessageForm({ courseId, message, onDone }: { courseId: number; message?: ScheduledMessage; onDone: () => void }) {
  const qc = useQueryClient()
  const [form, setForm] = useState({
    offset_days: message?.offset_days ?? 0,
    time_of_day: message?.time_of_day ?? '09:00',
    body: message?.body ?? '',
    group_action: message?.group_action ?? 'none',
  })
  const done = () => {
    qc.invalidateQueries({ queryKey: ['schedule', courseId] })
    onDone()
  }
  const save = useMutation({
    mutationFn: () =>
      message
        ? api(`/schedule/messages/${message.id}`, { method: 'PUT', body: form })
        : api(`/courses/${courseId}/schedule/messages`, { method: 'POST', body: form }),
    onSuccess: done,
  })
  const remove = useMutation({ mutationFn: () => api<void>(`/schedule/messages/${message!.id}`, { method: 'DELETE' }), onSuccess: done })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const err = save.error

  return (
    <form onSubmit={submit} className="space-y-3 rounded-lg border border-brand-500 bg-white p-3" noValidate>
      <div className="grid gap-3 sm:grid-cols-3">
        <Select
          label="اليوم"
          name="offset_days"
          value={form.offset_days}
          onChange={(e) => setForm({ ...form, offset_days: Number(e.target.value) })}
        >
          {offsets.map((o) => (
            <option key={o} value={o}>
              {dayLabel(o)}
            </option>
          ))}
        </Select>
        <Field
          label="الساعة"
          name="time_of_day"
          type="time"
          dir="ltr"
          value={form.time_of_day}
          onChange={(e) => setForm({ ...form, time_of_day: e.target.value })}
          error={fieldError(err, 'time_of_day')}
        />
        <Select
          label="القروب"
          name="group_action"
          value={form.group_action}
          onChange={(e) => setForm({ ...form, group_action: e.target.value as ScheduledMessage['group_action'] })}
        >
          {Object.entries(actions).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </Select>
      </div>
      <TextArea
        label="الرسالة"
        name="body"
        rows={5}
        value={form.body}
        onChange={(e) => setForm({ ...form, body: e.target.value })}
        hint="النص البين نجمتين *كده* بيظهر عريض في الواتساب."
        error={fieldError(err, 'body')}
      />
      {err && !(err instanceof ApiError && Object.keys(err.fields).length > 0) && (
        <Alert tone="error">ما قدرنا نحفظ الرسالة، حاول تاني.</Alert>
      )}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={save.isPending}>
          حفظ
        </Button>
        <Button type="button" variant="secondary" onClick={onDone}>
          إلغاء
        </Button>
        {message && (
          <Button
            type="button"
            variant="danger"
            className="ms-auto"
            disabled={remove.isPending}
            onClick={() => {
              if (confirm('تمسح الرسالة دي؟')) remove.mutate()
            }}
          >
            مسح
          </Button>
        )}
      </div>
    </form>
  )
}
