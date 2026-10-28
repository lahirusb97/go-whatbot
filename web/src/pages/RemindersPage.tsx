import { Bell, Check, Download, MessageSquare, RotateCcw, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'

import { useDeleteReminder, useReminders, useSetReminderDone } from '@/api/reminders'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { displayName, formatTime } from '@/lib/format'
import { PRODUCT_TAG } from '@/lib/products'
import type { Reminder } from '@/lib/types'
import { cn } from '@/lib/utils'

type Filter = 'all' | 'overdue' | 'today' | 'upcoming' | 'done'

const pad = (n: number) => String(n).padStart(2, '0')
const dateKey = (ts: number) => {
  const d = new Date(ts * 1000)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}
const dateLabel = (key: string) =>
  new Date(`${key}T00:00`).toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })

function status(r: Reminder, now: number, today: string): Exclude<Filter, 'all'> {
  if (r.doneAt) return 'done'
  if (dateKey(r.dueAt) === today) return r.dueAt < now ? 'overdue' : 'today'
  return r.dueAt < now ? 'overdue' : 'upcoming'
}

const FILTERS: { value: Filter; label: string; className: string }[] = [
  { value: 'all', label: 'All', className: '' },
  { value: 'overdue', label: 'Overdue', className: 'text-red-700 dark:text-red-400' },
  { value: 'today', label: 'Today', className: 'text-amber-700 dark:text-amber-400' },
  { value: 'upcoming', label: 'Upcoming', className: 'text-sky-700 dark:text-sky-400' },
  { value: 'done', label: 'Done', className: 'text-emerald-700 dark:text-emerald-400' },
]

const csvCell = (v: string) => `"${v.replace(/"/g, '""')}"`

function downloadCsv(rows: Reminder[], now: number, today: string) {
  const lines = [['Date', 'Time', 'Customer', 'Number', 'Type', 'Note', 'Status'].join(',')]
  for (const r of rows) {
    lines.push(
      [dateKey(r.dueAt), formatTime(r.dueAt), displayName(r), `+${r.waId}`, r.product ? PRODUCT_TAG[r.product].label : 'Other', r.note, status(r, now, today)]
        .map(csvCell)
        .join(','),
    )
  }
  const url = URL.createObjectURL(new Blob([lines.join('\n')], { type: 'text/csv' }))
  const a = document.createElement('a')
  a.href = url
  a.download = `reminders-${today}.csv`
  a.click()
  URL.revokeObjectURL(url)
}

// Report of every reminder by date: counts per status, a date range filter and a table grouped by day.
export default function RemindersPage() {
  const { data, isPending, isError } = useReminders()
  const setDone = useSetReminderDone()
  const remove = useDeleteReminder()
  const [filter, setFilter] = useState<Filter>('all')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')

  const now = Math.floor(Date.now() / 1000)
  const today = dateKey(now)

  const inRange = useMemo(
    () => (data ?? []).filter((r) => (!from || dateKey(r.dueAt) >= from) && (!to || dateKey(r.dueAt) <= to)),
    [data, from, to],
  )
  const counts = useMemo(() => {
    const c: Record<Filter, number> = { all: inRange.length, overdue: 0, today: 0, upcoming: 0, done: 0 }
    for (const r of inRange) c[status(r, now, today)]++
    return c
  }, [inRange, now, today])
  const rows = inRange.filter((r) => filter === 'all' || status(r, now, today) === filter)

  const groups = useMemo(() => {
    const m = new Map<string, Reminder[]>()
    for (const r of rows) m.set(dateKey(r.dueAt), [...(m.get(dateKey(r.dueAt)) ?? []), r])
    return [...m.entries()]
  }, [rows])

  return (
    <div className="flex h-full flex-col bg-background">
      <header className="flex flex-wrap items-center justify-between gap-3 bg-panel-header px-4 py-2.5">
        <h1 className="flex items-center gap-2 text-sm font-medium">
          <Bell className="size-4" /> Reminders report
        </h1>
        <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          From <Input type="date" className="w-36" value={from} onChange={(e) => setFrom(e.target.value)} />
          To <Input type="date" className="w-36" value={to} onChange={(e) => setTo(e.target.value)} />
          <Button variant="outline" size="sm" disabled={rows.length === 0} onClick={() => downloadCsv(rows, now, today)}>
            <Download /> CSV
          </Button>
        </div>
      </header>

      <div className="flex flex-wrap gap-2 border-b px-4 py-3">
        {FILTERS.map((f) => (
          <button
            key={f.value}
            type="button"
            onClick={() => setFilter(f.value)}
            className={cn(
              'rounded-lg border px-3 py-1.5 text-left text-xs transition-colors hover:bg-muted',
              filter === f.value && 'border-foreground/40 bg-muted',
            )}
          >
            <span className={cn('block text-lg leading-tight font-semibold', f.className)}>{counts[f.value]}</span>
            {f.label}
          </button>
        ))}
      </div>

      <div className="min-h-0 flex-1 overflow-auto">
        {groups.map(([key, list]) => (
          <section key={key}>
            <h2 className="sticky top-0 border-b bg-muted px-4 py-1.5 text-xs font-medium">
              {key === today ? 'Today · ' : ''}
              {dateLabel(key)} <span className="font-normal text-muted-foreground">({list.length})</span>
            </h2>
            <table className="w-full text-sm">
              <tbody>
                {list.map((r) => {
                  const st = status(r, now, today)
                  const tag = r.product ? PRODUCT_TAG[r.product] : null
                  return (
                    <tr key={r.id} className={cn('border-b hover:bg-accent', st === 'done' && 'text-muted-foreground')}>
                      <td className={cn('w-20 px-4 py-2.5 whitespace-nowrap', st === 'overdue' && 'font-medium text-red-700 dark:text-red-400')}>
                        {formatTime(r.dueAt)}
                      </td>
                      <td className="px-2 py-2.5">
                        <Link to={`/c/${r.conversationId}`} className={cn('font-medium hover:underline', st === 'done' && 'line-through')}>
                          {displayName(r)}
                        </Link>
                        <div className="text-xs text-muted-foreground">+{r.waId}</div>
                      </td>
                      <td className="hidden px-2 py-2.5 sm:table-cell">
                        {tag ? (
                          <span className={cn('rounded px-1.5 py-px text-xs font-medium', tag.className)}>{tag.label}</span>
                        ) : (
                          <span className="text-xs text-muted-foreground">Other</span>
                        )}
                      </td>
                      <td className="px-2 py-2.5">{r.note}</td>
                      <td className="px-4 py-2.5 text-right whitespace-nowrap">
                        <Link
                          to={`/c/${r.conversationId}`}
                          title="Open chat"
                          aria-label="Open chat"
                          className={buttonVariants({ variant: 'ghost', size: 'icon' })}
                        >
                          <MessageSquare className="size-4" />
                        </Link>
                        <Button
                          variant="ghost"
                          size="icon"
                          title={r.doneAt ? 'Re-open' : 'Mark done'}
                          onClick={() => setDone.mutate({ id: r.id, done: !r.doneAt })}
                        >
                          {r.doneAt ? <RotateCcw className="size-4" /> : <Check className="size-4" />}
                        </Button>
                        <Button variant="ghost" size="icon" title="Delete" onClick={() => remove.mutate(r.id)}>
                          <Trash2 className="size-4" />
                        </Button>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </section>
        ))}
        {isPending && <p className="p-6 text-center text-sm text-muted-foreground">Loading…</p>}
        {isError && <p className="p-6 text-center text-sm text-destructive">Could not load reminders.</p>}
        {data && rows.length === 0 && (
          <p className="p-6 text-center text-sm text-muted-foreground">
            No reminders here yet. Open a chat and tap the bell to add one.
          </p>
        )}
      </div>
    </div>
  )
}
