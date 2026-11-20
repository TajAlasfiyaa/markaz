// A thin fetch wrapper for the Go API. Every error becomes an ApiError so
// pages can show field messages without parsing responses themselves.

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly fields: Record<string, string>

  constructor(status: number, code: string, message: string, fields: Record<string, string> = {}) {
    super(message)
    this.status = status
    this.code = code
    this.fields = fields
  }
}

export async function api<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  const method = init.method ?? 'GET'
  // The server only accepts JSON writes (its CSRF defence), even bodiless ones like DELETE.
  const body = init.body ?? (method === 'GET' ? undefined : {})
  const res = await fetch(`/api${path}`, {
    method,
    credentials: 'same-origin',
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 204) return undefined as T

  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new ApiError(res.status, data.error ?? 'unknown', data.message ?? res.statusText, data.fields)
  }
  return data as T
}

export type Me = {
  id: number
  email: string
  role: 'owner' | 'staff' | 'superadmin'
  tenant_name: string
  tenant_status: 'pending' | 'active' | 'suspended'
}

export type Device = {
  id: number
  role: 'registration' | 'marketing'
  jid: string
  status: 'new' | 'connected' | 'disconnected' | 'logged_out'
  paired_at: string | null
  cooldown_until: string | null
  last_seen_at: string | null
}

export type Course = {
  id: number
  title: string
  description: string
  price: string
  currency: 'SDG' | 'USD'
  starts_on: string
  status: 'draft' | 'open' | 'closed'
  students_group_link: string
  registrations: number
}

export type CourseInput = Omit<Course, 'id' | 'registrations'>

export type PaymentAccount = {
  id: number
  label: string
  account_name: string
  account_number: string
}

export type PaymentSettings = {
  accounts: PaymentAccount[]
  usd_rate: string
  usd_rate_updated_at: string | null
}

export type BotSettings = {
  mode: 'off' | 'test' | 'on'
  test_phones: string[]
  alert_phones: string[]
  owner_phone: string
  welcome_text: string
  faq: { q: string; a: string }[]
  accept_text: string
  reject_text: string
  human_pause_hours: number
  conversation_ttl_minutes: number
  preview: string
  subscribed: boolean
  subscription_until: string | null
}

export type RegistrationField = { key: string; label: string; type: 'text' | 'image' | 'file' }

export type RegistrationStatus = 'pending_review' | 'approved' | 'rejected'

export type RegistrationSummary = {
  id: number
  number: number
  status: RegistrationStatus
  course_id: number
  course_title: string
  name: string
  phone: string
  price_shown: string
  amount_sdg: string
  created_at: string
  duplicate_receipt: boolean
}

export type UploadedFile = { id: number; content_type: string; duplicate: boolean }

export type Registration = RegistrationSummary & {
  answers: { key: string; label: string; type: string; text?: string; file?: UploadedFile }[] | null
  receipts: UploadedFile[] | null
  reject_reason: string
  reviewed_at: string | null
  reviewed_by: string
}

export type PausedChat = {
  id: number
  name: string
  phone: string
  reason: 'asked_human' | 'staff_replied'
  paused_until: string
  updated_at: string
}

export type TenantStatus = 'pending' | 'active' | 'suspended'

export type AdminTenant = {
  id: number
  name: string
  owner_phone: string
  owner_email: string
  status: TenantStatus
  created_at: string
  devices: number
  connected: number
  bot_mode: BotSettings['mode']
  auto_reply_until: string | null
}

export type AdminDevice = {
  id: number
  tenant_id: number
  tenant_name: string
  role: Device['role']
  jid: string
  status: Device['status']
  last_seen_at: string | null
  paired_at: string | null
}

export type AdminTenantDetail = AdminTenant & {
  entitlements: { id: number; module: string; starts_at: string; expires_at: string; created_at: string }[]
  device_list: AdminDevice[]
  audit: { action: string; actor: string; details: Record<string, unknown>; created_at: string }[]
}

export type Plan = { id: number; module: string; name: string; price_sdg: string; period_days: number; active?: boolean }

export type PlatformAccount = { id?: number; label: string; account_name: string; account_number: string }

export type SubscriptionPayment = {
  id: number
  plan_name: string
  months: number
  amount_sdg: string
  status: 'pending' | 'approved' | 'rejected'
  reject_reason: string
  created_at: string
}

export type SubscriptionOverview = {
  modules: { module: string; until: string | null }[]
  plans: Plan[]
  accounts: PlatformAccount[]
  payments: SubscriptionPayment[]
}

export type AdminPayment = {
  id: number
  tenant_id: number
  tenant_name: string
  plan_name: string
  module: string
  months: number
  amount_sdg: string
  receipt_file_id: number
  status: SubscriptionPayment['status']
  reject_reason: string
  created_at: string
  reviewed_at: string | null
}

export type WAGroup = { jid: string; name: string; is_admin: boolean; is_announce: boolean; checked_at: string }

export type ScheduledMessage = {
  id: number
  offset_days: number
  time_of_day: string
  send_at: string
  body: string
  group_action: 'none' | 'open' | 'close'
  status: 'pending' | 'sent' | 'failed' | 'missed'
  sent_at: string | null
  error: string
}

export type CourseSchedule = {
  course_id: number
  title: string
  starts_on: string
  device_id: number
  group_jid: string
  messages: ScheduledMessage[]
}
