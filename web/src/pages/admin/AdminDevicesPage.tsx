import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'
import { Alert, Badge, Card } from '../../components/ui.tsx'
import { api, type AdminDevice } from '../../lib/api.ts'
import { deviceStatus, phoneOf, timeFmt } from './adminLabels.ts'

export function AdminDevicesPage() {
  const devices = useQuery({
    queryKey: ['admin', 'devices'],
    queryFn: () => api<{ devices: AdminDevice[] }>('/admin/devices'),
    refetchInterval: 60_000,
  })
  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">الأرقام</h1>
        <p className="text-stone-600">كل الأرقام المربوطة في المنصة. المنقطع والمفكوك ربطه في الأول.</p>
      </div>
      {devices.isError && <Alert tone="error">تعذّر تحميل الأرقام.</Alert>}
      {devices.data && devices.data.devices.length === 0 && <Card className="text-center text-stone-600">مافي أرقام لسه.</Card>}
      <ul className="space-y-2">
        {devices.data?.devices.map((d) => (
          <li key={d.id}>
            <Card className="flex flex-wrap items-center gap-x-5 gap-y-1 py-3 text-sm">
              <Link to={`/admin/tenants/${d.tenant_id}`} className="min-w-40 flex-1 font-medium text-brand-700 hover:underline">
                {d.tenant_name}
              </Link>
              <span>{d.role === 'registration' ? 'تسجيل' : 'نشر'}</span>
              <span dir="ltr">{d.jid ? `+${phoneOf(d.jid)}` : '—'}</span>
              <Badge tone={deviceStatus[d.status].tone}>{deviceStatus[d.status].text}</Badge>
              <span className="text-stone-500">{d.last_seen_at ? `آخر اتصال ${timeFmt.format(new Date(d.last_seen_at))}` : ''}</span>
            </Card>
          </li>
        ))}
      </ul>
    </>
  )
}
