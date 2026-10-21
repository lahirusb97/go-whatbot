import { ArrowLeft, Phone, StickyNote } from 'lucide-react'
import { Fragment, useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'

import { useMarkRead, useThread } from '@/api/chat'
import CallPanel from '@/components/CallPanel'
import ContactAvatar from '@/components/ContactAvatar'
import Composer from '@/components/Composer'
import MessageBubble from '@/components/MessageBubble'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { callTime, OUTCOME_LABEL, outcomeClass } from '@/lib/calls'
import { dayLabel, displayName } from '@/lib/format'
import { cn } from '@/lib/utils'

export default function ThreadPage() {
  const id = Number(useParams().conversationId)
  const { data, isPending, isError } = useThread(id)
  const markRead = useMarkRead(id)
  const bottom = useRef<HTMLDivElement>(null)
  const [panelOpen, setPanelOpen] = useState(false)

  const unread = data?.conversation.unreadCount ?? 0
  const count = data?.messages.length ?? 0
  const lastId = data?.messages.at(-1)?.id

  // Opening a chat (or receiving a message while it is open) marks it read.
  useEffect(() => {
    if (unread > 0 && !markRead.isPending) markRead.mutate()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [unread, lastId])

  // Keep the newest message in view.
  useEffect(() => {
    bottom.current?.scrollIntoView({ block: 'end' })
  }, [id, count, lastId])

  if (isPending) return <div className="grid h-full place-items-center text-sm text-muted-foreground">Loading…</div>
  if (isError)
    return <div className="grid h-full place-items-center text-sm text-destructive">Conversation not found.</div>

  const { conversation: c, messages, calls } = data
  const lastCall = calls[0]
  const name = displayName(c)

  return (
    <div className="flex h-full flex-col">
      <header className="flex items-center gap-3 bg-panel-header px-3 py-2.5">
        <Link to="/" className="md:hidden" aria-label="Back to chats">
          <ArrowLeft className="size-5" />
        </Link>
        <ContactAvatar name={name} seed={c.waId} className="size-10" />
        <div className="min-w-0 flex-1">
          <p className="truncate font-medium leading-tight">{name}</p>
          <p className="truncate text-xs text-muted-foreground">+{c.waId}</p>
        </div>
        {lastCall && (
          <span className="hidden text-xs text-muted-foreground sm:block" title={`Last call: ${callTime(lastCall.createdAt)}`}>
            <span className={cn('font-medium', outcomeClass(lastCall.outcome))}>{OUTCOME_LABEL[lastCall.outcome]}</span>
            {' · '}
            {callTime(lastCall.createdAt)}
          </span>
        )}
        <Badge variant={c.windowOpen ? 'default' : 'secondary'}>
          {c.windowOpen ? '24h window open' : 'Window closed'}
        </Badge>
        <Button
          variant={panelOpen ? 'secondary' : 'ghost'}
          size="icon"
          aria-expanded={panelOpen}
          aria-label="Calls and notes"
          title="Calls and notes"
          onClick={() => setPanelOpen((o) => !o)}
          className="relative"
        >
          <Phone className="size-5" />
          {c.note && <StickyNote className="absolute -top-0.5 -right-0.5 size-3.5 text-amber-600" aria-label="Has a note" />}
        </Button>
      </header>

      {panelOpen && <CallPanel key={id} conversationId={id} calls={calls} note={c.note ?? ''} />}

      <div className="min-h-0 flex-1 overflow-y-auto bg-chat-bg px-3 py-4 sm:px-[8%]">
        <div className="flex flex-col gap-1.5">
          {messages.map((m, i) => {
            const newDay = i === 0 || dayLabel(messages[i - 1].createdAt) !== dayLabel(m.createdAt)
            return (
              <Fragment key={m.id}>
                {newDay && (
                  <div className="my-2 flex justify-center">
                    <span className="rounded-lg bg-bubble-in px-3 py-1 text-xs text-muted-foreground shadow-sm">
                      {dayLabel(m.createdAt)}
                    </span>
                  </div>
                )}
                <MessageBubble m={m} />
              </Fragment>
            )
          })}
          <div ref={bottom} />
        </div>
      </div>

      <Composer key={id} conversationId={id} windowOpen={c.windowOpen} />
    </div>
  )
}
