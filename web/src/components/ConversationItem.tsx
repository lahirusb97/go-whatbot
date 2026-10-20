import { NavLink } from 'react-router-dom'

import { Badge } from '@/components/ui/badge'
import { displayName, listTime, previewText } from '@/lib/format'
import { PRODUCT_TAG } from '@/lib/products'
import type { Conversation } from '@/lib/types'
import { cn } from '@/lib/utils'

import ContactAvatar from './ContactAvatar'
import MessageTicks from './MessageTicks'

export default function ConversationItem({ c, showProduct = false }: { c: Conversation; showProduct?: boolean }) {
  const name = displayName(c)
  const last = c.lastMessage
  const tag = showProduct && c.product ? PRODUCT_TAG[c.product] : null

  return (
    <NavLink
      to={`/c/${c.id}`}
      className={({ isActive }) =>
        cn('flex items-center gap-3 border-b px-3 py-3 transition-colors hover:bg-accent', isActive && 'bg-accent')
      }
    >
      <ContactAvatar name={name} seed={c.waId} />
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline justify-between gap-2">
          <span className="flex min-w-0 items-center gap-1.5">
            <span className="truncate font-medium">{name}</span>
            {tag && (
              <span className={cn('shrink-0 rounded px-1.5 py-px text-[11px] font-medium', tag.className)}>{tag.label}</span>
            )}
          </span>
          <span className={cn('shrink-0 text-xs', c.unreadCount > 0 ? 'font-medium text-primary' : 'text-muted-foreground')}>
            {listTime(c.lastMessageAt)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span className="flex min-w-0 items-center gap-1 text-sm text-muted-foreground">
            {last?.direction === 'out' && <MessageTicks status={last.status} className="size-4" />}
            <span className="truncate">{last ? previewText(last.type, last.body) : ''}</span>
          </span>
          {c.unreadCount > 0 && <Badge className="h-5 min-w-5 shrink-0 rounded-full px-1.5">{c.unreadCount}</Badge>}
        </div>
      </div>
    </NavLink>
  )
}
