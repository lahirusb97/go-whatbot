import { Outlet } from 'react-router-dom'

import SideNav from '@/components/SideNav'

// Side bar (bottom bar on phones) plus the current page; always visible, also inside a chat.
export default function AppShell() {
  return (
    <div className="flex h-dvh flex-col overflow-hidden md:flex-row">
      <SideNav className="order-last md:order-first" />
      <div className="min-h-0 min-w-0 flex-1">
        <Outlet />
      </div>
    </div>
  )
}
