import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import type { Conversation, Message, Thread } from '@/lib/types'

import { api } from './client'
import { endpoints } from './endpoints'

export const useConversations = (q: string) =>
  useQuery({
    queryKey: ['conversations', q],
    queryFn: () =>
      api<Conversation[]>(endpoints.conversations.list + (q ? `?q=${encodeURIComponent(q)}` : '')),
    placeholderData: keepPreviousData,
  })

export const useThread = (id: number) =>
  useQuery({
    queryKey: ['thread', id],
    queryFn: () => api<Thread>(endpoints.conversations.thread(id)),
    enabled: Number.isFinite(id),
  })

export function useMarkRead(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>(endpoints.conversations.read(id), { method: 'POST' }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['conversations'] })
      qc.invalidateQueries({ queryKey: ['thread', id] })
    },
  })
}

export function useSendMessage(conversationId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (text: string) =>
      api<Message>(endpoints.messages, {
        method: 'POST',
        body: JSON.stringify({ conversationId, text }),
      }),
    // Failed sends are stored server-side too, so refresh either way.
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['conversations'] })
      qc.invalidateQueries({ queryKey: ['thread', conversationId] })
    },
  })
}
