import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import type { CallLog, CallOutcome, Conversation, Message, ProductTab, Thread } from '@/lib/types'

import { api } from './client'
import { endpoints } from './endpoints'

export const useConversations = (q: string, product: ProductTab = '') =>
  useQuery({
    queryKey: ['conversations', q, product],
    queryFn: () => {
      const params = new URLSearchParams()
      if (q) params.set('q', q)
      if (product) params.set('product', product)
      const qs = params.toString()
      return api<Conversation[]>(endpoints.conversations.list + (qs ? `?${qs}` : ''))
    },
    placeholderData: keepPreviousData,
  })

/** Chats with unread messages per tab. Under the 'conversations' key, so it refreshes with the list. */
export const useUnreadByProduct = () =>
  useQuery({
    queryKey: ['conversations', 'unread-by-product'],
    queryFn: () => api<Partial<Record<ProductTab, number>>>(endpoints.conversations.unreadByProduct),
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

/** Records that support called the client: answered or not, with an optional note. */
export function useLogCall(conversationId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { outcome: CallOutcome; note: string }) =>
      api<CallLog>(endpoints.conversations.calls(conversationId), { method: 'POST', body: JSON.stringify(v) }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['thread', conversationId] }),
  })
}

/** Switches the AI auto-reply on or off for this chat only. */
export function useSetAI(conversationId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (enabled: boolean) =>
      api<void>(endpoints.conversations.ai(conversationId), { method: 'POST', body: JSON.stringify({ enabled }) }),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['thread', conversationId] })
      qc.invalidateQueries({ queryKey: ['conversations'] })
    },
  })
}

export interface RegisterOption {
  id: string
  label: string
}

export interface RegisterInput {
  product: string
  language: 'en' | 'si'
  name: string
  businessName: string
  mobile: string
  send: boolean
}

export interface RegisterResult {
  created: boolean
  mobile: string
  password: string
  loginUrl: string
  message: string
  sent: boolean
  sendError: string
}

/** Products a support agent can register an account for from the chat. */
export const useRegisterOptions = (enabled: boolean) =>
  useQuery({
    queryKey: ['register-options'],
    queryFn: () => api<RegisterOption[]>(endpoints.conversations.registerOptions),
    enabled,
  })

/** Registers the customer's account by hand (same flow as the bot's automatic registration). */
export function useRegisterAccount(conversationId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: RegisterInput) =>
      api<RegisterResult>(endpoints.conversations.register(conversationId), { method: 'POST', body: JSON.stringify(v) }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['conversations'] })
      qc.invalidateQueries({ queryKey: ['thread', conversationId] })
    },
  })
}

/** Sends a registration message (credentials included) to the customer; the chat stores it masked. */
export function useSendCredentials(conversationId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { message: string; password: string }) =>
      api<void>(endpoints.conversations.sendCredentials(conversationId), { method: 'POST', body: JSON.stringify(v) }),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['conversations'] })
      qc.invalidateQueries({ queryKey: ['thread', conversationId] })
    },
  })
}
