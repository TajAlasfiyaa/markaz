import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { Alert, Badge, Card } from '../../components/ui.tsx'
import { api, type AdminTenant } from '../../lib/api.ts'
import { botModes, subscriptionState, tenantStatus } from './adminLabels.ts'

const filters = [
  { value: '', label: 'الكل' },
  { value: 'pending', label: 'بانتظار التفعيل' },
  { value: 'expiring', label: 'الاشتراك قرب ينتهي أو انتهى' },
]

export function AdminTenantsPage() {
  const [params, setParams] = useSearchParams()
  const filter = params.get('filter') ?? ''
  const [now] = useState(() => Date.now())
  const tenants = useQuery({
    queryKey: ['admin', 'tenants', filter],
    queryFn: () => api<{ tenants: AdminTenant[] }>(`/admin/tenants?filter=${filter}`),
  })

  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">المراكز</h1>
        <p className="text-stone-600">فعّل المراكز الجديدة بعد ما تتأكد منها، وجدّد الاشتراكات بعد الدفع.</p>
      </div>

      <div className="flex flex-wrap gap-2">
        {filters.map((f) => (
          <button
            key={f.value}
            onClick={() => setParams(f.value ? { filter: f.value } : {}, { replace: true })}
            className={`rounded-full border px-3 py-1 text-sm ${filter === f.value ? 'border-brand-500 bg-brand-50 text-brand-700' : 'border-stone-300 text-stone-700 hover:bg-stone-100'}`}
          >
            {f.label}
          </button>
        ))}
      </div>

      {tenants.isError && <Alert tone="error">تعذّر تحميل المراكز.</Alert>}
      {tenants.data && tenants.data.tenants.length === 0 && <Card className="text-center text-stone-600">مافي مراكز هنا.</Card>}

      <ul className="space-y-2">
        {tenants.data?.tenants.map((t) => {
          const sub = subscriptionState(t.auto_reply_until, now)
          return (
            <li key={t.id}>
              <Link
                to={`/admin/tenants/${t.id}`}
                className="flex flex-wrap items-center gap-x-5 gap-y-2 rounded-xl border border-stone-200 bg-white px-4 py-3 shadow-xs hover:border-brand-500"
              >
                <div className="min-w-44 flex-1">
                  <p className="font-medium">{t.name}</p>
                  <p className="text-sm text-stone-500" dir="ltr">
                    {t.owner_email}
                  </p>
                </div>
                <Badge tone={tenantStatus[t.status].tone}>{tenantStatus[t.status].text}</Badge>
                <span className="text-sm text-stone-600">
                  الأرقام: {t.connected} متصل من {t.devices}
                </span>
                <span className="text-sm text-stone-600">البوت: {botModes[t.bot_mode]}</span>
                <span className={`text-sm ${sub.tone}`}>{sub.text}</span>
              </Link>
            </li>
          )
        })}
      </ul>
    </>
  )
}
