package bot

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/TajAlasfiyaa/markaz/internal/catalog"
)

// Everything the bot says lives here, in the Sudanese Arabic of the
// dashboard. Numbered choices use keycap emoji, which students tap less
// wrongly than plain digits.

var keycaps = []string{"0️⃣", "1️⃣", "2️⃣", "3️⃣", "4️⃣", "5️⃣", "6️⃣", "7️⃣", "8️⃣", "9️⃣"}

// choice renders n as a keycap, or as "n." past 9.
func choice(n int) string {
	if n >= 0 && n < len(keycaps) {
		return keycaps[n]
	}
	return strconv.Itoa(n) + "."
}

func welcomeText(st Settings) string {
	if w := strings.TrimSpace(st.Welcome); w != "" {
		return w
	}
	return fmt.Sprintf("أهلاً بيك في %s 👋", st.CenterName)
}

func menuText(st Settings) string {
	var b strings.Builder
	b.WriteString("اختار رقم من القائمة:\n\n")
	b.WriteString(choice(1) + " الدورات المتاحة والتسجيل\n")
	if len(st.FAQ) > 0 {
		b.WriteString(choice(2) + " أسئلة شائعة\n")
	}
	b.WriteString(choice(9) + " التحدث مع موظف\n\n")
	b.WriteString("وفي أي وقت اكتب 0 عشان ترجع للقائمة.")
	return b.String()
}

const (
	notUnderstood  = "ما فهمت اختيارك 🙏"
	noVoice        = "معليش، ما بقدر أسمع الرسائل الصوتية أو أشوف الفيديو. اكتب لي نص أو اختار رقم."
	noOpenCourses  = "مافي دورات مفتوحة للتسجيل حالياً. تابعنا، وبنعلن عن الدورات الجاية قريب."
	humanHandoff   = "تمام، حوّلتك لموظف وحيرد عليك قريب إن شاء الله.\nلو دايرني أرجع ليك، اكتب 0."
	courseGone     = "الدورة دي ما متاحة للتسجيل هسع."
	priceProblem   = "حصلت مشكلة في تحديد سعر الدورة. اكتب 9 عشان يتواصل معاك موظف."
	noAccounts     = "تفاصيل الدفع ما جاهزة هسع. اكتب 9 عشان يتواصل معاك موظف ويكمّل معاك."
	needText       = "محتاجين نص هنا، ما صورة أو ملف."
	needImage      = "محتاجين صورة هنا. رسّلها كصورة من المعرض أو الكاميرا."
	needImageOrPDF = "محتاجين صورة أو ملف PDF هنا."
	tooLong        = "النص طويل شديد، اختصره لو سمحت."
	tooLarge       = "الملف كبير شديد. رسّل صورة أو PDF أصغر."
	fileFailed     = "ما قدرت أستلم الملف، رسّله تاني لو سمحت."
	cancelled      = "اتلغى التسجيل."
)

func courseListText(courses []catalog.Course, rate string) string {
	var b strings.Builder
	b.WriteString("الدورات المتاحة:\n\n")
	for i, c := range courses {
		fmt.Fprintf(&b, "%s %s", choice(i+1), c.Title)
		if amount, ok := amountSDG(c, rate); ok {
			fmt.Fprintf(&b, " (%s جنيه)", formatAmount(amount))
		}
		b.WriteString("\n")
	}
	b.WriteString("\nاكتب رقم الدورة عشان تعرف تفاصيلها.")
	return b.String()
}

func courseText(c catalog.Course, rate string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "*%s*\n", c.Title)
	if c.Description != "" {
		fmt.Fprintf(&b, "\n%s\n", c.Description)
	}
	b.WriteString("\n")
	if amount, ok := amountSDG(c, rate); ok {
		fmt.Fprintf(&b, "💰 الرسوم: %s جنيه\n", formatAmount(amount))
	}
	if c.StartsOn != "" {
		fmt.Fprintf(&b, "📅 البداية: %s\n", formatDay(c.StartsOn))
	}
	fmt.Fprintf(&b, "\n%s سجّل في الدورة\n%s القائمة الرئيسية", choice(1), choice(0))
	return b.String()
}

func fieldPrompt(f Field, index, total int) string {
	var what string
	switch f.Type {
	case "image":
		what = "رسّل " + f.Label + " (صورة)"
	case "file":
		what = "رسّل " + f.Label + " (صورة أو PDF)"
	default:
		what = "اكتب " + f.Label
	}
	return fmt.Sprintf("(%d من %d) %s", index+1, total, what)
}

func registrationStarted(c catalog.Course) string {
	return fmt.Sprintf("ممتاز! بنبدأ تسجيلك في *%s*.\nلو دايرت تلغي في أي وقت اكتب 0.", c.Title)
}

func paymentText(amount string, accounts []catalog.PaymentAccount) string {
	var b strings.Builder
	fmt.Fprintf(&b, "آخر خطوة: الدفع 💳\n\nالمبلغ المطلوب: *%s جنيه*\n\nحوّل على واحد من الحسابات دي:\n", formatAmount(amount))
	for _, a := range accounts {
		fmt.Fprintf(&b, "\n🏦 *%s*\nالاسم: %s\nالرقم: %s\n", a.Label, a.AccountName, a.AccountNumber)
	}
	b.WriteString("\nبعد التحويل رسّل صورة الإشعار أو ملف PDF هنا.")
	return b.String()
}

func receivedText(number int) string {
	return fmt.Sprintf("✅ تم استلام طلبك رقم #%d.\nبنراجع الإشعار ونرد عليك قريب إن شاء الله.", number)
}

func pendingText(number int) string {
	return fmt.Sprintf("طلبك رقم #%d قيد المراجعة، وبنرد عليك أول ما نراجعه.\nاكتب 0 للقائمة الرئيسية.", number)
}

// amountSDG is what a student pays for c: its price, or the dollar price at
// rate rounded to whole pounds. ok is false for a dollar course with no rate.
func amountSDG(c catalog.Course, rate string) (string, bool) {
	if c.Currency != catalog.CurrencyUSD {
		return c.Price, true
	}
	usd, ok1 := new(big.Rat).SetString(c.Price)
	r, ok2 := new(big.Rat).SetString(rate)
	if !ok1 || !ok2 || r.Sign() <= 0 {
		return "", false
	}
	// Exact decimal arithmetic, then round half up to whole pounds.
	total := new(big.Rat).Mul(usd, r)
	total.Add(total, big.NewRat(1, 2))
	return new(big.Int).Quo(total.Num(), total.Denom()).String(), true
}

// formatAmount groups thousands: "135000" becomes "135,000".
func formatAmount(s string) string {
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if frac != "" {
		b.WriteString("." + frac)
	}
	return b.String()
}

var arabicMonths = [...]string{"يناير", "فبراير", "مارس", "أبريل", "مايو", "يونيو",
	"يوليو", "أغسطس", "سبتمبر", "أكتوبر", "نوفمبر", "ديسمبر"}

func formatDay(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return fmt.Sprintf("%d %s %d", t.Day(), arabicMonths[t.Month()-1], t.Year())
}

// parseChoice reads a menu number, accepting Arabic-Indic digits and
// keycap emoji. It returns -1 when the text is not a number.
func parseChoice(text string) int {
	var digits strings.Builder
	for _, r := range strings.TrimSpace(text) {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case r >= '٠' && r <= '٩':
			digits.WriteRune('0' + (r - '٠'))
		case r >= '۰' && r <= '۹':
			digits.WriteRune('0' + (r - '۰'))
		case r == '️' || r == '⃣' || r == ' ' || r == '.' || r == '-':
			// keycap parts and the punctuation people add around a number
		default:
			return -1
		}
	}
	if digits.Len() == 0 || digits.Len() > 3 {
		return -1
	}
	n, _ := strconv.Atoi(digits.String())
	return n
}

func newRegistrationAlert(r registration, course, name, phone string, duplicate bool, publicURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "📥 طلب تسجيل جديد #%d\n\nالدورة: %s\nمن: %s\n", r.Number, course, contactLine(name, phone))
	if r.AmountSDG != "" {
		fmt.Fprintf(&b, "المبلغ: %s جنيه\n", formatAmount(r.AmountSDG))
	}
	if duplicate {
		b.WriteString("\n⚠️ الإشعار مطابق لملف وصل المركز قبل كده، راجعه كويس.\n")
	}
	fmt.Fprintf(&b, "\nراجع الطلب: %s/registrations", publicURL)
	return b.String()
}

func askedHumanAlert(name, phone, publicURL string) string {
	return fmt.Sprintf("🙋 طالب طلب يتكلم مع موظف\n\nمن: %s\n\nرد عليه من تلفون رقم التسجيل، وبعدها رجّع البوت من هنا: %s/conversations",
		contactLine(name, phone), publicURL)
}

func contactLine(name, phone string) string {
	switch {
	case name != "" && phone != "":
		return name + " (+" + phone + ")"
	case phone != "":
		return "+" + phone
	case name != "":
		return name
	}
	return "رقم مخفي"
}
