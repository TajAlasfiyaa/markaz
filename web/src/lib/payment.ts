import { useQuery } from '@tanstack/react-query'
import { api, type PaymentSettings } from './api.ts'

export function usePayment() {
  return useQuery({ queryKey: ['payment'], queryFn: () => api<PaymentSettings>('/payment') })
}
