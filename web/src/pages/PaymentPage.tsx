import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { DailyRate } from '../components/DailyRate.tsx'
import { Alert, Button, Card, Field, Modal } from '../components/ui.tsx'
import { api, ApiError, type PaymentAccount } from '../lib/api.ts'
import { fieldError } from '../lib/errors.ts'
import { usePayment } from '../lib/payment.ts'

export function PaymentPage() {
  const payment = usePayment()

  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">الدفع</h1>
        <p className="text-stone-600">الحسابات البيحوّل ليها الطلاب، وسعر الدولار للدورات المسعّرة بالدولار.</p>
      </div>
      {payment.isError && <Alert tone="error">تعذّر تحميل إعدادات الدفع.</Alert>}
      {payment.data && (
        <>
          <DailyRate />
          <AccountsCard accounts={payment.data.accounts} />
        </>
      )}
    </>
  )
}

function AccountsCard({ accounts }: { accounts: PaymentAccount[] }) {
  const qc = useQueryClient()
  const [editing, setEditing] = useState<PaymentAccount | 'new' | null>(null)
  const refresh = () => qc.invalidateQueries({ queryKey: ['payment'] })
  const reorder = useMutation({
    mutationFn: (ids: number[]) => api<void>('/payment/accounts/order', { method: 'PUT', body: { ids } }),
    onSettled: refresh,
  })
  const remove = useMutation({
    mutationFn: (id: number) => api<void>(`/payment/accounts/${id}`, { method: 'DELETE' }),
    onSettled: refresh,
  })

  const move = (index: number, by: number) => {
    const ids = accounts.map((a) => a.id)
    ;[ids[index], ids[index + by]] = [ids[index + by], ids[index]]
    reorder.mutate(ids)
  }

  return (
    <Card className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="font-semibold">حسابات الدفع</h2>
          <p className="text-sm text-stone-500">البوت بيعرضها للطالب بالترتيب ده. كلها بالجنيه.</p>
        </div>
        <Button onClick={() => setEditing('new')}>إضافة حساب</Button>
      </div>

      {(reorder.isError || remove.isError) && <Alert tone="error">ما اتحفظ التغيير، حاول تاني.</Alert>}
      {accounts.length === 0 && (
        <p className="rounded-lg bg-stone-50 px-4 py-6 text-center text-sm text-stone-600">
          لسه ما أضفت أي حساب. البوت محتاج حساب واحد على الأقل عشان يطلب من الطالب يحوّل.
        </p>
      )}

      <ul className="divide-y divide-stone-200">
        {accounts.map((a, i) => (
          <li key={a.id} className="flex flex-wrap items-center gap-3 py-3">
            <div className="min-w-40 flex-1">
              <p className="font-medium">{a.label}</p>
              <p className="text-sm text-stone-600">
                {a.account_name} · <span dir="ltr">{a.account_number}</span>
              </p>
            </div>
            <div className="flex gap-1">
              <Button variant="secondary" className="px-2.5" aria-label="لفوق" disabled={i === 0 || reorder.isPending} onClick={() => move(i, -1)}>
                ↑
              </Button>
              <Button
                variant="secondary"
                className="px-2.5"
                aria-label="لتحت"
                disabled={i === accounts.length - 1 || reorder.isPending}
                onClick={() => move(i, 1)}
              >
                ↓
              </Button>
              <Button variant="secondary" onClick={() => setEditing(a)}>
                تعديل
              </Button>
              <Button
                variant="danger"
                disabled={remove.isPending}
                onClick={() => {
                  if (confirm(`تمسح حساب «${a.label}»؟`)) remove.mutate(a.id)
                }}
              >
                مسح
              </Button>
            </div>
          </li>
        ))}
      </ul>

      {editing && <AccountDialog account={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}
    </Card>
  )
}

function AccountDialog({ account, onClose }: { account: PaymentAccount | null; onClose: () => void }) {
  const qc = useQueryClient()
  const [form, setForm] = useState(() => ({
    label: account?.label ?? '',
    account_name: account?.account_name ?? '',
    account_number: account?.account_number ?? '',
  }))
  const save = useMutation({
    mutationFn: (body: typeof form) =>
      account
        ? api<PaymentAccount>(`/payment/accounts/${account.id}`, { method: 'PUT', body })
        : api<PaymentAccount>('/payment/accounts', { method: 'POST', body }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['payment'] })
      onClose()
    },
  })
  const set = (key: keyof typeof form) => (e: { target: { value: string } }) => setForm({ ...form, [key]: e.target.value })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate(form)
  }
  const err = save.error
  const generic = err && !(err instanceof ApiError && Object.keys(err.fields).length > 0)

  return (
    <Modal title={account ? 'تعديل الحساب' : 'حساب جديد'} onClose={onClose}>
      <form onSubmit={submit} className="space-y-4" noValidate>
        {generic && <Alert tone="error">ما قدرنا نحفظ الحساب، حاول تاني.</Alert>}
        <Field
          label="البنك أو التطبيق"
          name="label"
          placeholder="بنكك، فوري، أوكاش…"
          required
          value={form.label}
          onChange={set('label')}
          error={fieldError(err, 'label')}
        />
        <Field label="اسم صاحب الحساب" name="account_name" required value={form.account_name} onChange={set('account_name')} error={fieldError(err, 'account_name')} />
        <Field
          label="رقم الحساب"
          name="account_number"
          dir="ltr"
          required
          value={form.account_number}
          onChange={set('account_number')}
          error={fieldError(err, 'account_number')}
        />
        <div className="flex gap-2 pt-2">
          <Button type="submit" disabled={save.isPending}>
            حفظ
          </Button>
          <Button type="button" variant="secondary" onClick={onClose}>
            إلغاء
          </Button>
        </div>
      </form>
    </Modal>
  )
}
