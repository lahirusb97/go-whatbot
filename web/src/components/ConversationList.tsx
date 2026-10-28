import { LogOut, Search } from 'lucide-react'
import { useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { useLogout, useMe } from '@/api/auth'
import { useConversationPages, useUnreadByProduct } from '@/api/chat'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useLoadMoreOnVisible } from '@/hooks/useLoadMoreOnVisible'
import { ScrollArea } from '@/components/ui/scroll-area'
import { PRODUCT_TABS } from '@/lib/products'
import type { ProductTab } from '@/lib/types'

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
  const { data: pages, isPending, isError, fetchNextPage, hasNextPage, isFetchingNextPage } = useConversationPages(q.trim(), tab)
  const { data: unread } = useUnreadByProduct()
  const data = pages?.pages.flat()
  const more = useRef<HTMLDivElement>(null)

  // Only the first page is loaded up front; the next one loads when the list end scrolls into view.
  useLoadMoreOnVisible(more, !!hasNextPage, isFetchingNextPage, fetchNextPage, data?.length ?? 0)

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

      <div className="border-b px-2 py-2">
        <select
          aria-label="Filter chats by product"
          value={tab}
          onChange={(e) => pickTab(e.target.value as ProductTab)}
          className="h-9 w-full rounded-lg border bg-panel-header px-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {PRODUCT_TABS.map((t) => {
            const n = t.value ? (unread?.[t.value] ?? 0) : 0
            return (
              <option key={t.value || 'all'} value={t.value}>
                {n > 0 ? `${t.label} (${n} unread)` : t.label}
              </option>
            )
          })}
        </select>
      </div>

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
        {hasNextPage && (
          <div ref={more} className="p-3 text-center text-xs text-muted-foreground">
            {isFetchingNextPage ? 'Loading more…' : ''}
          </div>
        )}
      </ScrollArea>
    </div>
  )
}
