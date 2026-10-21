import { PhoneCall, PhoneOff } from 'lucide-react'
import { useState } from 'react'

import { useLogCall, useSaveNote } from '@/api/chat'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { callTime, OUTCOME_LABEL, outcomeClass } from '@/lib/calls'
import type { CallLog, CallOutcome } from '@/lib/types'
import { cn } from '@/lib/utils'

/** Support's call log and client note for one chat. The parent re-mounts it per chat (key). */
export default function CallPanel({
  conversationId,
  calls,
  note,
}: {
  conversationId: number
  calls: CallLog[]
  note: string
}) {
  const logCall = useLogCall(conversationId)
  const saveNote = useSaveNote(conversationId)
  const [callNote, setCallNote] = useState('')
  const [draft, setDraft] = useState(note)

  const log = (outcome: CallOutcome) =>
    logCall.mutate({ outcome, note: callNote }, { onSuccess: () => setCallNote('') })

  return (
    <section aria-label="Calls and notes" className="space-y-3 border-b bg-background px-3 py-3 text-sm">
      <div className="space-y-2">
        <p className="font-medium">Log a call</p>
        <Input
          value={callNote}
          onChange={(e) => setCallNote(e.target.value)}
          maxLength={500}
          placeholder="Call note (optional)"
        />
        <div className="flex gap-2">
          <Button
            type="button"
            variant="outline"
            disabled={logCall.isPending}
            onClick={() => log('answered')}
            className="flex-1 border-emerald-600/40 text-emerald-700 dark:text-emerald-400"
          >
            <PhoneCall /> Answered
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={logCall.isPending}
            onClick={() => log('not_answered')}
            className="flex-1 border-red-600/40 text-red-700 dark:text-red-400"
          >
            <PhoneOff /> Not answered
          </Button>
        </div>
        {logCall.isError && <p className="text-xs text-destructive">Could not save the call. Try again.</p>}
      </div>

      <div className="space-y-2">
        <label htmlFor="client-note" className="font-medium">
          Note about this client
        </label>
        <Textarea
          id="client-note"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          maxLength={2000}
          placeholder="e.g. Owner is Dr. Silva, call after 5pm"
          className="min-h-20"
        />
        <div className="flex items-center gap-2">
          <Button
            type="button"
            size="sm"
            disabled={saveNote.isPending || draft.trim() === note}
            onClick={() => saveNote.mutate(draft)}
          >
            Save note
          </Button>
          {saveNote.isSuccess && draft.trim() === note && <span className="text-xs text-muted-foreground">Saved</span>}
          {saveNote.isError && <span className="text-xs text-destructive">Could not save the note.</span>}
        </div>
      </div>

      <div className="space-y-1">
        <p className="font-medium">Call history</p>
        {calls.length === 0 ? (
          <p className="text-xs text-muted-foreground">No calls logged yet.</p>
        ) : (
          <ul className="max-h-40 space-y-1.5 overflow-y-auto">
            {calls.map((c) => (
              <li key={c.id} className="rounded-md bg-panel-header px-2.5 py-1.5">
                <div className="flex items-baseline justify-between gap-2">
                  <span className={cn('font-medium', outcomeClass(c.outcome))}>{OUTCOME_LABEL[c.outcome]}</span>
                  <span className="text-xs text-muted-foreground">
                    {callTime(c.createdAt)}
                    {c.createdBy && ` · ${c.createdBy}`}
                  </span>
                </div>
                {c.note && <p className="mt-0.5 break-words text-xs text-muted-foreground">{c.note}</p>}
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  )
}
