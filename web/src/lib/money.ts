// Money arrives from the API as decimal strings ("25000.5"), never floats,
// so formatting is the only place a number is made.

const fmt = new Intl.NumberFormat('ar', { maximumFractionDigits: 2 })

export const currencyNames = { SDG: 'جنيه', USD: 'دولار' } as const

export function formatMoney(amount: string, currency: keyof typeof currencyNames) {
  return `${fmt.format(Number(amount))} ${currencyNames[currency]}`
}

// toSDG converts a dollar price at the center's rate, rounded to whole pounds.
export function toSDG(usd: string, rate: string) {
  return String(Math.round(Number(usd) * Number(rate)))
}
