import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError, type Me } from './api'

export const meKey = ['me'] as const

// useMe returns the signed-in user, or null when nobody is signed in.
export function useMe() {
  return useQuery({
    queryKey: meKey,
    queryFn: async () => {
      try {
        return await api<Me>('/me')
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null
        throw err
      }
    },
    staleTime: 60_000,
  })
}

export type SignupInput = { center_name: string; owner_phone: string; email: string; password: string }

export function useSignup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: SignupInput) => api<Me>('/auth/signup', { method: 'POST', body }),
    onSuccess: (me) => qc.setQueryData(meKey, me),
  })
}

export function useLogin() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { email: string; password: string }) => api<Me>('/auth/login', { method: 'POST', body }),
    onSuccess: (me) => qc.setQueryData(meKey, me),
  })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>('/auth/logout', { method: 'POST', body: {} }),
    onSuccess: () => {
      qc.clear()
      qc.setQueryData(meKey, null)
    },
  })
}
