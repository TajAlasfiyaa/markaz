import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { Alert, Button, Card } from '../components/ui.tsx'
import { api, type Device } from '../lib/api.ts'
import { useMe } from '../lib/auth.ts'

const roleLabels: Record<Device['role'], { name: string; help: string }> = {
  registration: { name: 'رقم التسجيل', help: 'يرد على الطلاب ويستقبل التسجيلات' },
  marketing: { name: 'رقم النشر', help: 'ينشر في القروبات، منفصل عشان حظره ما يوقف التسجيل' },
}

const statusLabels: Record<Device['status'], { text: string; tone: string }> = {
  new: { text: 'غير مربوط', tone: 'bg-stone-100 text-stone-700' },
  connected: { text: 'متصل', tone: 'bg-emerald-100 text-emerald-800' },
  disconnected: { text: 'منقطع', tone: 'bg-amber-100 text-amber-800' },
  logged_out: { text: 'انفك الربط', tone: 'bg-red-100 text-red-800' },
}

const dateFmt = new Intl.DateTimeFormat('ar', { dateStyle: 'medium', timeStyle: 'short' })

function phoneOf(jid: string) {
  return jid.split(/[@:]/)[0]
}

export function DevicesPage() {
  const me = useMe()
  const qc = useQueryClient()
  const [pairing, setPairing] = useState<Device | null>(null)
  // Read the clock once per mount; a cooldown ending mid-visit can wait for a reload.
  const [now] = useState(() => Date.now())
  const devices = useQuery({ queryKey: ['devices'], queryFn: () => api<{ devices: Device[] }>('/devices') })
  const create = useMutation({
    mutationFn: (role: Device['role']) => api<Device>('/devices', { method: 'POST', body: { role } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['devices'] }),
  })
  const active = me.data?.tenant_status === 'active'

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold">أرقام واتساب</h1>
          <p className="text-stone-600">اربط رقم للتسجيل، ورقم منفصل للنشر لو احتجت.</p>
        </div>
        <div className="flex gap-2">
          <Button onClick={() => create.mutate('registration')} disabled={create.isPending}>
            إضافة رقم تسجيل
          </Button>
          <Button variant="secondary" onClick={() => create.mutate('marketing')} disabled={create.isPending}>
            إضافة رقم نشر
          </Button>
        </div>
      </div>

      {create.isError && <Alert tone="error">ما قدرنا نضيف الرقم، حاول تاني.</Alert>}
      {devices.isError && <Alert tone="error">تعذّر تحميل الأرقام.</Alert>}

      {devices.data && devices.data.devices.length === 0 && (
        <Card className="text-center text-stone-600">لسه ما ربطت أي رقم. ابدأ بإضافة رقم التسجيل.</Card>
      )}

      <div className="grid gap-4 md:grid-cols-2">
        {devices.data?.devices.map((d) => {
          const status = statusLabels[d.status]
          const cooling = d.cooldown_until && Date.parse(d.cooldown_until) > now
          const canPair = d.status === 'new' || d.status === 'logged_out'
          return (
            <Card key={d.id} className="space-y-3">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <p className="font-semibold">{roleLabels[d.role].name}</p>
                  <p className="text-sm text-stone-500">{roleLabels[d.role].help}</p>
                </div>
                <span className={`shrink-0 rounded-full px-2.5 py-0.5 text-xs font-medium ${status.tone}`}>{status.text}</span>
              </div>
              {d.jid && (
                <p className="text-sm text-stone-700" dir="ltr">
                  +{phoneOf(d.jid)}
                </p>
              )}
              {cooling && (
                <p className="text-sm text-amber-700">
                  فترة تهدئة بعد الربط حتى {dateFmt.format(new Date(d.cooldown_until!))}، ما في نشر جماعي فيها.
                </p>
              )}
              {canPair && (
                <Button variant="secondary" onClick={() => setPairing(d)} disabled={!active}>
                  ربط بكود QR
                </Button>
              )}
            </Card>
          )
        })}
      </div>

      {pairing && (
        <PairDialog
          device={pairing}
          onClose={() => {
            setPairing(null)
            qc.invalidateQueries({ queryKey: ['devices'] })
          }}
        />
      )}
    </>
  )
}

type PairState = { kind: 'waiting' } | { kind: 'qr'; image: string } | { kind: 'success' } | { kind: 'error'; message: string }

function PairDialog({ device, onClose }: { device: Device; onClose: () => void }) {
  const [state, setState] = useState<PairState>({ kind: 'waiting' })
  const dialog = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    dialog.current?.showModal()
    const es = new EventSource(`/api/devices/${device.id}/pair`)
    es.addEventListener('qr', (e) => setState({ kind: 'qr', image: JSON.parse(e.data).image }))
    es.addEventListener('success', () => {
      setState({ kind: 'success' })
      es.close()
    })
    es.addEventListener('error', (e) => {
      // Either the server's own "error" event (with data) or a dropped connection.
      const data = e instanceof MessageEvent ? e.data : null
      setState({ kind: 'error', message: data ? JSON.parse(data).message : '' })
      es.close()
    })
    return () => es.close()
  }, [device.id])

  return (
    <dialog
      ref={dialog}
      onClose={onClose}
      className="m-auto w-full max-w-sm rounded-xl p-6 shadow-xl backdrop:bg-stone-900/40"
    >
      <h2 className="text-lg font-semibold">ربط {roleLabels[device.role].name}</h2>
      <div className="mt-4 flex min-h-72 flex-col items-center justify-center gap-4 text-center">
        {state.kind === 'waiting' && <p className="text-stone-500">جاري تجهيز الكود…</p>}
        {state.kind === 'qr' && (
          <>
            <img src={state.image} alt="كود QR للربط" className="size-64 rounded-lg border border-stone-200" />
            <ol className="list-decimal space-y-1 pr-5 text-right text-sm text-stone-600">
              <li>افتح واتساب في التلفون</li>
              <li>الإعدادات ثم الأجهزة المرتبطة</li>
              <li>ربط جهاز، وامسح الكود</li>
            </ol>
          </>
        )}
        {state.kind === 'success' && <Alert>تم ربط الرقم بنجاح.</Alert>}
        {state.kind === 'error' && (
          <Alert tone="error">
            ما اكتمل الربط{state.message === 'timeout' ? ' لأن الكود انتهى' : ''}. اقفل النافذة وحاول تاني.
          </Alert>
        )}
      </div>
      <form method="dialog" className="mt-4">
        <Button variant="secondary" className="w-full">
          {state.kind === 'success' ? 'تم' : 'إغلاق'}
        </Button>
      </form>
    </dialog>
  )
}
