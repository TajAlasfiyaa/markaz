import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'

type DemoMessage = {
  from: 'student' | 'bot' | 'system'
  text: string
  time?: string
}

type Scenario = {
  id: 'registration' | 'handoff' | 'schedule'
  label: string
  chatTitle: string
  chatStatus: string
  caption: string
  messages: DemoMessage[]
}

const scenarios: Scenario[] = [
  {
    id: 'registration',
    label: 'التسجيل بالإيصال',
    chatTitle: 'بوت التسجيل — مركز النور',
    chatStatus: 'متصل الآن',
    caption: 'الطالب يختار الدورة، يعبّي بياناته، ويرفع الإيصال — وبعد موافقتك بيوصله رابط القروب تلقائياً.',
    messages: [
      { from: 'student', text: 'السلام عليكم، داير تفاصيل الدورات المتاحة', time: '10:12' },
      {
        from: 'bot',
        text: 'وعليكم السلام، أهلاً بيك في مركز النور.\nاختار رقم الدورة الداير تسجّل فيها:\n1️⃣ دورة بايثون للمبتدئين\n2️⃣ دورة التصميم الجرافيكي\n0️⃣ التحدث مع موظف',
        time: '10:12',
      },
      { from: 'student', text: '1', time: '10:13' },
      {
        from: 'bot',
        text: 'ممتاز! اكتب اسمك الرباعي، وبعدها برسل ليك تفاصيل التحويل على حسابات المركز المعتمدة عشان ترفع صورة الإيصال.',
        time: '10:13',
      },
      { from: 'system', text: 'تم إرسال الإيصال ← مراجعة وقبول من لوحة المركز' },
      {
        from: 'bot',
        text: 'مبروك! تم قبول تسجيلك في دورة بايثون للمبتدئين.\nده رابط قروب الطلاب، نورّتنا!',
        time: '10:18',
      },
    ],
  },
  {
    id: 'handoff',
    label: 'تحويل لموظف',
    chatTitle: 'بوت التسجيل — مركز النور',
    chatStatus: 'متوقف مؤقتاً في المحادثة',
    caption: 'لو الطالب طلب موظف أو إنت ردّيت من تلفونك، البوت بيوقف مؤقتاً ويبعت تنبيه فوري لفريقك.',
    messages: [
      { from: 'student', text: 'عندي استفسار خاص عن موعد المحاضرات المسائية، ممكن أتكلم مع موظف؟', time: '02:05' },
      {
        from: 'bot',
        text: 'حاضر، حوّلت محادثتك لأحد موظفينا وهيرد عليك في أقرب وقت.',
        time: '02:05',
      },
      { from: 'system', text: 'إشعار واتساب لفريق المركز: محادثة جديدة منتظرة موظف' },
      { from: 'student', text: 'شكراً، منتظر الرد', time: '02:06' },
      { from: 'system', text: 'البوت متوقف في المحادثة دي لحدي ما تضغط «رجّع البوت» من اللوحة' },
    ],
  },
  {
    id: 'schedule',
    label: 'رسائل القروبات',
    chatTitle: 'قروب: دورة بايثون — الدفعة الجديدة',
    chatStatus: 'جدولة تلقائية حسب تاريخ البداية',
    caption: 'سلسلة رسائل مربوطة بتاريخ بداية الدورة: تذكير، فتح القروب قبل المحاضرة، ثم قفله تلقائياً.',
    messages: [
      { from: 'system', text: 'قبل البداية بيوم — الساعة 08:00 مساءً' },
      {
        from: 'bot',
        text: 'تذكير: بكرة إن شاء الله بتبدأ دورة بايثون. جهّز نفسك، وبنرسل تفاصيل اليوم الأول الصباح.',
        time: '20:00',
      },
      { from: 'system', text: 'يوم البداية — تم فتح القروب تلقائياً قبل الرسالة' },
      {
        from: 'bot',
        text: 'صباح الخير! اليوم أول يوم في الدورة. القروب مفتوح هسع لأسئلتكم واستفساراتكم.',
        time: '09:00',
      },
      { from: 'system', text: 'بعد ساعتين — أُرسلت رسالة الختام وتم قفل القروب تلقائياً' },
    ],
  },
]

const features: { title: string; body: string; icon: ReactNode }[] = [
  {
    title: 'بوت الرد الآلي والتسجيل',
    body: 'يرد على استفسارات الطلاب بقوائم واضحة وأسئلة شائعة، ويجمع بيانات التسجيل (نص، صورة، أو PDF) ويحفظ إيصال الدفع منظّم في اللوحة.',
    icon: (
      <path
        strokeLinecap="round"
        strokeLinejoin="round"
        d="M8.625 12a.375.375 0 1 1-.75 0 .375.375 0 0 1 .75 0Zm0 0H8.25m4.125 0a.375.375 0 1 1-.75 0 .375.375 0 0 1 .75 0Zm0 0H12m4.125 0a.375.375 0 1 1-.75 0 .375.375 0 0 1 .75 0Zm0 0h-.375M21 12c0 4.556-4.03 8.25-9 8.25a9.764 9.764 0 0 1-2.555-.337A5.972 5.972 0 0 1 5.41 20.97a5.969 5.969 0 0 1-.474-.065 4.48 4.48 0 0 0 .978-2.025c.09-.457-.133-.901-.467-1.226C3.93 16.178 3 14.189 3 12c0-4.556 4.03-8.25 9-8.25s9 3.694 9 8.25Z"
      />
    ),
  },
  {
    title: 'مراجعة المسجلين وقرار فوري',
    body: 'كل طلب بيظهر ببيانات الطالب وصورة الإيصال في مكان واحد. اقبل أو ارفض بضغطة زر، والبوت بيبلّغ الطالب ويرسل ليه رابط قروب الدورة تلقائياً.',
    icon: (
      <path
        strokeLinecap="round"
        strokeLinejoin="round"
        d="M9 12.75 11.25 15 15 9.75M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z"
      />
    ),
  },
  {
    title: 'حسابات الدفع وسعر الدولار اليومي',
    body: 'أضف حسابات المركز البنكية ورتّبها، وحدّث سعر الدولار اليومي من مكان واحد عشان رسوم الدورات المسعّرة بالدولار تتحسب بالجنيه تلقائياً.',
    icon: (
      <path
        strokeLinecap="round"
        strokeLinejoin="round"
        d="M2.25 18.75a60.07 60.07 0 0 1 15.797 2.101c.727.198 1.453-.342 1.453-1.096V18.75M3.75 4.5v.75A.75.75 0 0 1 3 6h-.75m0 0v-.375c0-.621.504-1.125 1.125-1.125H20.25M2.25 6v9m18-10.5v.75c0 .414.336.75.75.75h.75m-1.5-1.5h.375c.621 0 1.125.504 1.125 1.125v9.75c0 .621-.504 1.125-1.125 1.125h-.375m1.5-1.5H21a.75.75 0 0 0-.75.75v.75m0 0H3.75m0 0h-.375a1.125 1.125 0 0 1-1.125-1.125V15m1.5 1.5v-.75A.75.75 0 0 0 3 15h-.75M15 10.5a3 3 0 1 1-6 0 3 3 0 0 1 6 0Zm3 0h.008v.008H18V10.5Zm-12 0h.008v.008H6V10.5Z"
      />
    ),
  },
  {
    title: 'تحويل لموظف وتنبيهات للفريق',
    body: 'أي طالب يطلب موظف — أو أي محادثة ترد عليها بنفسك من التلفون — البوت بيوقف فيها مؤقتاً ويبعت تنبيه واتساب لطاقم المركز.',
    icon: (
      <path
        strokeLinecap="round"
        strokeLinejoin="round"
        d="M15 19.128a9.38 9.38 0 0 0 2.625.372 9.337 9.337 0 0 0 4.121-.952 4.125 4.125 0 0 0-7.533-2.493M15 19.128v-.003c0-1.113-.285-2.16-.786-3.07M15 19.128v.106A12.318 12.318 0 0 1 8.624 21c-2.331 0-4.512-.645-6.374-1.766l-.001-.109a6.375 6.375 0 0 1 11.964-3.07M12 6.375a3.375 3.375 0 1 1-6.75 0 3.375 3.375 0 0 1 6.75 0Zm8.25 2.25a2.625 2.625 0 1 1-5.25 0 2.625 2.625 0 0 1 5.25 0Z"
      />
    ),
  },
  {
    title: 'رسائل مجدولة لقروبات الدورات',
    body: 'جهّز سلسلة رسائل مرتبطة بتاريخ بداية الدورة، ولو اتغيّر التاريخ بتتحرك كل المواعيد معاه تلقائياً — مع فتح وقفل القروب في مواعيده.',
    icon: (
      <path
        strokeLinecap="round"
        strokeLinejoin="round"
        d="M6.75 3v2.25M17.25 3v2.25M3 18.75V7.5a2.25 2.25 0 0 1 2.25-2.25h13.5A2.25 2.25 0 0 1 21 7.5v11.25m-18 0A2.25 2.25 0 0 0 5.25 21h13.5A2.25 2.25 0 0 0 21 18.75m-18 0v-7.5A2.25 2.25 0 0 1 5.25 9h13.5A2.25 2.25 0 0 1 21 11.25v7.5"
      />
    ),
  },
  {
    title: 'حماية للرقم وأكتر من رقم للمركز',
    body: 'فواصل عشوائية بين الرسائل، مؤشر كتابة طبيعي، وحد إرسال بالدقيقة، مع إمكانية ربط رقم خاص بالتسجيل ورقم تاني للقروبات والنشر.',
    icon: (
      <path
        strokeLinecap="round"
        strokeLinejoin="round"
        d="M9 12.75 11.25 15 15 9.75m-3-7.036A11.959 11.959 0 0 1 3.598 6 11.99 11.99 0 0 0 3 9.749c0 5.592 3.824 10.29 9 11.623 5.176-1.332 9-6.03 9-11.622 0-1.31-.21-2.571-.598-3.751h-.152c-3.196 0-6.1-1.248-8.25-3.285Z"
      />
    ),
  },
]

const steps = [
  {
    number: '1',
    title: 'سجّل مركزك واربط رقمك بالـ QR',
    body: 'أنشئ حساب مركزك، وبعد التفعيل اربط رقم الواتساب بمسح كود الـ QR زي واتساب ويب — بدون تطبيقات إضافية.',
  },
  {
    number: '2',
    title: 'أضف دوراتك وحسابات الدفع',
    body: 'حدّد الدورات المتاحة، الحقول المطلوبة من الطالب، الأسئلة الشائعة، وحسابات الدفع، وجدول رسائل القروبات.',
  },
  {
    number: '3',
    title: 'جرّب بأمان ثم أطلقه للطلاب',
    body: 'ابدأ بوضع «تجربة» عشان تختبر المسار كامل على رقمك الخاص، ولما تطمّن حوّله لوضع «شغال» بضغطة واحدة.',
  },
]

const faqs = [
  {
    q: 'هل محتاج رقم واتساب جديد ولا بقدر أستخدم رقم المركز الحالي؟',
    a: 'بتقدر تربط رقم المركز الحالي مباشرة عبر الـ QR وتفضل تستخدمه من التلفون عادي، أو تربط أكتر من رقم وتفصل بين رقم التسجيل ورقم القروبات.',
  },
  {
    q: 'لو ردّيت على طالب بنفسي من التلفون، هل البوت حيتدخل في المحادثة؟',
    a: 'لا. النظام بيميز الرسائل البيرسلها البوت عن الرسائل البتكتبها إنت من التلفون؛ أول ما ترد بنفسك البوت بيوقف مؤقتاً في المحادثة دي وتقدر ترجّعه متين ما داير من صفحة المحادثات.',
  },
  {
    q: 'هل بقدر أجرّب البوت قبل ما يشوفوه الطلاب؟',
    a: 'نعم. البوت بيبدأ في وضع «موقف»، وعندك وضع «تجربة» بتحدد فيه أرقام معينة بس يرد عليها البوت عشان تراجع كل الرسائل وتجرب التسجيل والإيصالات بنفسك قبل الإطلاق.',
  },
  {
    q: 'كيف بتشتغل الرسائل المجدولة لقروبات الدورات؟',
    a: 'بتربط الدورة بقروب الواتساب وتختار سلسلة جاهزة أو تكتب رسايلك بمواعيد محسوبة من تاريخ بداية الدورة. لو أجّلت بداية الدورة، كل الرسائل الما اترسلت بتتحرك تلقائياً، ولو الرقم أدمن في القروب بيقدر يفتحه ويقفله في مواعيده.',
  },
  {
    q: 'هل لازم أشترك في كل الميزات مع بعض؟',
    a: 'لا، كل ميزة لها اشتراك منفصل، فبتقدر تبدأ بميزة الرد الآلي والتسجيل أو تضيف رسائل القروبات المجدولة حسب احتياج مركزك.',
  },
]

const primaryLinkClass =
  'inline-flex min-h-11 items-center justify-center rounded-lg bg-brand-600 px-5 py-2.5 text-sm font-medium text-white shadow-xs transition-colors hover:bg-brand-700 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600'

const secondaryLinkClass =
  'inline-flex min-h-11 items-center justify-center rounded-lg border border-stone-300 bg-white px-5 py-2.5 text-sm font-medium text-stone-800 transition-colors hover:bg-stone-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600'

export function LandingPage() {
  const [activeScenario, setActiveScenario] = useState<Scenario['id']>('registration')
  const current = scenarios.find((s) => s.id === activeScenario) ?? scenarios[0]

  return (
    <div className="min-h-dvh bg-stone-50 text-stone-900">
      <a
        href="#main-content"
        className="skip-link rounded-lg bg-brand-700 px-4 py-2 text-sm font-medium text-white shadow-md focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-500"
      >
        تخطي للمحتوى
      </a>

      <header className="sticky top-0 z-30 border-b border-stone-200/80 bg-white/90 backdrop-blur-sm">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-4 px-4 py-3.5 md:px-8">
          <div className="flex items-center gap-8">
            <Link
              to="/"
              className="flex items-center gap-2 text-lg font-semibold text-brand-700 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600"
            >
              <span
                aria-hidden="true"
                className="grid size-8 place-items-center rounded-lg bg-brand-600 text-sm font-semibold text-white"
              >
                م
              </span>
              <span>مركز</span>
            </Link>
            <nav aria-label="الرئيسي" className="hidden md:block">
              <ul className="flex items-center gap-6 text-sm text-stone-600">
                <li>
                  <a
                    href="#features"
                    className="rounded-md px-1 py-1 hover:text-stone-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600"
                  >
                    الميزات
                  </a>
                </li>
                <li>
                  <a
                    href="#how-it-works"
                    className="rounded-md px-1 py-1 hover:text-stone-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600"
                  >
                    كيف بيشتغل
                  </a>
                </li>
                <li>
                  <a
                    href="#faq"
                    className="rounded-md px-1 py-1 hover:text-stone-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600"
                  >
                    أسئلة شائعة
                  </a>
                </li>
              </ul>
            </nav>
          </div>
          <div className="flex items-center gap-2 sm:gap-3">
            <Link to="/login" className={`${secondaryLinkClass} px-3.5 sm:px-4`}>
              تسجيل الدخول
            </Link>
            <Link to="/signup" className={`${primaryLinkClass} px-3.5 sm:px-4`}>
              سجّل مركزك
            </Link>
          </div>
        </div>
      </header>

      <main>
        {/* Hero */}
        <section className="border-b border-stone-200/80 bg-gradient-to-b from-brand-50/70 via-stone-50 to-stone-50">
          <div className="mx-auto grid max-w-6xl items-center gap-10 px-4 py-12 md:px-8 md:py-20 lg:grid-cols-12 lg:gap-12">
            <div className="space-y-6 lg:col-span-6">
              <p className="inline-flex items-center gap-2 rounded-full border border-brand-100 bg-white px-3.5 py-1 text-xs font-medium text-brand-700 shadow-2xs">
                <span aria-hidden="true" className="size-2 rounded-full bg-brand-500" />
                للمراكز التدريبية وأصحاب الخدمات الرقمية
              </p>

              <h1
                id="main-content"
                tabIndex={-1}
                className="text-3xl leading-snug font-semibold tracking-tight text-stone-900 outline-none sm:text-4xl sm:leading-tight"
              >
                خلّي واتساب مركزك يردّ على الطلاب، يستلم الإيصالات، ويدير قروبات الدورات براه
              </h1>

              <p className="max-w-xl text-base leading-relaxed text-stone-600 sm:text-lg">
                بدل ما فريقك يعيد نفس الردود كل يوم ويضيع الإيصالات وسط الشاتات — «مركز» بيرتّب التسجيل، يراجع معاك الدفع،
                ويجدول رسائل قروباتك من لوحة عربية واحدة، مع حماية لرقم الواتساب.
              </p>

              <div className="flex flex-wrap items-center gap-3 pt-1">
                <Link to="/signup" className={primaryLinkClass}>
                  سجّل مركزك
                </Link>
                <a href="#how-it-works" className={secondaryLinkClass}>
                  شوف كيف بيشتغل
                </a>
              </div>

              <ul role="list" className="flex flex-wrap gap-x-5 gap-y-2 pt-2 text-sm text-stone-600">
                <li className="flex items-center gap-1.5">
                  <CheckIcon />
                  <span>ربط مباشر بالـ <span lang="en">QR</span></span>
                </li>
                <li className="flex items-center gap-1.5">
                  <CheckIcon />
                  <span>وضع تجربة آمن قبل الإطلاق</span>
                </li>
                <li className="flex items-center gap-1.5">
                  <CheckIcon />
                  <span>توقف تلقائي لما يرد موظف</span>
                </li>
              </ul>
            </div>

            {/* Interactive WhatsApp Preview */}
            <div className="lg:col-span-6">
              <div className="rounded-2xl border border-stone-200 bg-white p-3 shadow-sm sm:p-4">
                <div className="mb-3 flex flex-wrap gap-1.5" role="group" aria-label="اختر مثالاً لمحادثة واتساب">
                  {scenarios.map((s) => {
                    const active = s.id === current.id
                    return (
                      <button
                        key={s.id}
                        type="button"
                        aria-pressed={active}
                        onClick={() => setActiveScenario(s.id)}
                        className={`min-h-10 flex-1 rounded-lg px-3 py-2 text-xs font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600 sm:text-sm ${
                          active
                            ? 'bg-brand-600 text-white'
                            : 'bg-stone-100 text-stone-700 hover:bg-stone-200/70'
                        }`}
                      >
                        {s.label}
                      </button>
                    )
                  })}
                </div>

                <div className="overflow-hidden rounded-xl border border-stone-200">
                  <div className="flex items-center justify-between bg-brand-700 px-4 py-3 text-white">
                    <div className="flex items-center gap-2.5">
                      <span
                        aria-hidden="true"
                        className="grid size-8 shrink-0 place-items-center rounded-full bg-white/15 text-xs font-semibold"
                      >
                        م
                      </span>
                      <div>
                        <p className="text-sm font-medium">{current.chatTitle}</p>
                        <p className="text-xs text-brand-100">{current.chatStatus}</p>
                      </div>
                    </div>
                  </div>

                  <ol
                    role="list"
                    aria-live="polite"
                    className="space-y-2.5 bg-stone-100/90 p-3.5 text-sm sm:p-4"
                  >
                    {current.messages.map((m, idx) => {
                      if (m.from === 'system') {
                        return (
                          <li key={idx} className="flex justify-center">
                            <span className="rounded-full border border-stone-200 bg-white/90 px-3 py-1 text-center text-xs text-stone-600">
                              {m.text}
                            </span>
                          </li>
                        )
                      }
                      const isBot = m.from === 'bot'
                      return (
                        <li key={idx} className={`flex ${isBot ? 'justify-end' : 'justify-start'}`}>
                          <div
                            className={`max-w-[85%] rounded-2xl px-3.5 py-2.5 shadow-2xs ${
                              isBot
                                ? 'rounded-tl-sm bg-brand-50 text-stone-900 ring-1 ring-brand-100'
                                : 'rounded-tr-sm bg-white text-stone-800 ring-1 ring-stone-200/70'
                            }`}
                          >
                            <p className="leading-relaxed whitespace-pre-line">{m.text}</p>
                            {m.time && (
                              <p className="mt-1 text-left text-[11px] text-stone-400" dir="ltr">
                                {m.time}
                              </p>
                            )}
                          </div>
                        </li>
                      )
                    })}
                  </ol>
                </div>

                <p className="mt-3 text-xs leading-relaxed text-stone-500 sm:text-sm">{current.caption}</p>
              </div>
            </div>
          </div>
        </section>

        {/* Features */}
        <section id="features" className="mx-auto max-w-6xl px-4 py-16 md:px-8 md:py-20">
          <div className="max-w-2xl space-y-2">
            <p className="text-sm font-medium text-brand-700">كل ما يحتاجه مركزك في مكان واحد</p>
            <h2 className="text-2xl font-semibold sm:text-3xl">
              مبني لطريقة شغل المراكز التدريبية في الواقع
            </h2>
            <p className="text-stone-600">
              ما مجرد ردود آلية جاهزة — مسار متكامل من أول رسالة للطالب لحدي ما يدخل قروب الدورة ويتابع محاضراته.
            </p>
          </div>

          <ul role="list" className="mt-10 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {features.map((f) => (
              <li
                key={f.title}
                className="flex flex-col gap-3 rounded-xl border border-stone-200 bg-white p-5 shadow-2xs"
              >
                <span
                  aria-hidden="true"
                  className="grid size-10 place-items-center rounded-lg bg-brand-50 text-brand-700"
                >
                  <svg
                    aria-hidden="true"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth={1.75}
                    className="size-5"
                  >
                    {f.icon}
                  </svg>
                </span>
                <h3 className="text-base font-semibold text-stone-900">{f.title}</h3>
                <p className="text-sm leading-relaxed text-stone-600">{f.body}</p>
              </li>
            ))}
          </ul>

          <div className="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-dashed border-stone-300 bg-white px-5 py-4 text-sm">
            <div className="flex items-center gap-2.5">
              <span className="rounded-full bg-stone-100 px-2.5 py-0.5 text-xs font-medium text-stone-600">
                قريباً
              </span>
              <p className="font-medium text-stone-800">النشر الجماعي المنظّم</p>
            </div>
            <p className="text-stone-500">إرسال إعلانات الدورات الجديدة بضوابط حماية للرقم واشتراك منفصل.</p>
          </div>
        </section>

        {/* How it works */}
        <section
          id="how-it-works"
          className="border-y border-stone-200/80 bg-white"
        >
          <div className="mx-auto max-w-6xl px-4 py-16 md:px-8 md:py-20">
            <div className="max-w-2xl space-y-2">
              <p className="text-sm font-medium text-brand-700">بداية سريعة بدون تعقيد تقني</p>
              <h2 className="text-2xl font-semibold sm:text-3xl">
                كيف تبدأ مع «مركز» في 3 خطوات؟
              </h2>
            </div>

            <ol role="list" className="mt-10 grid gap-6 md:grid-cols-3">
              {steps.map((step) => (
                <li
                  key={step.number}
                  className="space-y-3 rounded-xl border border-stone-200 bg-stone-50/70 p-6"
                >
                  <span
                    aria-hidden="true"
                    className="inline-flex size-9 items-center justify-center rounded-full bg-brand-600 text-sm font-semibold text-white"
                  >
                    {step.number}
                  </span>
                  <h3 className="text-base font-semibold text-stone-900">{step.title}</h3>
                  <p className="text-sm leading-relaxed text-stone-600">{step.body}</p>
                </li>
              ))}
            </ol>
          </div>
        </section>

        {/* FAQ */}
        <section
          id="faq"
          aria-labelledby="faq-heading"
          className="faq-accordion mx-auto max-w-3xl px-4 py-16 md:px-8 md:py-20"
        >
          <div className="space-y-2">
            <p className="text-sm font-medium text-brand-700">أسئلة شائعة</p>
            <h2 id="faq-heading" className="text-2xl font-semibold sm:text-3xl">
              إجابات سريعة قبل ما تبدأ
            </h2>
          </div>

          <div className="mt-8 divide-y divide-stone-200 rounded-xl border border-stone-200 bg-white shadow-2xs">
            {faqs.map((item) => (
              <details key={item.q} className="group px-5 py-4">
                <summary className="min-h-8 text-sm font-semibold text-stone-900 select-none focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-brand-600 sm:text-base">
                  {item.q}
                </summary>
                <p className="pt-3 ps-7 text-sm leading-relaxed text-stone-600">{item.a}</p>
              </details>
            ))}
          </div>
        </section>

        {/* Final CTA */}
        <section className="mx-auto max-w-6xl px-4 pb-16 md:px-8 md:pb-20">
          <div className="flex flex-col items-start justify-between gap-6 rounded-2xl bg-brand-900 px-6 py-10 text-white sm:px-10 md:flex-row md:items-center">
            <div className="max-w-xl space-y-2">
              <h2 className="text-2xl font-semibold sm:text-3xl">
                جاهز تنظّم تسجيل طلابك وتوفّر وقت فريقك؟
              </h2>
              <p className="text-sm leading-relaxed text-brand-100 sm:text-base">
                أنشئ حساب مركزك هسع، جهّز دوراتك، وجرّب البوت بنفسك في وضع التجربة قبل ما تفتحه للطلاب.
              </p>
            </div>
            <div className="flex flex-wrap gap-3">
              <Link
                to="/signup"
                className="inline-flex min-h-11 items-center justify-center rounded-lg bg-white px-5 py-2.5 text-sm font-semibold text-brand-900 transition-colors hover:bg-brand-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              >
                سجّل مركزك
              </Link>
              <Link
                to="/login"
                className="inline-flex min-h-11 items-center justify-center rounded-lg border border-white/30 px-5 py-2.5 text-sm font-medium text-white transition-colors hover:bg-white/10 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              >
                تسجيل الدخول
              </Link>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t border-stone-200 bg-white">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-4 py-6 text-sm text-stone-500 md:px-8">
          <div className="flex items-center gap-2">
            <span className="font-semibold text-brand-700">مركز</span>
            <span aria-hidden="true">·</span>
            <span>منصة بوت واتساب للمراكز التدريبية والخدمات الرقمية</span>
          </div>
          <nav aria-label="التذييل">
            <ul className="flex items-center gap-5">
              <li>
                <Link
                  to="/signup"
                  className="hover:text-stone-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600"
                >
                  سجّل مركزك
                </Link>
              </li>
              <li>
                <Link
                  to="/login"
                  className="hover:text-stone-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600"
                >
                  تسجيل الدخول
                </Link>
              </li>
            </ul>
          </nav>
        </div>
      </footer>
    </div>
  )
}

function CheckIcon() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 20 20"
      fill="currentColor"
      className="size-4 shrink-0 text-brand-600"
    >
      <path
        fillRule="evenodd"
        d="M16.704 4.153a.75.75 0 0 1 .143 1.052l-8 10.5a.75.75 0 0 1-1.127.075l-4.5-4.5a.75.75 0 0 1 1.06-1.06l3.894 3.893 7.48-9.817a.75.75 0 0 1 1.05-.143Z"
        clipRule="evenodd"
      />
    </svg>
  )
}
