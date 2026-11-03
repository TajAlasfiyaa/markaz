import { useQuery } from '@tanstack/react-query'
import { api, type PausedChat } from './api.ts'

// usePausedChats lists the chats waiting for a person; it refreshes each
// minute since students keep writing in.
export function usePausedChats() {
  return useQuery({
    queryKey: ['conversations'],
    queryFn: () => api<{ conversations: PausedChat[] }>('/conversations'),
    refetchInterval: 60_000,
  })
}
