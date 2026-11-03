import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Card } from '../components/ui.tsx'
import { api, type PausedChat } from '../lib/api.ts'
import { usePausedChats } from '../lib/conversations.ts'

const reasons: Record<PausedChat['reason'], { text: string; tone: string }> = {
  asked_human: { text: 'طلب موظف', tone: 'bg-amber-100 text-amber-800' },
  staff_replied: { text: 'الموظف رد من التلفون', tone: 'bg-sky-100 text-sky-800' },
}

const timeFmt = new Intl.DateTimeFormat('ar', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Africa/Khartoum' })

export function ConversationsPage() {
  const qc = useQueryClient()
  const chats = usePausedChats()
  const resume = useMutation({
    mutationFn: (id: number) => api<void>(`/conversations/${id}/resume`, { method: 'POST' }),
    onSettled: () => qc.invalidateQueries({ queryKey: ['conversations'] }),
  })

  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">المحادثات</h1>
        <p className="text-stone-600">
          المحادثات البوقف فيها البوت. رد على الطالب من تلفون الرقم، وبعد ما تخلص رجّع البوت، أو بيرجع براه في الوقت المكتوب.
        </p>
      </div>

      {chats.isError && <Alert tone="error">تعذّر تحميل المحادثات.</Alert>}
      {resume.isError && <Alert tone="error">ما قدرنا نرجّع البوت، حاول تاني.</Alert>}
      {chats.data && chats.data.conversations.length === 0 && (
        <Card className="text-center text-stone-600">البوت شغال في كل المحادثات. مافي زول منتظر موظف.</Card>
      )}

      <ul className="space-y-2">
        {chats.data?.conversations.map((c) => (
          <li key={c.id}>
            <Card className="flex flex-wrap items-center gap-x-4 gap-y-2">
              <div className="min-w-40 flex-1">
                <p className="font-medium">{c.name || 'بدون اسم'}</p>
                {c.phone ? (
                  <a
                    href={`https://wa.me/${c.phone}`}
                    target="_blank"
                    rel="noreferrer"
                    dir="ltr"
                    className="text-sm text-brand-700 hover:underline"
                  >
                    +{c.phone}
                  </a>
                ) : (
                  <p className="text-sm text-stone-500">الرقم مخفي</p>
                )}
              </div>
              <Badge tone={reasons[c.reason].tone}>{reasons[c.reason].text}</Badge>
              <p className="text-sm text-stone-500">البوت بيرجع {timeFmt.format(new Date(c.paused_until))}</p>
              <Button variant="secondary" disabled={resume.isPending} onClick={() => resume.mutate(c.id)}>
                رجّع البوت
              </Button>
            </Card>
          </li>
        ))}
      </ul>
    </>
  )
}
