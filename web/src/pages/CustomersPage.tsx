import { Search } from 'lucide-react'
import { useRef, useState } from 'react'
import { Link } from 'react-router-dom'

import { useConversationPages } from '@/api/chat'
import { Input } from '@/components/ui/input'
import { useLoadMoreOnVisible } from '@/hooks/useLoadMoreOnVisible'
import { displayName } from '@/lib/format'
import { PRODUCT_TAG } from '@/lib/products'
import { cn } from '@/lib/utils'

// Every customer who has chatted with us: name, WhatsApp number and the software they asked about.
export default function CustomersPage() {
  const [q, setQ] = useState('')
  const { data: pages, isPending, isError, fetchNextPage, hasNextPage, isFetchingNextPage } = useConversationPages(q.trim())
  const data = pages?.pages.flat()
  const more = useRef<HTMLDivElement>(null)
  useLoadMoreOnVisible(more, !!hasNextPage, isFetchingNextPage, fetchNextPage, data?.length ?? 0)

  return (
    <div className="flex h-full flex-col bg-background">
      <header className="flex items-center justify-between gap-3 bg-panel-header px-4 py-2.5">
        <h1 className="text-sm font-medium">Customers{data ? ` (${data.length}${hasNextPage ? '+' : ''})` : ''}</h1>
        <div className="relative w-full max-w-xs">
          <Search className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input className="pl-8" placeholder="Search name or number" value={q} onChange={(e) => setQ(e.target.value)} />
        </div>
      </header>
      <div className="min-h-0 flex-1 overflow-auto">
        <table className="w-full text-sm">
          <thead className="sticky top-0 bg-background text-left text-xs text-muted-foreground">
            <tr className="border-b">
              <th className="px-4 py-2 font-medium">Name</th>
              <th className="px-4 py-2 font-medium">Number</th>
              <th className="px-4 py-2 font-medium">Type</th>
            </tr>
          </thead>
          <tbody>
            {data?.map((c) => {
              const tag = c.product ? PRODUCT_TAG[c.product] : null
              return (
                <tr key={c.id} className="border-b hover:bg-accent">
                  <td className="px-4 py-2.5">
                    <Link to={`/c/${c.id}`} className="font-medium hover:underline">
                      {displayName(c)}
                    </Link>
                  </td>
                  <td className="px-4 py-2.5">+{c.waId}</td>
                  <td className="px-4 py-2.5">
                    {tag ? (
                      <span className={cn('rounded px-1.5 py-px text-xs font-medium', tag.className)}>{tag.label}</span>
                    ) : (
                      <span className="text-muted-foreground">Other</span>
                    )}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
        {hasNextPage && (
          <div ref={more} className="p-4 text-center text-xs text-muted-foreground">
            {isFetchingNextPage ? 'Loading more…' : ''}
          </div>
        )}
        {isPending && <p className="p-6 text-center text-sm text-muted-foreground">Loading…</p>}
        {isError && <p className="p-6 text-center text-sm text-destructive">Could not load customers.</p>}
        {data?.length === 0 && <p className="p-6 text-center text-sm text-muted-foreground">No customers found.</p>}
      </div>
    </div>
  )
}
