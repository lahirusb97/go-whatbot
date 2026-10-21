import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { callTime, OUTCOME_LABEL, outcomeClass } from '@/lib/calls'
import type { CallLog } from '@/lib/types'
import { cn } from '@/lib/utils'

/** Every call logged for this client, newest first. */
export default function CallHistoryDialog({
  name,
  calls,
  open,
  onOpenChange,
}: {
  name: string
  calls: CallLog[]
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <div className="space-y-1">
          <DialogTitle>Call history</DialogTitle>
          <DialogDescription>Calls made to {name}, newest first.</DialogDescription>
        </div>
        {calls.length === 0 ? (
          <p className="py-6 text-center text-muted-foreground">No calls logged yet.</p>
        ) : (
          <ul className="-mx-1 min-h-0 flex-1 space-y-2 overflow-y-auto px-1">
            {calls.map((c) => (
              <li key={c.id} className="rounded-lg bg-panel-header px-3 py-2">
                <div className="flex items-baseline justify-between gap-3">
                  <span className={cn('font-medium', outcomeClass(c.outcome))}>{OUTCOME_LABEL[c.outcome]}</span>
                  <span className="text-xs text-muted-foreground">{callTime(c.createdAt)}</span>
                </div>
                {c.note && <p className="mt-1 break-words whitespace-pre-wrap">{c.note}</p>}
                {c.createdBy && <p className="mt-1 text-xs text-muted-foreground">by {c.createdBy}</p>}
              </li>
            ))}
          </ul>
        )}
      </DialogContent>
    </Dialog>
  )
}
