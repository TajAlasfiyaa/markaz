import { useState, type ChangeEvent, type FormEvent, type ReactNode } from 'react'
import { Link, Navigate, useNavigate } from 'react-router'
import { Alert, Button, Field } from '../components/ui.tsx'
import { ApiError } from '../lib/api.ts'
import { useLogin, useMe, useSignup } from '../lib/auth.ts'

const fieldMessages: Record<string, string> = {
  required: 'هذا الحقل مطلوب',
  invalid: 'القيمة غير صحيحة',
  taken: 'البريد مسجّل من قبل',
}

function fieldError(err: unknown, name: string): string | undefined {
  if (!(err instanceof ApiError)) return undefined
  const raw = err.fields[name]
  if (!raw) return undefined
  if (name === 'password' && raw.startsWith('at least')) return 'كلمة السر لازم تكون 8 حروف على الأقل'
  return fieldMessages[raw] ?? raw
}

function AuthShell({ title, children, footer }: { title: string; children: ReactNode; footer: ReactNode }) {
  return (
    <main className="flex min-h-dvh items-center justify-center px-4 py-12">
      <div className="w-full max-w-sm space-y-6">
        <div className="space-y-1 text-center">
          <p className="text-sm font-semibold text-brand-600">مركز</p>
          <h1 className="text-2xl font-semibold">{title}</h1>
        </div>
        <div className="rounded-xl border border-stone-200 bg-white p-6 shadow-xs">{children}</div>
        <p className="text-center text-sm text-stone-600">{footer}</p>
      </div>
    </main>
  )
}

export function LoginPage() {
  const me = useMe()
  const login = useLogin()
  const navigate = useNavigate()
  const [form, setForm] = useState({ email: '', password: '' })

  if (me.data) return <Navigate to="/" replace />

  const submit = (e: FormEvent) => {
    e.preventDefault()
    login.mutate(form, { onSuccess: () => navigate('/', { replace: true }) })
  }
  const wrong = login.error instanceof ApiError && login.error.status === 401

  return (
    <AuthShell
      title="تسجيل الدخول"
      footer={
        <>
          ما عندك حساب؟{' '}
          <Link to="/signup" className="font-medium text-brand-700 hover:underline">
            سجّل مركزك
          </Link>
        </>
      }
    >
      <form onSubmit={submit} className="space-y-4" noValidate>
        {login.error && <Alert tone="error">{wrong ? 'البريد أو كلمة السر غلط' : 'حصل خطأ، حاول تاني'}</Alert>}
        <Field
          label="البريد الإلكتروني"
          name="email"
          type="email"
          dir="ltr"
          autoComplete="email"
          required
          value={form.email}
          onChange={(e) => setForm({ ...form, email: e.target.value })}
        />
        <Field
          label="كلمة السر"
          name="password"
          type="password"
          dir="ltr"
          autoComplete="current-password"
          required
          value={form.password}
          onChange={(e) => setForm({ ...form, password: e.target.value })}
        />
        <Button type="submit" className="w-full" disabled={login.isPending}>
          {login.isPending ? 'جاري الدخول…' : 'دخول'}
        </Button>
      </form>
    </AuthShell>
  )
}

export function SignupPage() {
  const me = useMe()
  const signup = useSignup()
  const navigate = useNavigate()
  const [form, setForm] = useState({ center_name: '', owner_phone: '', email: '', password: '' })

  if (me.data) return <Navigate to="/" replace />

  const submit = (e: FormEvent) => {
    e.preventDefault()
    signup.mutate(form, { onSuccess: () => navigate('/', { replace: true }) })
  }
  const set = (key: keyof typeof form) => (e: ChangeEvent<HTMLInputElement>) =>
    setForm({ ...form, [key]: e.target.value })
  const err = signup.error
  const generic = err && !(err instanceof ApiError && Object.keys(err.fields).length > 0)

  return (
    <AuthShell
      title="تسجيل مركز جديد"
      footer={
        <>
          عندك حساب؟{' '}
          <Link to="/login" className="font-medium text-brand-700 hover:underline">
            ادخل
          </Link>
        </>
      }
    >
      <form onSubmit={submit} className="space-y-4" noValidate>
        {generic && <Alert tone="error">حصل خطأ، حاول تاني</Alert>}
        <Field label="اسم المركز" name="center_name" required value={form.center_name} onChange={set('center_name')} error={fieldError(err, 'center_name')} />
        <Field
          label="رقمك الشخصي"
          name="owner_phone"
          type="tel"
          dir="ltr"
          autoComplete="tel"
          required
          value={form.owner_phone}
          onChange={set('owner_phone')}
          error={fieldError(err, 'owner_phone')}
          hint="بنرسل عليه التنبيهات، زي لو رقم البوت انفصل"
        />
        <Field label="البريد الإلكتروني" name="email" type="email" dir="ltr" autoComplete="email" required value={form.email} onChange={set('email')} error={fieldError(err, 'email')} />
        <Field
          label="كلمة السر"
          name="password"
          type="password"
          dir="ltr"
          autoComplete="new-password"
          required
          value={form.password}
          onChange={set('password')}
          error={fieldError(err, 'password')}
          hint="8 حروف على الأقل"
        />
        <Button type="submit" className="w-full" disabled={signup.isPending}>
          {signup.isPending ? 'جاري التسجيل…' : 'إنشاء الحساب'}
        </Button>
      </form>
    </AuthShell>
  )
}
