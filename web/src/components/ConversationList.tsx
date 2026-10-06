import { LogOut, Search } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { useLogout, useMe } from '@/api/auth'
import { useConversations } from '@/api/chat'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'

import ContactAvatar from './ContactAvatar'
import ConversationItem from './ConversationItem'

export default function ConversationList() {
  const [q, setQ] = useState('')
  const { data: me } = useMe()
  const { data, isPending, isError } = useConversations(q.trim())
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

      <ScrollArea className="min-h-0 flex-1">
        {isPending && <p className="p-6 text-center text-sm text-muted-foreground">Loading…</p>}
        {isError && <p className="p-6 text-center text-sm text-destructive">Could not load conversations.</p>}
        {data?.length === 0 && (
          <p className="p-6 text-center text-sm text-muted-foreground">
            {q ? 'No chats match your search.' : 'No conversations yet. Messages sent to your WhatsApp number will appear here.'}
          </p>
        )}
        {data?.map((c) => <ConversationItem key={c.id} c={c} />)}
      </ScrollArea>
    </div>
  )
}
