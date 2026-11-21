import { useState } from 'react'
import { Navigate, NavLink, Outlet, useLocation, useNavigate } from 'react-router'
import { Alert } from '../components/ui.tsx'
import { useLogout, useMe } from '../lib/auth.ts'
import { LandingPage } from './LandingPage.tsx'

// The dashboard sections from the plan. Ones without a path are not built yet.
const nav: { label: string; to?: string }[] = [
  { label: 'الرئيسية', to: '/' },
  { label: 'الأرقام', to: '/devices' },
  { label: 'الدورات', to: '/courses' },
  { label: 'المسجلون', to: '/registrations' },
  { label: 'المحادثات', to: '/conversations' },
  { label: 'إعداد البوت', to: '/bot' },
  { label: 'الدفع', to: '/payment' },
  { label: 'الاشتراك', to: '/subscription' },
]

export function AppLayout() {
  const me = useMe()
  const logout = useLogout()
  const navigate = useNavigate()
  const { pathname } = useLocation()
  const [menuOpen, setMenuOpen] = useState(false)

  if (me.isPending) {
    return <div className="flex min-h-dvh items-center justify-center text-stone-500">جاري التحميل…</div>
  }
  if (!me.data && pathname === '/') return <LandingPage />
  if (me.isError) {
    return (
      <div className="mx-auto max-w-md p-8">
        <Alert tone="error">تعذّر الاتصال بالخادم. تأكد إنه شغال وحدّث الصفحة.</Alert>
      </div>
    )
  }
  if (!me.data) return <Navigate to="/login" replace />
  if (me.data.role === 'superadmin') return <Navigate to="/admin" replace />

  const signOut = () => logout.mutate(undefined, { onSuccess: () => navigate('/login', { replace: true }) })

  return (
    <div className="min-h-dvh md:flex">
      <aside
        className={`border-stone-200 bg-white md:sticky md:top-0 md:flex md:h-dvh md:w-60 md:shrink-0 md:flex-col md:border-l ${menuOpen ? 'block border-b' : 'hidden'}`}
      >
        <div className="hidden px-5 py-5 md:block">
          <p className="text-lg font-semibold text-brand-700">مركز</p>
          <p className="truncate text-sm text-stone-500">{me.data.tenant_name}</p>
        </div>
        <nav className="flex-1 space-y-0.5 px-3 py-3 md:py-0">
          {nav.map((item) =>
            item.to ? (
              <NavLink
                key={item.label}
                to={item.to}
                end
                onClick={() => setMenuOpen(false)}
                className={({ isActive }) =>
                  `block rounded-lg px-3 py-2 text-sm font-medium ${isActive ? 'bg-brand-50 text-brand-700' : 'text-stone-700 hover:bg-stone-100'}`
                }
              >
                {item.label}
              </NavLink>
            ) : (
              <span key={item.label} className="flex items-center justify-between rounded-lg px-3 py-2 text-sm text-stone-400">
                {item.label}
                <span className="text-xs">قريباً</span>
              </span>
            ),
          )}
        </nav>
        <div className="border-t border-stone-200 p-3">
          <p className="truncate px-3 pb-2 text-xs text-stone-500" dir="ltr">
            {me.data.email}
          </p>
          <button
            onClick={signOut}
            className="w-full rounded-lg px-3 py-2 text-right text-sm text-stone-700 hover:bg-stone-100"
          >
            تسجيل الخروج
          </button>
        </div>
      </aside>

      <div className="flex-1">
        <header className="flex items-center justify-between border-b border-stone-200 bg-white px-4 py-3 md:hidden">
          <p className="font-semibold text-brand-700">مركز</p>
          <button
            onClick={() => setMenuOpen(!menuOpen)}
            aria-expanded={menuOpen}
            className="rounded-lg border border-stone-300 px-3 py-1.5 text-sm"
          >
            القائمة
          </button>
        </header>
        <main className="mx-auto max-w-5xl space-y-6 px-4 py-6 md:px-8 md:py-8">
          {me.data.tenant_status === 'pending' && (
            <Alert tone="warning">حسابك بانتظار التفعيل. بعد ما نفعّله تقدر تربط أرقام واتساب.</Alert>
          )}
          {me.data.tenant_status === 'suspended' && <Alert tone="error">الحساب موقوف. تواصل معنا لتجديد الاشتراك.</Alert>}
          <Outlet />
        </main>
      </div>
    </div>
  )
}
