import { Link } from 'react-router'

export function NotFoundPage() {
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-3 px-4 text-center">
      <h1 className="text-2xl font-semibold">الصفحة غير موجودة</h1>
      <Link to="/" className="font-medium text-brand-700 hover:underline">
        رجوع للرئيسية
      </Link>
    </main>
  )
}
