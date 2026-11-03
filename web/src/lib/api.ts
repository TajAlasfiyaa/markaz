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
  const res = await fetch(`/api${path}`, {
    method: init.method ?? 'GET',
    credentials: 'same-origin',
    headers: init.body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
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
