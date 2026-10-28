import { ArrowLeft, Bell, Bot, BotOff, History, Phone, UserPlus } from 'lucide-react'
import { Fragment, useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'

import { useMarkRead, useSetAI, useThread } from '@/api/chat'
import { useReminders } from '@/api/reminders'
import CallDialog from '@/components/CallDialog'
import CallHistoryDialog from '@/components/CallHistoryDialog'
import ReminderDialog from '@/components/ReminderDialog'
import RegisterDialog from '@/components/RegisterDialog'
import ContactAvatar from '@/components/ContactAvatar'
import Composer from '@/components/Composer'
import MessageBubble from '@/components/MessageBubble'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { callTime, OUTCOME_LABEL } from '@/lib/calls'
import { dayLabel, displayName } from '@/lib/format'
import { cn } from '@/lib/utils'

export default function ThreadPage() {
  const id = Number(useParams().conversationId)
  const { data, isPending, isError } = useThread(id)
  const markRead = useMarkRead(id)
  const setAI = useSetAI(id)
  const bottom = useRef<HTMLDivElement>(null)
  const [callOpen, setCallOpen] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [registerOpen, setRegisterOpen] = useState(false)
  const [reminderOpen, setReminderOpen] = useState(false)
  const { data: reminders } = useReminders(id)
  const openReminders = reminders?.filter((r) => !r.doneAt).length ?? 0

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
        <Button
          variant={c.aiEnabled ? 'secondary' : 'destructive'}
          size="sm"
          disabled={setAI.isPending}
          aria-pressed={c.aiEnabled}
          aria-label={c.aiEnabled ? 'Turn AI replies off for this chat' : 'Turn AI replies on for this chat'}
          title={
            c.aiEnabled
              ? 'AI replies to this customer automatically. Click to take over this chat.'
              : 'AI is off for this chat only. Click to let AI reply again.'
          }
          onClick={() => setAI.mutate(!c.aiEnabled)}
        >
          {c.aiEnabled ? <Bot /> : <BotOff />}
          {c.aiEnabled ? 'AI on' : 'AI off'}
        </Button>
        <Badge variant={c.windowOpen ? 'default' : 'secondary'}>
          {c.windowOpen ? '24h window open' : 'Window closed'}
        </Badge>
        <Button
          variant="ghost"
          size="icon"
          aria-label="Register account"
          title="Register account"
          onClick={() => setRegisterOpen(true)}
        >
          <UserPlus className="size-5" />
        </Button>
        <Button variant="ghost" size="icon" aria-label="Log a call" title="Log a call" onClick={() => setCallOpen(true)}>
          <Phone className="size-5" />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          aria-label="Add a reminder"
          title="Add a reminder"
          onClick={() => setReminderOpen(true)}
          className="relative"
        >
          <Bell className="size-5" />
          {openReminders > 0 && (
            <span className="absolute -top-0.5 -right-0.5 min-w-4 rounded-full bg-amber-600 px-1 text-center text-[10px] leading-4 font-medium text-white">
              {openReminders}
            </span>
          )}
        </Button>
        <Button
          variant="ghost"
          size="icon"
          aria-label="Call history"
          title={lastCall ? `Call history. Last: ${OUTCOME_LABEL[lastCall.outcome]}, ${callTime(lastCall.createdAt)}` : 'Call history'}
          onClick={() => setHistoryOpen(true)}
          className="relative"
        >
          <History className="size-5" />
          {calls.length > 0 && (
            <span
              className={cn(
                'absolute -top-0.5 -right-0.5 min-w-4 rounded-full px-1 text-center text-[10px] leading-4 font-medium text-white',
                lastCall.outcome === 'answered' ? 'bg-emerald-600' : 'bg-red-600',
              )}
            >
              {calls.length}
            </span>
          )}
        </Button>
      </header>

      <RegisterDialog
        key={`register-${id}`}
        conversationId={id}
        name={c.contactName}
        waId={c.waId}
        product={c.product}
        windowOpen={c.windowOpen}
        open={registerOpen}
        onOpenChange={setRegisterOpen}
      />
      <CallDialog key={`call-${id}`} conversationId={id} name={name} open={callOpen} onOpenChange={setCallOpen} />
      <ReminderDialog key={`reminder-${id}`} conversationId={id} name={name} open={reminderOpen} onOpenChange={setReminderOpen} />
      <CallHistoryDialog name={name} calls={calls} open={historyOpen} onOpenChange={setHistoryOpen} />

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
