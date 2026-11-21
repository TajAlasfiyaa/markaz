import type { AdminTenant, Device } from '../../lib/api.ts'

export const tenantStatus: Record<AdminTenant['status'], { text: string; tone: string }> = {
  pending: { text: 'بانتظار التفعيل', tone: 'bg-amber-100 text-amber-800' },
  active: { text: 'مفعّل', tone: 'bg-emerald-100 text-emerald-800' },
  suspended: { text: 'موقوف', tone: 'bg-red-100 text-red-800' },
}

export const deviceStatus: Record<Device['status'], { text: string; tone: string }> = {
  new: { text: 'غير مربوط', tone: 'bg-stone-100 text-stone-700' },
  connected: { text: 'متصل', tone: 'bg-emerald-100 text-emerald-800' },
  disconnected: { text: 'منقطع', tone: 'bg-amber-100 text-amber-800' },
  logged_out: { text: 'انفك الربط', tone: 'bg-red-100 text-red-800' },
}

export const botModes: Record<AdminTenant['bot_mode'], string> = { off: 'موقف', test: 'تجربة', on: 'شغال' }

export const modules: Record<string, string> = {
  auto_reply: 'الرد الآلي والتسجيل',
  group_schedule: 'رسائل القروبات المجدولة',
  bulk_broadcast: 'النشر الجماعي',
}

export const auditActions: Record<string, string> = {
  'tenant.active': 'تفعيل الحساب',
  'tenant.suspended': 'إيقاف الحساب',
  'entitlement.grant': 'تفعيل اشتراك',
  'tenant.owner_phone': 'تعديل رقم صاحب المركز',
  'payment.approve': 'قبول إيصال اشتراك',
  'payment.reject': 'رفض إيصال اشتراك',
}

export const dayFmt = new Intl.DateTimeFormat('ar', { dateStyle: 'medium', timeZone: 'Africa/Khartoum' })
export const timeFmt = new Intl.DateTimeFormat('ar', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Africa/Khartoum' })

// subscriptionState describes the bot subscription for a list row.
export function subscriptionState(until: string | null, now: number): { text: string; tone: string } {
  if (!until) return { text: 'ما في اشتراك', tone: 'text-stone-500' }
  const days = Math.ceil((Date.parse(until) - now) / 86_400_000)
  if (days <= 0) return { text: `انتهى ${dayFmt.format(new Date(until))}`, tone: 'text-red-700' }
  if (days <= 7) return { text: `باقي ${days} يوم`, tone: 'text-amber-700' }
  return { text: `لحدي ${dayFmt.format(new Date(until))}`, tone: 'text-stone-700' }
}

export function phoneOf(jid: string) {
  return jid.split(/[@:]/)[0]
}
