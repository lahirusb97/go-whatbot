import { LockKeyhole, SendHorizontal } from 'lucide-react'
import { useState, type KeyboardEvent } from 'react'

import { useSendMessage } from '@/api/chat'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'

export default function Composer({ conversationId, windowOpen }: { conversationId: number; windowOpen: boolean }) {
  const [text, setText] = useState('')
  const send = useSendMessage(conversationId)

  if (!windowOpen) {
    return (
      <div className="flex items-center gap-2 bg-panel-header px-4 py-3 text-sm text-muted-foreground">
        <LockKeyhole className="size-4 shrink-0" />
        <span>
          The 24-hour reply window has closed. WhatsApp only allows an approved template message until the
          customer writes again.
        </span>
      </div>
    )
  }

  const submit = () => {
    const value = text.trim()
    if (!value || send.isPending) return
    send.mutate(value, { onSuccess: () => setText('') })
  }

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      submit()
    }
  }

  return (
    <div className="bg-panel-header px-3 py-2.5">
      {send.isError && <p className="mb-1.5 px-1 text-xs text-destructive">{send.error.message}</p>}
      <div className="flex items-end gap-2">
        <Textarea
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={onKeyDown}
          placeholder="Type a message"
          rows={1}
          className="max-h-32 min-h-10 resize-none rounded-lg bg-background"
        />
        <Button size="icon" className="size-10 shrink-0 rounded-full" onClick={submit} disabled={!text.trim() || send.isPending} aria-label="Send">
          <SendHorizontal className="size-5" />
        </Button>
      </div>
    </div>
  )
}
