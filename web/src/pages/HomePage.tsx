import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'
import { DailyRate } from '../components/DailyRate.tsx'
import { Card } from '../components/ui.tsx'
import { api, type Device } from '../lib/api.ts'
import { useMe } from '../lib/auth.ts'
import { usePausedChats } from '../lib/conversations.ts'

export function HomePage() {
  const me = useMe()
  const devices = useQuery({ queryKey: ['devices'], queryFn: () => api<{ devices: Device[] }>('/devices') })
  const list = devices.data?.devices ?? []
  const connected = list.filter((d) => d.status === 'connected').length
  const paused = usePausedChats()
  const pending = useQuery({
    queryKey: ['registrations', 'status=pending_review&course=&q='],
    queryFn: () => api<{ counts: { pending_review: number } }>('/registrations?status=pending_review&course=&q='),
  })
  const upcoming = useQuery({
    queryKey: ['schedule', 'upcoming'],
    queryFn: () => api<{ upcoming: number }>('/schedule/upcoming'),
  })

  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">أهلاً، {me.data?.tenant_name}</h1>
        <p className="text-stone-600">ملخص حالة البوت.</p>
      </div>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card>
          <p className="text-sm text-stone-500">أرقام متصلة</p>
          <p className="mt-1 text-3xl font-semibold">
            {devices.isPending ? '…' : `${connected} من ${list.length}`}
          </p>
          <Link to="/devices" className="mt-3 inline-block text-sm font-medium text-brand-700 hover:underline">
            إدارة الأرقام
          </Link>
        </Card>
        <Card>
          <p className="text-sm text-stone-500">طلبات بانتظار المراجعة</p>
          <p className="mt-1 text-3xl font-semibold">{pending.data ? pending.data.counts.pending_review : '…'}</p>
          <Link to="/registrations" className="mt-3 inline-block text-sm font-medium text-brand-700 hover:underline">
            مراجعة الطلبات
          </Link>
        </Card>
        <Card>
          <p className="text-sm text-stone-500">محادثات منتظرة موظف</p>
          <p className="mt-1 text-3xl font-semibold">{paused.data ? paused.data.conversations.length : '…'}</p>
          <Link to="/conversations" className="mt-3 inline-block text-sm font-medium text-brand-700 hover:underline">
            عرض المحادثات
          </Link>
        </Card>
        <Card>
          <p className="text-sm text-stone-500">الرسائل المجدولة الجاية</p>
          <p className="mt-1 text-3xl font-semibold">{upcoming.data ? upcoming.data.upcoming : '…'}</p>
          <Link to="/courses" className="mt-3 inline-block text-sm font-medium text-brand-700 hover:underline">
            إدارة الدورات
          </Link>
        </Card>
      </div>
      <DailyRate compact />
    </>
  )
}
