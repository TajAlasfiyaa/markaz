import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Alert, Button, Card, TextArea } from '../components/ui.tsx'
import { api, ApiError, type BotSettings } from '../lib/api.ts'
import { useMe } from '../lib/auth.ts'
import { fieldError } from '../lib/errors.ts'

const modes: { value: BotSettings['mode']; title: string; help: string }[] = [
  { value: 'off', title: 'موقف', help: 'البوت ما بيرد على أي زول.' },
  { value: 'test', title: 'تجربة', help: 'البوت بيرد على الأرقام التحت دي بس. جرّب المسار كامل قبل ما تشغّله للطلاب.' },
  { value: 'on', title: 'شغال', help: 'البوت بيرد على كل زول بيراسل رقم التسجيل.' },
]

export function BotPage() {
  const settings = useQuery({ queryKey: ['bot'], queryFn: () => api<BotSettings>('/bot') })
  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">إعداد البوت</h1>
        <p className="text-stone-600">شغّل البوت، وحدد رسالة الترحيب.</p>
      </div>
      {settings.isError && <Alert tone="error">تعذّر تحميل إعدادات البوت.</Alert>}
      {settings.data && <BotForm settings={settings.data} />}
    </>
  )
}

function BotForm({ settings }: { settings: BotSettings }) {
  const qc = useQueryClient()
  const me = useMe()
  const [form, setForm] = useState({
    mode: settings.mode,
    phones: settings.test_phones.join('\n'),
    welcome: settings.welcome_text,
  })
  const save = useMutation({
    mutationFn: () =>
      api<BotSettings>('/bot', {
        method: 'PUT',
        body: { mode: form.mode, test_phones: form.phones.split(/[\n,،]+/), welcome_text: form.welcome },
      }),
    onSuccess: (saved) => {
      qc.setQueryData(['bot'], saved)
      setForm({ mode: saved.mode, phones: saved.test_phones.join('\n'), welcome: saved.welcome_text })
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const err = save.error
  const generic = err && !(err instanceof ApiError && Object.keys(err.fields).length > 0)

  return (
    <form onSubmit={submit} className="space-y-6" noValidate>
      <Card className="space-y-4">
        <h2 className="font-semibold">حالة البوت</h2>
        <fieldset className="grid gap-2 sm:grid-cols-3">
          <legend className="sr-only">حالة البوت</legend>
          {modes.map((m) => (
            <label
              key={m.value}
              className={`flex cursor-pointer flex-col gap-1 rounded-lg border px-3 py-2.5 text-sm ${form.mode === m.value ? 'border-brand-500 bg-brand-50' : 'border-stone-300'}`}
            >
              <span className="flex items-center gap-2 font-medium">
                <input
                  type="radio"
                  name="mode"
                  value={m.value}
                  checked={form.mode === m.value}
                  onChange={() => setForm({ ...form, mode: m.value })}
                  className="accent-brand-600"
                />
                {m.title}
              </span>
              <span className="text-stone-500">{m.help}</span>
            </label>
          ))}
        </fieldset>
        {form.mode !== 'off' && (
          <TextArea
            label="أرقام التجربة"
            name="test_phones"
            dir="ltr"
            rows={3}
            placeholder={'0912345678\n0998765432'}
            hint="رقم في كل سطر. البوت في وضع التجربة بيرد عليها بس."
            value={form.phones}
            onChange={(e) => setForm({ ...form, phones: e.target.value })}
            error={fieldError(err, 'test_phones', {
              required: 'أضف رقم واحد على الأقل للتجربة',
              invalid: 'في رقم غير صحيح',
              too_many: 'الحد الأقصى 10 أرقام',
            })}
          />
        )}
      </Card>

      <Card className="space-y-4">
        <h2 className="font-semibold">رسالة الترحيب</h2>
        <TextArea
          label="أول رسالة بيشوفها الطالب، وبعدها القائمة"
          name="welcome_text"
          placeholder={`أهلاً بيك في ${me.data?.tenant_name ?? 'المركز'} 👋`}
          hint="لو خليتها فاضية، البوت بيرحّب باسم المركز."
          value={form.welcome}
          onChange={(e) => setForm({ ...form, welcome: e.target.value })}
          error={fieldError(err, 'welcome_text')}
        />
      </Card>

      {generic && <Alert tone="error">ما قدرنا نحفظ الإعدادات، حاول تاني.</Alert>}
      {save.isSuccess && <Alert>اتحفظت الإعدادات.</Alert>}
      <Button type="submit" disabled={save.isPending}>
        حفظ
      </Button>
    </form>
  )
}
