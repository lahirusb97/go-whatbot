import { PhoneCall, PhoneOff } from 'lucide-react'
import { useState } from 'react'

import { useLogCall } from '@/api/chat'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from '@/components/ui/dialog'
import { Textarea } from '@/components/ui/textarea'
import type { CallOutcome } from '@/lib/types'
import { cn } from '@/lib/utils'

const OPTIONS: { value: CallOutcome; label: string; icon: typeof PhoneCall; active: string }[] = [
  { value: 'answered', label: 'Answered', icon: PhoneCall, active: 'border-emerald-600 bg-emerald-50 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300' },
  { value: 'not_answered', label: 'Not answered', icon: PhoneOff, active: 'border-red-600 bg-red-50 text-red-800 dark:bg-red-950 dark:text-red-300' },
]

/** Dialog to record a call to the client: its status and an optional note. */
export default function CallDialog({
  conversationId,
  name,
  open,
  onOpenChange,
}: {
  conversationId: number
  name: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const logCall = useLogCall(conversationId)
  const [status, setStatus] = useState<CallOutcome | ''>('')
  const [note, setNote] = useState('')

  const change = (o: boolean) => {
    if (!o) {
      setStatus('')
      setNote('')
      logCall.reset()
    }
    onOpenChange(o)
  }

  const save = () => {
    if (!status) return
    logCall.mutate({ outcome: status, note }, { onSuccess: () => change(false) })
  }

  return (
    <Dialog open={open} onOpenChange={change}>
      <DialogContent>
        <div className="space-y-1">
          <DialogTitle>Log a call</DialogTitle>
          <DialogDescription>Record the result of your call to {name}.</DialogDescription>
        </div>

        <div className="space-y-1.5">
          <p className="font-medium" id="call-status-label">
            Call status
          </p>
          <div role="radiogroup" aria-labelledby="call-status-label" className="grid grid-cols-2 gap-2">
            {OPTIONS.map(({ value, label, icon: Icon, active }) => (
              <button
                key={value}
                type="button"
                role="radio"
                aria-checked={status === value}
                onClick={() => setStatus(value)}
                className={cn(
                  'flex items-center justify-center gap-1.5 rounded-lg border px-3 py-2.5 font-medium transition-colors outline-none focus-visible:ring-3 focus-visible:ring-ring/50',
                  status === value ? active : 'border-input text-muted-foreground hover:bg-muted',
                )}
              >
                <Icon className="size-4" />
                {label}
              </button>
            ))}
          </div>
        </div>

        <div className="space-y-1.5">
          <label htmlFor="call-note" className="font-medium">
            Note <span className="font-normal text-muted-foreground">(optional)</span>
          </label>
          <Textarea
            id="call-note"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            maxLength={500}
            placeholder="e.g. Wants a demo on Friday, call after 5pm"
            className="min-h-24"
          />
        </div>

        {logCall.isError && <p className="text-xs text-destructive">Could not save the call. Try again.</p>}

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => change(false)}>
            Cancel
          </Button>
          <Button type="button" disabled={!status || logCall.isPending} onClick={save}>
            {logCall.isPending ? 'Saving…' : 'Save call'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
