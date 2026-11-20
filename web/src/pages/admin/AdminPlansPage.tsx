import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Alert, Badge, Button, Card, Field, Select } from '../../components/ui.tsx'
import { api, type Plan, type PlatformAccount } from '../../lib/api.ts'
import { fieldError } from '../../lib/errors.ts'
import { formatMoney } from '../../lib/money.ts'
import { modules } from './adminLabels.ts'

type PlansResponse = { plans: Plan[]; accounts: PlatformAccount[] }

export function AdminPlansPage() {
  const data = useQuery({ queryKey: ['admin', 'plans'], queryFn: () => api<PlansResponse>('/admin/plans') })
  const [editing, setEditing] = useState<Plan | 'new' | null>(null)

  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">الباقات والدفع</h1>
        <p className="text-stone-600">أسعار الاشتراكات، والحسابات البتحوّل ليها المراكز. غيّر السعر متين ما داير، الباقات القديمة بتفضل في السجل.</p>
      </div>
      {data.isError && <Alert tone="error">تعذّر تحميل الباقات.</Alert>}
      {data.data && (
        <>
          <Card className="space-y-3">
            <div className="flex items-center justify-between gap-2">
              <h2 className="font-semibold">الباقات</h2>
              <Button onClick={() => setEditing('new')}>باقة جديدة</Button>
            </div>
            {data.data.plans.length === 0 && <p className="text-sm text-stone-500">مافي باقات. المراكز ما بتقدر تجدد قبل ما تضيف باقة.</p>}
            <ul className="divide-y divide-stone-200 text-sm">
              {data.data.plans.map((p) => (
                <li key={p.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 py-2">
                  <span className="min-w-36 flex-1 font-medium">{p.name}</span>
                  <span className="text-stone-600">{modules[p.module] ?? p.module}</span>
                  <span>
                    {formatMoney(p.price_sdg, 'SDG')} / {p.period_days} يوم
                  </span>
                  <Badge tone={p.active ? 'bg-emerald-100 text-emerald-800' : 'bg-stone-100 text-stone-600'}>
                    {p.active ? 'متاحة' : 'موقوفة'}
                  </Badge>
                  <Button variant="secondary" onClick={() => setEditing(p)}>
                    تعديل
                  </Button>
                </li>
              ))}
            </ul>
            {editing && <PlanForm plan={editing === 'new' ? null : editing} onDone={() => setEditing(null)} />}
          </Card>
          <AccountsCard initial={data.data.accounts} />
        </>
      )}
    </>
  )
}

function PlanForm({ plan, onDone }: { plan: Plan | null; onDone: () => void }) {
  const qc = useQueryClient()
  const [form, setForm] = useState({
    module: plan?.module ?? 'auto_reply',
    name: plan?.name ?? '',
    price_sdg: plan?.price_sdg ?? '',
    period_days: String(plan?.period_days ?? 30),
    active: plan?.active ?? true,
  })
  const save = useMutation({
    mutationFn: () =>
      api<Plan>(plan ? `/admin/plans/${plan.id}` : '/admin/plans', {
        method: plan ? 'PUT' : 'POST',
        body: { ...form, period_days: Number(form.period_days) || 0 },
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin', 'plans'] })
      onDone()
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const err = save.error
  return (
    <form onSubmit={submit} className="space-y-3 rounded-lg border border-stone-200 p-3" noValidate>
      <div className="grid gap-3 sm:grid-cols-2">
        <Select label="الميزة" name="module" value={form.module} onChange={(e) => setForm({ ...form, module: e.target.value })}>
          {Object.entries(modules).map(([k, v]) => (
            <option key={k} value={k} disabled={k === 'bulk_broadcast' && form.module !== 'bulk_broadcast'}>
              {k === 'bulk_broadcast' ? `${v} (قريباً)` : v}
            </option>
          ))}
        </Select>
        <Field label="اسم الباقة" name="name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} error={fieldError(err, 'name')} />
        <Field
          label="السعر بالجنيه"
          name="price_sdg"
          inputMode="decimal"
          dir="ltr"
          value={form.price_sdg}
          onChange={(e) => setForm({ ...form, price_sdg: e.target.value })}
          error={fieldError(err, 'price_sdg', { invalid: 'اكتب رقم' })}
        />
        <Field
          label="المدة بالأيام"
          name="period_days"
          type="number"
          dir="ltr"
          value={form.period_days}
          onChange={(e) => setForm({ ...form, period_days: e.target.value })}
          error={fieldError(err, 'period_days', { invalid: 'من 1 لـ 366' })}
        />
      </div>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={form.active} onChange={(e) => setForm({ ...form, active: e.target.checked })} className="accent-brand-600" />
        متاحة للمراكز
      </label>
      <div className="flex gap-2">
        <Button type="submit" disabled={save.isPending}>
          حفظ
        </Button>
        <Button type="button" variant="secondary" onClick={onDone}>
          إلغاء
        </Button>
      </div>
    </form>
  )
}

function AccountsCard({ initial }: { initial: PlatformAccount[] }) {
  const qc = useQueryClient()
  const [accounts, setAccounts] = useState(initial)
  const save = useMutation({
    mutationFn: () => api<{ accounts: PlatformAccount[] }>('/admin/accounts', { method: 'PUT', body: { accounts } }),
    onSuccess: (saved) => {
      setAccounts(saved.accounts)
      qc.invalidateQueries({ queryKey: ['admin', 'plans'] })
    },
  })
  const update = (i: number, patch: Partial<PlatformAccount>) => setAccounts(accounts.map((a, j) => (j === i ? { ...a, ...patch } : a)))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  return (
    <form onSubmit={submit} noValidate>
      <Card className="space-y-3">
        <h2 className="font-semibold">حساباتك للدفع</h2>
        <p className="text-sm text-stone-500">المراكز بتشوفها في صفحة الاشتراك وتحوّل عليها.</p>
        {accounts.map((a, i) => (
          <div key={i} className="grid gap-2 rounded-lg border border-stone-200 p-3 sm:grid-cols-[1fr_1fr_1fr_auto] sm:items-end">
            <Field label="البنك أو التطبيق" name={`acc-label-${i}`} value={a.label} onChange={(e) => update(i, { label: e.target.value })} />
            <Field label="اسم الحساب" name={`acc-name-${i}`} value={a.account_name} onChange={(e) => update(i, { account_name: e.target.value })} />
            <Field
              label="رقم الحساب"
              name={`acc-number-${i}`}
              dir="ltr"
              value={a.account_number}
              onChange={(e) => update(i, { account_number: e.target.value })}
            />
            <Button type="button" variant="danger" onClick={() => setAccounts(accounts.filter((_, j) => j !== i))}>
              مسح
            </Button>
          </div>
        ))}
        {save.isError && <Alert tone="error">كل حساب محتاج البنك والاسم والرقم.</Alert>}
        {save.isSuccess && <p className="text-sm text-emerald-700">اتحفظت.</p>}
        <div className="flex gap-2">
          <Button type="button" variant="secondary" onClick={() => setAccounts([...accounts, { label: '', account_name: '', account_number: '' }])}>
            إضافة حساب
          </Button>
          <Button type="submit" disabled={save.isPending}>
            حفظ الحسابات
          </Button>
        </div>
      </Card>
    </form>
  )
}
