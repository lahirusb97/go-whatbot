import type { CallOutcome } from './types'
import { dayLabel, formatTime } from './format'

export const OUTCOME_LABEL: Record<CallOutcome, string> = {
  answered: 'Answered',
  not_answered: 'Not answered',
}

export const outcomeClass = (o: CallOutcome) =>
  o === 'answered' ? 'text-emerald-700 dark:text-emerald-400' : 'text-red-700 dark:text-red-400'

/** "Today 10:15" for a call's time. */
export const callTime = (ts: number) => `${dayLabel(ts)} ${formatTime(ts)}`
