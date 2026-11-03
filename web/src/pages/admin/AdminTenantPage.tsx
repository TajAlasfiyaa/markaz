import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router'
import { Alert, Badge, Button, Card, Field, Select } from '../../components/ui.tsx'
import { api, ApiError, type AdminTenantDetail } from '../../lib/api.ts'
import { fieldError } from '../../lib/errors.ts'
import { auditActions, botModes, dayFmt, deviceStatus, modules, phoneOf, subscriptionState, tenantStatus, timeFmt } from './adminLabels.ts'

export function AdminTenantPage() {
  const id = Number(useParams().id)
  const tenant = useQuery({ queryKey: ['admin', 'tenant', id], queryFn: () => api<AdminTenantDetail>(`/admin/tenants/${id}`) })

  return (
    <>
      <Link to="/admin" className="text-sm text-brand-700 hover:underline">
        → كل المراكز
      </Link>
      {tenant.isError && <Alert tone="error">تعذّر تحميل المركز.</Alert>}
      {tenant.data && <TenantView t={tenant.data} />}
    </>
  )
}

function TenantView({ t }: { t: AdminTenantDetail }) {
  const qc = useQueryClient()
  const [now] = useState(() => Date.now())
  const onSaved = (saved: AdminTenantDetail) => {
    qc.setQueryData(['admin', 'tenant', t.id], saved)
    qc.invalidateQueries({ queryKey: ['admin', 'tenants'] })
  }
  const setStatus = useMutation({
    mutationFn: (status: 'active' | 'suspended') =>
      api<AdminTenantDetail>(`/admin/tenants/${t.id}/status`, { method: 'POST', body: { status } }),
    onSuccess: onSaved,
  })
  const sub = subscriptionState(t.auto_reply_until, now)

  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold">{t.name}</h1>
          <p className="text-stone-600" dir="ltr">
            {t.owner_email}
          </p>
        </div>
        <Badge tone={tenantStatus[t.status].tone}>{tenantStatus[t.status].text}</Badge>
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <Card className="space-y-4">
          <h2 className="font-semibold">الحساب</h2>
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
            <dt className="text-stone-500">سجّل</dt>
            <dd>{dayFmt.format(new Date(t.created_at))}</dd>
            <dt className="text-stone-500">البوت</dt>
            <dd>{botModes[t.bot_mode]}</dd>
            <dt className="text-stone-500">اشتراك البوت</dt>
            <dd className={sub.tone}>{sub.text}</dd>
          </dl>
          {setStatus.isError && <Alert tone="error">ما اتحفظ التغيير، حاول تاني.</Alert>}
          <div className="flex flex-wrap gap-2">
            {t.status !== 'active' && (
              <Button disabled={setStatus.isPending} onClick={() => setStatus.mutate('active')}>
                تفعيل الحساب
              </Button>
            )}
            {t.status !== 'suspended' && (
              <Button
                variant="danger"
                disabled={setStatus.isPending}
                onClick={() => {
                  if (confirm(`توقف حساب «${t.name}»؟ البوت بيقيف عن الرد.`)) setStatus.mutate('suspended')
                }}
              >
                إيقاف الحساب
              </Button>
            )}
          </div>
          <OwnerPhoneForm t={t} onSaved={onSaved} />
        </Card>

        <GrantCard t={t} onSaved={onSaved} />
      </div>

      <Card className="space-y-3">
        <h2 className="font-semibold">الأرقام</h2>
        {t.device_list.length === 0 && <p className="text-sm text-stone-500">ما أضاف أي رقم لسه.</p>}
        <ul className="divide-y divide-stone-200">
          {t.device_list.map((d) => (
            <li key={d.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 py-2 text-sm">
              <span className="font-medium">{d.role === 'registration' ? 'رقم التسجيل' : 'رقم النشر'}</span>
              <span dir="ltr">{d.jid ? `+${phoneOf(d.jid)}` : '—'}</span>
              <Badge tone={deviceStatus[d.status].tone}>{deviceStatus[d.status].text}</Badge>
              {d.last_seen_at && <span className="text-stone-500">آخر اتصال {timeFmt.format(new Date(d.last_seen_at))}</span>}
            </li>
          ))}
        </ul>
      </Card>

      <Card className="space-y-3">
        <h2 className="font-semibold">سجل النشاط</h2>
        {t.audit.length === 0 && <p className="text-sm text-stone-500">مافي تغييرات لسه.</p>}
        <ul className="space-y-1.5 text-sm">
          {t.audit.map((a, i) => (
            <li key={i} className="flex flex-wrap gap-x-3">
              <span className="text-stone-500">{timeFmt.format(new Date(a.created_at))}</span>
              <span className="font-medium">{auditActions[a.action] ?? a.action}</span>
              <span className="text-stone-600">{describe(a.details)}</span>
              {a.actor && (
                <span className="text-stone-400" dir="ltr">
                  {a.actor}
                </span>
              )}
            </li>
          ))}
        </ul>
      </Card>
    </>
  )
}

function describe(details: Record<string, unknown>) {
  if (typeof details.module === 'string') return `${modules[details.module] ?? details.module}، ${details.days} يوم`
  if (typeof details.owner_phone === 'string') return `+${details.owner_phone}`
  return ''
}

function OwnerPhoneForm({ t, onSaved }: { t: AdminTenantDetail; onSaved: (d: AdminTenantDetail) => void }) {
  const [phone, setPhone] = useState(t.owner_phone)
  const save = useMutation({
    mutationFn: () => api<AdminTenantDetail>(`/admin/tenants/${t.id}/owner-phone`, { method: 'PUT', body: { owner_phone: phone } }),
    onSuccess: (d) => {
      onSaved(d)
      setPhone(d.owner_phone)
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  return (
    <form onSubmit={submit} className="flex flex-wrap items-end gap-2 border-t border-stone-200 pt-4" noValidate>
      <div className="min-w-48 flex-1">
        <Field
          label="رقم صاحب المركز"
          name="owner_phone"
          dir="ltr"
          hint="التنبيهات بتمشي ليهو لو المركز ما حدد أرقام تنبيهات. اتأكد منه بمكالمة."
          value={phone}
          onChange={(e) => setPhone(e.target.value)}
          error={fieldError(save.error, 'owner_phone', { invalid: 'الرقم غير صحيح' })}
        />
      </div>
      <Button type="submit" variant="secondary" disabled={save.isPending || phone === t.owner_phone}>
        حفظ الرقم
      </Button>
    </form>
  )
}

function GrantCard({ t, onSaved }: { t: AdminTenantDetail; onSaved: (d: AdminTenantDetail) => void }) {
  const [module, setModule] = useState('auto_reply')
  const [days, setDays] = useState('30')
  const grant = useMutation({
    mutationFn: () =>
      api<AdminTenantDetail>(`/admin/tenants/${t.id}/grant`, { method: 'POST', body: { module, days: Number(days) || 0 } }),
    onSuccess: onSaved,
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    grant.mutate()
  }
  const err = grant.error
  return (
    <Card className="space-y-4">
      <div>
        <h2 className="font-semibold">الاشتراكات</h2>
        <p className="text-sm text-stone-500">بعد ما تستلم الدفع، فعّل أو مدّد. التمديد بيبدأ من نهاية الاشتراك الحالي لو لسه شغال.</p>
      </div>
      <form onSubmit={submit} className="flex flex-wrap items-end gap-2" noValidate>
        <div className="min-w-48 flex-1">
          <Select label="الميزة" name="module" value={module} onChange={(e) => setModule(e.target.value)}>
            <option value="auto_reply">{modules.auto_reply}</option>
            <option value="group_schedule" disabled>
              {modules.group_schedule} (قريباً)
            </option>
            <option value="bulk_broadcast" disabled>
              {modules.bulk_broadcast} (قريباً)
            </option>
          </Select>
        </div>
        <div className="w-28">
          <Field
            label="عدد الأيام"
            name="days"
            type="number"
            min={1}
            max={366}
            dir="ltr"
            value={days}
            onChange={(e) => setDays(e.target.value)}
            error={fieldError(err, 'days', { invalid: 'من 1 لـ 366' })}
          />
        </div>
        <Button type="submit" disabled={grant.isPending}>
          تفعيل أو تمديد
        </Button>
      </form>
      {err && !(err instanceof ApiError && Object.keys(err.fields).length > 0) && (
        <Alert tone="error">ما اتحفظ الاشتراك، حاول تاني.</Alert>
      )}
      {t.status !== 'active' && <Alert tone="warning">الحساب ما مفعّل، فالبوت ما بيرد حتى لو الاشتراك شغال.</Alert>}
      <ul className="divide-y divide-stone-200 text-sm">
        {t.entitlements.map((e) => (
          <li key={e.id} className="flex flex-wrap justify-between gap-2 py-2">
            <span className="font-medium">{modules[e.module] ?? e.module}</span>
            <span className="text-stone-600">
              {dayFmt.format(new Date(e.starts_at))} ← {dayFmt.format(new Date(e.expires_at))}
            </span>
          </li>
        ))}
      </ul>
    </Card>
  )
}
