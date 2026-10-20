import { LogOut, Search } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { useLogout, useMe } from '@/api/auth'
import { useConversations, useUnreadByProduct } from '@/api/chat'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { PRODUCT_TABS } from '@/lib/products'
import type { ProductTab } from '@/lib/types'
import { cn } from '@/lib/utils'

import ContactAvatar from './ContactAvatar'
import ConversationItem from './ConversationItem'

const TAB_KEY = 'inbox_product_tab'

function readTab(): ProductTab {
  try {
    const t = localStorage.getItem(TAB_KEY)
    return PRODUCT_TABS.some((x) => x.value === t) ? (t as ProductTab) : ''
  } catch {
    return ''
  }
}

export default function ConversationList() {
  const [q, setQ] = useState('')
  const [tab, setTab] = useState<ProductTab>(() => readTab())
  const { data: me } = useMe()
  const { data, isPending, isError } = useConversations(q.trim(), tab)
  const { data: unread } = useUnreadByProduct()

  const pickTab = (t: ProductTab) => {
    setTab(t)
    try {
      localStorage.setItem(TAB_KEY, t)
    } catch {
      /* storage blocked: the tab just isn't remembered */
    }
  }
  const logout = useLogout()
  const navigate = useNavigate()

  return (
    <div className="flex h-full flex-col bg-background">
      <header className="flex items-center justify-between bg-panel-header px-4 py-2.5">
        <div className="flex min-w-0 items-center gap-3">
          <ContactAvatar name={me?.email ?? '?'} seed={me?.email ?? ''} className="size-9" />
          <span className="truncate text-sm font-medium">Chats</span>
        </div>
        <Button
          variant="ghost"
          size="icon"
          title={`Sign out ${me?.email ?? ''}`}
          onClick={() => logout.mutate(undefined, { onSettled: () => navigate('/login', { replace: true }) })}
        >
          <LogOut className="size-5" />
        </Button>
      </header>

      <div className="border-b p-2">
        <div className="relative">
          <Search className="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Search by name or number"
            className="rounded-lg bg-panel-header pl-9"
          />
        </div>
      </div>

      <nav aria-label="Filter chats by product" className="flex gap-1.5 overflow-x-auto border-b px-2 py-2">
        {PRODUCT_TABS.map((t) => {
          const n = t.value ? (unread?.[t.value] ?? 0) : 0
          const active = tab === t.value
          return (
            <button
              key={t.value || 'all'}
              type="button"
              aria-pressed={active}
              onClick={() => pickTab(t.value)}
              className={cn(
                'flex shrink-0 items-center gap-1.5 rounded-full px-3 py-1 text-sm whitespace-nowrap transition-colors',
                active ? 'bg-primary text-primary-foreground' : 'bg-panel-header text-muted-foreground hover:bg-accent',
              )}
            >
              {t.label}
              {n > 0 && (
                <span
                  className={cn(
                    'min-w-5 rounded-full px-1.5 text-xs font-medium',
                    active ? 'bg-primary-foreground text-primary' : 'bg-primary text-primary-foreground',
                  )}
                >
                  {n}
                </span>
              )}
            </button>
          )
        })}
      </nav>

      <ScrollArea className="min-h-0 flex-1">
        {isPending && <p className="p-6 text-center text-sm text-muted-foreground">Loading…</p>}
        {isError && <p className="p-6 text-center text-sm text-destructive">Could not load conversations.</p>}
        {data?.length === 0 && (
          <p className="p-6 text-center text-sm text-muted-foreground">
            {q
              ? 'No chats match your search.'
              : tab
                ? 'No chats in this tab yet.'
                : 'No conversations yet. Messages sent to your WhatsApp number will appear here.'}
          </p>
        )}
        {data?.map((c) => <ConversationItem key={c.id} c={c} showProduct={tab === ''} />)}
      </ScrollArea>
    </div>
  )
}
