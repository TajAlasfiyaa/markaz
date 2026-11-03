import { Navigate, NavLink, Outlet, useNavigate } from 'react-router'
import { Alert } from '../../components/ui.tsx'
import { useLogout, useMe } from '../../lib/auth.ts'

const nav = [
  { label: 'المراكز', to: '/admin' },
  { label: 'الإيصالات', to: '/admin/payments' },
  { label: 'الأرقام', to: '/admin/devices' },
  { label: 'الباقات', to: '/admin/plans' },
]

// AdminLayout frames the platform owner's pages. Center accounts never see it.
export function AdminLayout() {
  const me = useMe()
  const logout = useLogout()
  const navigate = useNavigate()

  if (me.isPending) {
    return <div className="flex min-h-dvh items-center justify-center text-stone-500">جاري التحميل…</div>
  }
  if (me.isError) {
    return (
      <div className="mx-auto max-w-md p-8">
        <Alert tone="error">تعذّر الاتصال بالخادم. تأكد إنه شغال وحدّث الصفحة.</Alert>
      </div>
    )
  }
  if (!me.data) return <Navigate to="/login" replace />
  if (me.data.role !== 'superadmin') return <Navigate to="/" replace />

  return (
    <div className="min-h-dvh">
      <header className="border-b border-stone-200 bg-white">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3 md:px-8">
          <p className="font-semibold text-brand-700">
            مركز <span className="text-sm font-normal text-stone-500">· إدارة المنصة</span>
          </p>
          <nav className="flex flex-1 gap-1">
            {nav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end
                className={({ isActive }) =>
                  `rounded-lg px-3 py-1.5 text-sm font-medium ${isActive ? 'bg-brand-50 text-brand-700' : 'text-stone-700 hover:bg-stone-100'}`
                }
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
          <button
            onClick={() => logout.mutate(undefined, { onSuccess: () => navigate('/login', { replace: true }) })}
            className="rounded-lg px-3 py-1.5 text-sm text-stone-700 hover:bg-stone-100"
          >
            تسجيل الخروج
          </button>
        </div>
      </header>
      <main className="mx-auto max-w-6xl space-y-6 px-4 py-6 md:px-8 md:py-8">
        <Outlet />
      </main>
    </div>
  )
}
