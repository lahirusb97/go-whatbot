import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import type { User } from '@/lib/types'

import { api } from './client'
import { endpoints } from './endpoints'

export const useMe = () =>
  useQuery({
    queryKey: ['me'],
    queryFn: () => api<User>(endpoints.auth.me),
    retry: false,
    staleTime: 5 * 60_000,
  })

export function useLogin() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { email: string; password: string }) =>
      api<User>(endpoints.auth.login, { method: 'POST', body: JSON.stringify(v) }),
    onSuccess: (user) => qc.setQueryData(['me'], user),
  })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>(endpoints.auth.logout, { method: 'POST' }),
    onSettled: () => qc.clear(),
  })
}
