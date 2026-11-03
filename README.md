# مركز (markaz)

منصة SaaS لبوت واتساب، للمراكز التدريبية وأصحاب الخدمات الرقمية. البوت بيرد على الاستفسارات، وبيسجّل الطلاب ويستلم إيصالات الدفع للمراجعة، وبيرسل الرسائل المجدولة لقروبات الدورات. كل ميزة لها اشتراك منفصل.

خطة المنتج الكاملة (القرارات، الرحلات، الشاشات، مخطط البيانات) في [مستند التخطيط](https://claude.ai/artifact/RkJy9P88pHEK92tKHVQHxC).

## الحالة

| الجزء | الحالة |
| --- | --- |
| الحسابات وتسجيل الدخول | جاهز |
| ربط أرقام واتساب بالـ QR، وأكتر من رقم للمركز | جاهز |
| الحماية من الحظر (فواصل، كتابة، حد بالدقيقة) | جاهز في طبقة الإرسال |
| الرد والتسجيل، المراجعة، الرسائل المجدولة | لسه |
| لوحة الأدمن والاشتراكات | لسه |

## التشغيل محلياً

المطلوب: Go 1.27، Node 24، Docker.

```bash
docker compose up -d                 # Postgres
cp .env.example .env
set -a; . ./.env; set +a
go run ./cmd/markaz                  # API على :8080، والـ migrations بتشتغل براها في dev
```

في نافذة تانية:

```bash
cd web
npm install
npm run dev                          # الواجهة على :5173، وبتحوّل /api للـ Go server
```

في وضع `dev` المراكز الجديدة بتتفعّل مباشرة، عشان تقدر تجرّب ربط الأرقام من غير لوحة أدمن.

## الاختبارات

```bash
go test ./...                        # اختبارات الوحدة
MARKAZ_TEST_DATABASE_URL=postgres://markaz:markaz@localhost:5432/markaz?sslmode=disable go test ./...
cd web && npm run lint && npm run build
```

اختبارات قاعدة البيانات بتعمل قاعدة مؤقتة لكل اختبار وبتمسحها، وبتتخطى براها لو المتغير ما موجود.

## هيكل المشروع

```
cmd/markaz/            نقطة البداية: serve و migrate
internal/config/       الإعدادات من متغيرات البيئة
internal/platform/db/  الاتصال بـ Postgres والـ migrations
internal/account/      المراكز والمستخدمين والجلسات
internal/wa/           اتصالات واتساب (whatsmeow)، الإرسال المنظّم، قفل الجلسة
internal/jobs/         المهام الخلفية (River)
internal/httpapi/      الـ API اللي بتستخدمه الواجهة
web/                   الواجهة: React و Vite و Tailwind، عربي RTL
docs/                  المعمارية والقرارات
```

التفاصيل في [docs/architecture.md](docs/architecture.md)، وأسباب القرارات الكبيرة في [docs/decisions](docs/decisions).
