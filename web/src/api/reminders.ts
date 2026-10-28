import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import type { Reminder } from '@/lib/types'

import { api } from './client'
import { endpoints } from './endpoints'

/** Reminders soonest first: every chat's, or just one chat's. */
export const useReminders = (conversationId?: number) =>
  useQuery({
    queryKey: ['reminders', conversationId ?? 'all'],
    queryFn: () =>
      api<Reminder[]>(endpoints.reminders.list + (conversationId ? `?conversationId=${conversationId}` : '')),
  })

export function useAddReminder(conversationId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { dueAt: number; note: string }) =>
      api<{ id: number }>(endpoints.conversations.reminders(conversationId), { method: 'POST', body: JSON.stringify(v) }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['reminders'] }),
  })
}

export function useSetReminderDone() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: number; done: boolean }) =>
      api<void>(endpoints.reminders.done(v.id), { method: 'POST', body: JSON.stringify({ done: v.done }) }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['reminders'] }),
  })
}

export function useDeleteReminder() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<void>(endpoints.reminders.remove(id), { method: 'DELETE' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['reminders'] }),
  })
}
