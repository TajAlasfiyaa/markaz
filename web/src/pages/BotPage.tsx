import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent, type ReactNode } from 'react'
import { Alert, Button, Card, Field, Select, TextArea } from '../components/ui.tsx'
import { api, ApiError, type BotSettings, type RegistrationField } from '../lib/api.ts'
import { useMe } from '../lib/auth.ts'
import { fieldError } from '../lib/errors.ts'

const modes: { value: BotSettings['mode']; title: string; help: string }[] = [
  { value: 'off', title: 'موقف', help: 'البوت ما بيرد على أي زول.' },
  { value: 'test', title: 'تجربة', help: 'البوت بيرد على أرقام التجربة بس. جرّب المسار كامل قبل ما تشغّله للطلاب.' },
  { value: 'on', title: 'شغال', help: 'البوت بيرد على كل زول بيراسل رقم التسجيل.' },
]

const fieldTypes: { value: RegistrationField['type']; label: string }[] = [
  { value: 'text', label: 'نص' },
  { value: 'image', label: 'صورة' },
  { value: 'file', label: 'صورة أو PDF' },
]

const MAX_FAQ = 8
const MAX_FIELDS = 10

export function BotPage() {
  const settings = useQuery({ queryKey: ['bot'], queryFn: () => api<BotSettings>('/bot') })
  const fields = useQuery({ queryKey: ['bot', 'fields'], queryFn: () => api<{ fields: RegistrationField[] }>('/bot/fields') })
  return (
    <>
      <div>
        <h1 className="text-2xl font-semibold">إعداد البوت</h1>
        <p className="text-stone-600">حالة البوت، والرسائل البيرسلها، والبيانات البيطلبها من الطالب.</p>
      </div>
      {(settings.isError || fields.isError) && <Alert tone="error">تعذّر تحميل إعدادات البوت.</Alert>}
      {settings.data && !settings.data.subscribed && (
        <Alert tone="warning">
          اشتراك البوت ما شغال، فالبوت ما بيرد على أي زول حتى لو حالته «شغال». تواصل معنا عشان نفعّل الاشتراك.
        </Alert>
      )}
      {settings.data && <SettingsForm settings={settings.data} />}
      {fields.data && <FieldsCard fields={fields.data.fields} />}
    </>
  )
}

type FormState = Omit<
  BotSettings,
  | 'test_phones'
  | 'alert_phones'
  | 'owner_phone'
  | 'preview'
  | 'human_pause_hours'
  | 'conversation_ttl_minutes'
  | 'subscribed'
  | 'subscription_until'
> & {
  phones: string
  alerts: string
  pause: string
  ttl: string
}

function toForm(s: BotSettings): FormState {
  return {
    mode: s.mode,
    phones: s.test_phones.join('\n'),
    alerts: (s.alert_phones ?? []).join('\n'),
    welcome_text: s.welcome_text,
    faq: s.faq ?? [],
    accept_text: s.accept_text,
    reject_text: s.reject_text,
    pause: String(s.human_pause_hours),
    ttl: String(s.conversation_ttl_minutes),
  }
}

function SettingsForm({ settings }: { settings: BotSettings }) {
  const qc = useQueryClient()
  const me = useMe()
  const [form, setForm] = useState(() => toForm(settings))
  const save = useMutation({
    mutationFn: () =>
      api<BotSettings>('/bot', {
        method: 'PUT',
        body: {
          mode: form.mode,
          test_phones: form.phones.split(/[\n,،]+/),
          alert_phones: form.alerts.split(/[\n,،]+/),
          welcome_text: form.welcome_text,
          faq: form.faq,
          accept_text: form.accept_text,
          reject_text: form.reject_text,
          human_pause_hours: Number(form.pause) || 0,
          conversation_ttl_minutes: Number(form.ttl) || 0,
        },
      }),
    onSuccess: (saved) => {
      qc.setQueryData(['bot'], saved)
      setForm(toForm(saved))
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const err = save.error
  const generic = err && !(err instanceof ApiError && Object.keys(err.fields).length > 0)
  const setFAQ = (faq: FormState['faq']) => setForm({ ...form, faq })
  const preview = save.data?.preview ?? settings.preview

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
        <div>
          <h2 className="font-semibold">تنبيهات المركز</h2>
          <p className="text-sm text-stone-500">
            رقم التسجيل بيرسل رسالة للأرقام دي لما يجي طلب جديد أو طالب يطلب موظف. البوت ما بيرد على الأرقام دي، لأنها أرقام الموظفين.
          </p>
        </div>
        <TextArea
          label="أرقام التنبيهات (لحدي 3)"
          name="alert_phones"
          dir="ltr"
          rows={2}
          placeholder={settings.owner_phone}
          hint={`لو خليتها فاضية، التنبيهات بتمشي لرقم صاحب المركز (${settings.owner_phone}).`}
          value={form.alerts}
          onChange={(e) => setForm({ ...form, alerts: e.target.value })}
          error={fieldError(err, 'alert_phones', { invalid: 'في رقم غير صحيح', too_many: 'الحد الأقصى 3 أرقام' })}
        />
      </Card>

      <Card className="space-y-4">
        <h2 className="font-semibold">رسالة الترحيب</h2>
        <div className="grid gap-4 md:grid-cols-2">
          <TextArea
            label="أول رسالة بيشوفها الطالب، وبعدها القائمة"
            name="welcome_text"
            rows={5}
            placeholder={`أهلاً بيك في ${me.data?.tenant_name ?? 'المركز'} 👋`}
            hint="لو خليتها فاضية، البوت بيرحّب باسم المركز."
            value={form.welcome_text}
            onChange={(e) => setForm({ ...form, welcome_text: e.target.value })}
            error={fieldError(err, 'welcome_text')}
          />
          <div className="space-y-1.5">
            <p className="text-sm font-medium text-stone-700">الطالب بيشوفها كده</p>
            <ChatPreview text={preview} />
            <p className="text-xs text-stone-500">المعاينة بتتحدث بعد الحفظ.</p>
          </div>
        </div>
      </Card>

      <Card className="space-y-4">
        <div>
          <h2 className="font-semibold">الأسئلة الشائعة</h2>
          <p className="text-sm text-stone-500">
            لو أضفت أسئلة، بيظهر في القائمة خيار «أسئلة شائعة». الحد الأقصى {MAX_FAQ} أسئلة.
          </p>
        </div>
        {form.faq.map((f, i) => (
          <div key={i} className="space-y-2 rounded-lg border border-stone-200 p-3">
            <div className="flex items-start gap-2">
              <span className="pt-2 text-sm font-semibold text-stone-400">{i + 1}</span>
              <div className="flex-1 space-y-2">
                <Field
                  label="السؤال"
                  name={`faq-q-${i}`}
                  value={f.q}
                  onChange={(e) => setFAQ(form.faq.map((x, j) => (j === i ? { ...x, q: e.target.value } : x)))}
                />
                <TextArea
                  label="الجواب"
                  name={`faq-a-${i}`}
                  rows={2}
                  value={f.a}
                  onChange={(e) => setFAQ(form.faq.map((x, j) => (j === i ? { ...x, a: e.target.value } : x)))}
                />
              </div>
            </div>
            <div className="flex justify-end">
              <Button type="button" variant="danger" onClick={() => setFAQ(form.faq.filter((_, j) => j !== i))}>
                مسح السؤال
              </Button>
            </div>
          </div>
        ))}
        {fieldError(err, 'faq') && (
          <p className="text-sm text-red-600">
            {fieldError(err, 'faq', {
              incomplete: 'كل سؤال محتاج جواب',
              too_many: `الحد الأقصى ${MAX_FAQ} أسئلة`,
              too_long: 'في سؤال أو جواب طويل شديد',
            })}
          </p>
        )}
        <Button
          type="button"
          variant="secondary"
          disabled={form.faq.length >= MAX_FAQ}
          onClick={() => setFAQ([...form.faq, { q: '', a: '' }])}
        >
          إضافة سؤال
        </Button>
      </Card>

      <Card className="space-y-4">
        <div>
          <h2 className="font-semibold">رسائل القبول والرفض</h2>
          <p className="text-sm text-stone-500">لو خليتها فاضية، البوت بيستخدم رسالة جاهزة فيها اسم الدورة ورقم الطلب.</p>
        </div>
        <TextArea
          label="رسالة القبول"
          name="accept_text"
          rows={3}
          placeholder="🎉 مبروك! اتقبل تسجيلك…"
          hint="رابط قروب الدارسين بيتضاف تحتها براه."
          value={form.accept_text}
          onChange={(e) => setForm({ ...form, accept_text: e.target.value })}
          error={fieldError(err, 'accept_text')}
        />
        <TextArea
          label="رسالة الرفض"
          name="reject_text"
          rows={3}
          placeholder="معليش، ما قدرنا نقبل طلبك…"
          hint="سبب الرفض البتكتبه في المراجعة بيتضاف تحتها براه."
          value={form.reject_text}
          onChange={(e) => setForm({ ...form, reject_text: e.target.value })}
          error={fieldError(err, 'reject_text')}
        />
      </Card>

      <Card className="space-y-4">
        <h2 className="font-semibold">التوقيت</h2>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            label="البوت بيسكت كم ساعة لما الموظف يستلم المحادثة"
            name="human_pause_hours"
            type="number"
            min={1}
            max={72}
            dir="ltr"
            value={form.pause}
            onChange={(e) => setForm({ ...form, pause: e.target.value })}
            error={fieldError(err, 'human_pause_hours', { invalid: 'من 1 لحدي 72 ساعة' })}
          />
          <Field
            label="التسجيل الواقف بيتلغى بعد كم دقيقة"
            name="conversation_ttl_minutes"
            type="number"
            min={30}
            max={1440}
            dir="ltr"
            hint="لو الطالب وقف في النص ورجع بعد الوقت ده، بيبدأ من الأول."
            value={form.ttl}
            onChange={(e) => setForm({ ...form, ttl: e.target.value })}
            error={fieldError(err, 'conversation_ttl_minutes', { invalid: 'من 30 لحدي 1440 دقيقة' })}
          />
        </div>
      </Card>

      <SaveBar pending={save.isPending} saved={save.isSuccess} error={generic ? 'ما قدرنا نحفظ الإعدادات، حاول تاني.' : undefined} />
    </form>
  )
}

function SaveBar({ pending, saved, error, label = 'حفظ الإعدادات' }: { pending: boolean; saved: boolean; error?: string; label?: string }) {
  return (
    <div className="flex flex-wrap items-center gap-3">
      <Button type="submit" disabled={pending}>
        {label}
      </Button>
      {saved && <span className="text-sm text-emerald-700">اتحفظت.</span>}
      {error && <span className="text-sm text-red-600">{error}</span>}
    </div>
  )
}

// ChatPreview draws text the way WhatsApp shows a received message,
// including its *bold* markup.
function ChatPreview({ text }: { text: string }) {
  return (
    <div className="rounded-lg bg-[#efeae2] p-3">
      <div className="max-w-[90%] rounded-lg rounded-tr-none bg-white px-3 py-2 text-sm whitespace-pre-wrap shadow-xs">
        {renderBold(text)}
      </div>
    </div>
  )
}

function renderBold(text: string): ReactNode[] {
  return text.split(/(\*[^*\n]+\*)/g).map((part, i) =>
    part.length > 2 && part.startsWith('*') && part.endsWith('*') ? <strong key={i}>{part.slice(1, -1)}</strong> : part,
  )
}

function FieldsCard({ fields: initial }: { fields: RegistrationField[] }) {
  const qc = useQueryClient()
  const [fields, setFields] = useState(initial)
  const save = useMutation({
    mutationFn: () => api<{ fields: RegistrationField[] }>('/bot/fields', { method: 'PUT', body: { fields } }),
    onSuccess: (saved) => {
      qc.setQueryData(['bot', 'fields'], saved)
      setFields(saved.fields)
    },
  })
  const update = (i: number, patch: Partial<RegistrationField>) => setFields(fields.map((f, j) => (j === i ? { ...f, ...patch } : f)))
  const move = (i: number, by: number) => {
    const next = [...fields]
    ;[next[i], next[i + by]] = [next[i + by], next[i]]
    setFields(next)
  }
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const err = save.error
  const message = fieldError(err, 'fields', {
    required: 'لازم حقل واحد على الأقل',
    too_many: `الحد الأقصى ${MAX_FIELDS} حقول`,
    label: 'كل حقل محتاج اسم',
    type: 'نوع حقل غير معروف',
  })

  return (
    <form onSubmit={submit} noValidate>
      <Card className="space-y-4">
        <div>
          <h2 className="font-semibold">بيانات التسجيل</h2>
          <p className="text-sm text-stone-500">البوت بيطلبها من الطالب بالترتيب ده، وبعدها بيطلب الدفع والإشعار.</p>
        </div>
        <ol className="space-y-2">
          {fields.map((f, i) => (
            <li key={f.key || i} className="flex flex-wrap items-end gap-2 rounded-lg border border-stone-200 p-3">
              <span className="pb-2 text-sm font-semibold text-stone-400">{i + 1}</span>
              <div className="min-w-48 flex-1">
                <Field label="بيطلب شنو" name={`field-label-${i}`} value={f.label} onChange={(e) => update(i, { label: e.target.value })} />
              </div>
              <div className="w-36">
                <Select
                  label="النوع"
                  name={`field-type-${i}`}
                  value={f.type}
                  onChange={(e) => update(i, { type: e.target.value as RegistrationField['type'] })}
                >
                  {fieldTypes.map((t) => (
                    <option key={t.value} value={t.value}>
                      {t.label}
                    </option>
                  ))}
                </Select>
              </div>
              <div className="flex gap-1">
                <Button type="button" variant="secondary" className="px-2.5" aria-label="لفوق" disabled={i === 0} onClick={() => move(i, -1)}>
                  ↑
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  className="px-2.5"
                  aria-label="لتحت"
                  disabled={i === fields.length - 1}
                  onClick={() => move(i, 1)}
                >
                  ↓
                </Button>
                <Button
                  type="button"
                  variant="danger"
                  disabled={fields.length === 1}
                  onClick={() => setFields(fields.filter((_, j) => j !== i))}
                >
                  مسح
                </Button>
              </div>
            </li>
          ))}
        </ol>
        {message && <p className="text-sm text-red-600">{message}</p>}
        <Button
          type="button"
          variant="secondary"
          disabled={fields.length >= MAX_FIELDS}
          onClick={() => setFields([...fields, { key: '', label: '', type: 'text' }])}
        >
          إضافة حقل
        </Button>
        <SaveBar
          pending={save.isPending}
          saved={save.isSuccess}
          error={err && !message ? 'ما قدرنا نحفظ الحقول، حاول تاني.' : undefined}
          label="حفظ بيانات التسجيل"
        />
      </Card>
    </form>
  )
}
