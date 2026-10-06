import { Navigate, Outlet } from 'react-router-dom'

import { useMe } from '@/api/auth'
import { useEvents } from '@/hooks/useEvents'

function LiveUpdates() {
  useEvents()
  return null
}

// Wraps every page that needs a signed-in user.
export default function ProtectedLayout() {
  const { data, isPending } = useMe()

  if (isPending) return <div className="grid h-dvh place-items-center text-sm text-muted-foreground">Loading…</div>
  if (!data) return <Navigate to="/login" replace />

  return (
    <>
      <LiveUpdates />
      <Outlet />
    </>
  )
}
