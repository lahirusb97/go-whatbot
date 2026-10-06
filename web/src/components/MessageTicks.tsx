import { AlertCircle, Check, CheckCheck, Clock } from 'lucide-react'

import { cn } from '@/lib/utils'
import type { MessageStatus } from '@/lib/types'

export default function MessageTicks({ status, error, className }: { status: MessageStatus; error?: string; className?: string }) {
  const base = cn('size-4 shrink-0', className)
  switch (status) {
    case 'queued':
      return <Clock className={base} />
    case 'sent':
      return <Check className={base} />
    case 'delivered':
      return <CheckCheck className={base} />
    case 'read':
      return <CheckCheck className={cn(base, 'text-tick-read')} />
    case 'failed':
      return (
        <span title={error || 'Failed to send'}>
          <AlertCircle className={cn(base, 'text-destructive')} />
        </span>
      )
    default:
      return null
  }
}
