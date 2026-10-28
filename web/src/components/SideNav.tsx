import { Bell, MessageSquare, Users } from 'lucide-react'
import { NavLink, useLocation } from 'react-router-dom'

import { cn } from '@/lib/utils'

const items = [
  { to: '/', label: 'Inbox', icon: MessageSquare, end: false },
  { to: '/customers', label: 'Customers', icon: Users, end: true },
  { to: '/reminders', label: 'Reminders', icon: Bell, end: true },
]

// Small icon rail on the left (a bottom bar on phones): Inbox on top, Reminders below.
export default function SideNav({ className }: { className?: string }) {
  const path = useLocation().pathname
  const inInbox = path === '/' || path.startsWith('/c/')
  return (
    <nav className={cn('flex shrink-0 border-t bg-background md:w-[72px] md:flex-col md:border-t-0 md:border-r md:py-2', className)}>
      {items.map(({ to, label, icon: Icon, end }) => (
        <NavLink
          key={to}
          to={to}
          end={end}
          className={({ isActive }) =>
            cn(
              'flex flex-1 flex-col items-center gap-1 py-2 text-[11px] text-muted-foreground md:mx-1.5 md:flex-none md:rounded-lg md:py-3',
              (to === '/' ? inInbox : isActive) && 'bg-muted font-medium text-foreground',
            )
          }
        >
          <Icon className="size-5" />
          {label}
        </NavLink>
      ))}
    </nav>
  )
}
