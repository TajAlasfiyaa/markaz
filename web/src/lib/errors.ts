import { ApiError } from './api.ts'

// Arabic text for the reason codes the API puts in error fields.
const fieldMessages: Record<string, string> = {
  required: 'هذا الحقل مطلوب',
  invalid: 'القيمة غير صحيحة',
  too_long: 'النص أطول من المسموح',
  taken: 'البريد مسجّل من قبل',
}

// fieldError returns the message for one form field, if the API rejected it.
export function fieldError(err: unknown, name: string, overrides: Record<string, string> = {}): string | undefined {
  if (!(err instanceof ApiError)) return undefined
  const raw = err.fields[name]
  if (!raw) return undefined
  return overrides[raw] ?? fieldMessages[raw] ?? raw
}
