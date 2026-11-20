import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { DailyRate } from '../components/DailyRate.tsx'
import { Alert, Badge, Button, Card, Field, Modal, Select, TextArea } from '../components/ui.tsx'
import { api, ApiError, type Course, type CourseInput } from '../lib/api.ts'
import { fieldError } from '../lib/errors.ts'
import { usePayment } from '../lib/payment.ts'
import { formatMoney, toSDG } from '../lib/money.ts'

const statusLabels: Record<Course['status'], { text: string; tone: string }> = {
  open: { text: 'التسجيل مفتوح', tone: 'bg-emerald-100 text-emerald-800' },
  draft: { text: 'مسودة', tone: 'bg-stone-100 text-stone-700' },
  closed: { text: 'مقفولة', tone: 'bg-red-100 text-red-800' },
}

const dateFmt = new Intl.DateTimeFormat('ar', { dateStyle: 'long', timeZone: 'UTC' })

function formatDay(day: string) {
  return dateFmt.format(new Date(`${day}T00:00:00Z`))
}

const pricingOptions = [
  { value: 'SDG', title: 'بالجنيه السوداني', help: 'سعر ثابت بالجنيه.' },
  { value: 'USD', title: 'بالدولار، ويتعرض للطالب بالجنيه', help: 'المبلغ بالجنيه بيتحسب بسعر الدولار اليوم.' },
] as const

const priceRe = /^\d{1,12}(\.\d{1,2})?$/

const emptyCourse: CourseInput = {
  title: '',
  description: '',
  price: '',
  currency: 'SDG',
  starts_on: '',
  status: 'draft',
  students_group_link: '',
}

export function CoursesPage() {
  const [editing, setEditing] = useState<Course | 'new' | null>(null)
  const courses = useQuery({ queryKey: ['courses'], queryFn: () => api<{ courses: Course[] }>('/courses') })
  const payment = usePayment()
  const rate = payment.data?.usd_rate ?? ''
  const hasDollarCourse = courses.data?.courses.some((c) => c.currency === 'USD') ?? false

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold">الدورات</h1>
          <p className="text-stone-600">البوت بيعرض للطلاب الدورات المفتوحة بس.</p>
        </div>
        <Button onClick={() => setEditing('new')}>دورة جديدة</Button>
      </div>

      {courses.isError && <Alert tone="error">تعذّر تحميل الدورات.</Alert>}
      {hasDollarCourse && <DailyRate compact />}
      {courses.data && courses.data.courses.length === 0 && (
        <Card className="text-center text-stone-600">لسه ما أضفت أي دورة. أضف أول دورة عشان البوت يعرضها للطلاب.</Card>
      )}

      <div className="grid gap-4 md:grid-cols-2">
        {courses.data?.courses.map((c) => (
          <Card key={c.id} className="flex flex-col gap-3">
            <div className="flex items-start justify-between gap-3">
              <p className="font-semibold">{c.title}</p>
              <Badge tone={statusLabels[c.status].tone}>{statusLabels[c.status].text}</Badge>
            </div>
            <dl className="grid grid-cols-2 gap-y-1 text-sm">
              <dt className="text-stone-500">السعر</dt>
              <dd>
                {c.currency === 'SDG' && formatMoney(c.price, 'SDG')}
                {c.currency === 'USD' && (
                  <>
                    {rate ? formatMoney(toSDG(c.price, rate), 'SDG') : 'محتاج سعر الدولار'}
                    <span className="block text-xs text-stone-500">{formatMoney(c.price, 'USD')} بسعر اليوم</span>
                  </>
                )}
              </dd>
              <dt className="text-stone-500">البداية</dt>
              <dd>{c.starts_on ? formatDay(c.starts_on) : 'ما اتحددت'}</dd>
              <dt className="text-stone-500">المسجلون</dt>
              <dd>{c.registrations}</dd>
            </dl>
            <div className="mt-auto flex flex-wrap gap-2">
              <Button variant="secondary" onClick={() => setEditing(c)}>
                تعديل
              </Button>
              <Link
                to={`/courses/${c.id}/schedule`}
                className="inline-flex items-center rounded-lg px-3 py-2 text-sm font-medium text-brand-700 hover:bg-brand-50"
              >
                الرسائل المجدولة
              </Link>
            </div>
          </Card>
        ))}
      </div>

      {editing && (
        <CourseDialog course={editing === 'new' ? null : editing} rate={rate} onClose={() => setEditing(null)} />
      )}
    </>
  )
}

function CourseDialog({ course, rate, onClose }: { course: Course | null; rate: string; onClose: () => void }) {
  const qc = useQueryClient()
  const [form, setForm] = useState<CourseInput>(() => (course ? { ...course } : emptyCourse))
  const done = () => {
    qc.invalidateQueries({ queryKey: ['courses'] })
    onClose()
  }
  const save = useMutation({
    mutationFn: (body: CourseInput) =>
      course ? api<Course>(`/courses/${course.id}`, { method: 'PUT', body }) : api<Course>('/courses', { method: 'POST', body }),
    onSuccess: done,
  })
  const remove = useMutation({
    mutationFn: () => api<void>(`/courses/${course!.id}`, { method: 'DELETE' }),
    onSuccess: done,
  })

  const set =
    (key: keyof CourseInput) => (e: { target: { value: string } }) =>
      setForm({ ...form, [key]: e.target.value })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate(form)
  }
  const err = save.error
  const generic = err && !(err instanceof ApiError && Object.keys(err.fields).length > 0)

  return (
    <Modal title={course ? 'تعديل الدورة' : 'دورة جديدة'} onClose={onClose}>
      <form onSubmit={submit} className="space-y-4" noValidate>
        {generic && <Alert tone="error">ما قدرنا نحفظ الدورة، حاول تاني.</Alert>}
        <Field label="اسم الدورة" name="title" required value={form.title} onChange={set('title')} error={fieldError(err, 'title')} />
        <TextArea
          label="الوصف"
          name="description"
          hint="البوت بيرسله للطالب لما يختار الدورة: المحتوى، المدة، المواعيد."
          value={form.description}
          onChange={set('description')}
          error={fieldError(err, 'description')}
        />
        <fieldset className="space-y-2">
          <legend className="mb-1.5 text-sm font-medium text-stone-700">طريقة كتابة السعر</legend>
          {pricingOptions.map((o) => (
            <label
              key={o.value}
              className={`flex cursor-pointer items-start gap-3 rounded-lg border px-3 py-2.5 text-sm ${form.currency === o.value ? 'border-brand-500 bg-brand-50' : 'border-stone-300'}`}
            >
              <input
                type="radio"
                name="currency"
                value={o.value}
                checked={form.currency === o.value}
                onChange={set('currency')}
                className="mt-1 accent-brand-600"
              />
              <span>
                <span className="block font-medium">{o.title}</span>
                <span className="block text-stone-500">{o.help}</span>
              </span>
            </label>
          ))}
          {fieldError(err, 'currency') && (
            <p className="text-sm text-red-600">
              {fieldError(err, 'currency', { rate_missing: 'حدد سعر الدولار اليوم في صفحة الدفع أولاً' })}
            </p>
          )}
        </fieldset>
        <Field
          label={form.currency === 'USD' ? 'السعر بالدولار' : 'السعر بالجنيه'}
          name="price"
          inputMode="decimal"
          dir="ltr"
          required
          value={form.price}
          onChange={set('price')}
          hint={
            form.currency === 'USD' && rate && priceRe.test(form.price)
              ? `الطالب بيشوف ${formatMoney(toSDG(form.price, rate), 'SDG')} بسعر اليوم (${formatMoney(rate, 'SDG')} للدولار).`
              : undefined
          }
          error={fieldError(err, 'price', { invalid: form.currency === 'USD' ? 'اكتب رقم، مثلاً 50' : 'اكتب رقم، مثلاً 25000' })}
        />
        {form.currency === 'USD' && !rate && (
          <Alert tone="warning">
            الطالب بيدفع بالجنيه، فالبوت محتاج سعر الدولار اليوم.{' '}
            <Link to="/payment" className="font-medium underline">
              حدده في صفحة الدفع
            </Link>
            .
          </Alert>
        )}
        <Field
          label="تاريخ البداية"
          name="starts_on"
          type="date"
          value={form.starts_on}
          onChange={set('starts_on')}
          error={fieldError(err, 'starts_on')}
        />
        <Field
          label="رابط قروب الدارسين"
          name="students_group_link"
          type="url"
          dir="ltr"
          placeholder="https://chat.whatsapp.com/…"
          hint="بيتبعت للطالب بعد قبول تسجيله."
          value={form.students_group_link}
          onChange={set('students_group_link')}
          error={fieldError(err, 'students_group_link', { invalid: 'لازم يكون رابط دعوة قروب واتساب' })}
        />
        <Select label="الحالة" name="status" value={form.status} onChange={set('status')} error={fieldError(err, 'status')}>
          <option value="draft">مسودة: البوت ما بيعرضها</option>
          <option value="open">مفتوحة: البوت بيستقبل تسجيلات</option>
          <option value="closed">مقفولة: انتهى التسجيل</option>
        </Select>

        {remove.isError && (
          <Alert tone="error">
            {remove.error instanceof ApiError && remove.error.code === 'in_use'
              ? 'في طلاب مسجلين في الدورة دي، فما بتنمسح. اقفلها بدل كده.'
              : 'ما قدرنا نمسح الدورة، حاول تاني.'}
          </Alert>
        )}

        <div className="flex flex-wrap items-center gap-2 pt-2">
          <Button type="submit" disabled={save.isPending}>
            حفظ
          </Button>
          <Button type="button" variant="secondary" onClick={onClose}>
            إلغاء
          </Button>
          {course && course.registrations === 0 && (
            <Button
              type="button"
              variant="danger"
              className="ms-auto"
              disabled={remove.isPending}
              onClick={() => {
                if (confirm(`تمسح دورة «${course.title}»؟`)) remove.mutate()
              }}
            >
              مسح الدورة
            </Button>
          )}
        </div>
      </form>
    </Modal>
  )
}
