import { Bell, CalendarDays, Clock, StickyNote } from 'lucide-react'
import { useState } from 'react'

import { useAddReminder } from '@/api/reminders'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'

const pad = (n: number) => String(n).padStart(2, '0')
const dateValue = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
const timeValue = (d: Date) => `${pad(d.getHours())}:${pad(d.getMinutes())}`

/** Today, with the time rounded up to the next half hour. */
function defaults() {
  const d = new Date()
  d.setMinutes(d.getMinutes() < 30 ? 30 : 60, 0, 0)
  return { date: dateValue(d), time: timeValue(d) }
}

const addDays = (n: number) => {
  const d = new Date()
  d.setDate(d.getDate() + n)
  return dateValue(d)
}

const nextMonday = () => addDays(((8 - new Date().getDay()) % 7) || 7)

const QUICK_DATES = [
  { label: 'Today', value: () => addDays(0) },
  { label: 'Tomorrow', value: () => addDays(1) },
  { label: 'Next Monday', value: nextMonday },
]

/** Dialog to set a follow-up on a chat: date (today by default), time and a short note. */
export default function ReminderDialog({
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
  const add = useAddReminder(conversationId)
  const [date, setDate] = useState(() => defaults().date)
  const [time, setTime] = useState(() => defaults().time)
  const [note, setNote] = useState('')

  const change = (o: boolean) => {
    if (o) {
      const d = defaults()
      setDate(d.date)
      setTime(d.time)
    } else {
      setNote('')
      add.reset()
    }
    onOpenChange(o)
  }

  const dueAt = date && time ? Math.floor(new Date(`${date}T${time}`).getTime() / 1000) : NaN
  const save = () => {
    if (!Number.isFinite(dueAt)) return
    add.mutate({ dueAt, note }, { onSuccess: () => change(false) })
  }

  return (
    <Dialog open={open} onOpenChange={change}>
      <DialogContent>
        <div className="space-y-1">
          <DialogTitle>Add a reminder</DialogTitle>
          <DialogDescription>Remind yourself to follow up with {name}.</DialogDescription>
        </div>

        <div className="flex flex-wrap gap-1.5">
          {QUICK_DATES.map(({ label, value }) => (
            <Button key={label} type="button" size="sm" variant={date === value() ? 'default' : 'outline'} onClick={() => setDate(value())}>
              {label}
            </Button>
          ))}
        </div>

        <div className="grid grid-cols-2 gap-3">
          <div className="space-y-1.5">
            <label htmlFor="reminder-date" className="flex items-center gap-1.5 font-medium">
              <CalendarDays className="size-4 text-muted-foreground" /> Date
            </label>
            <Input id="reminder-date" type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          </div>
          <div className="space-y-1.5">
            <label htmlFor="reminder-time" className="flex items-center gap-1.5 font-medium">
              <Clock className="size-4 text-muted-foreground" /> Time
            </label>
            <Input id="reminder-time" type="time" value={time} onChange={(e) => setTime(e.target.value)} />
          </div>
        </div>

        <div className="space-y-1.5">
          <label htmlFor="reminder-note" className="flex items-center gap-1.5 font-medium">
            <StickyNote className="size-4 text-muted-foreground" /> Note <span className="font-normal text-muted-foreground">(optional)</span>
          </label>
          <Textarea
            id="reminder-note"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            maxLength={500}
            placeholder="e.g. Asked us to call next Monday"
            className="min-h-20"
          />
        </div>

        {add.isError && <p className="text-xs text-destructive">Could not save the reminder. Try again.</p>}

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => change(false)}>
            Cancel
          </Button>
          <Button type="button" disabled={!Number.isFinite(dueAt) || add.isPending} onClick={save}>
            <Bell className="size-4" />
            {add.isPending ? 'Saving…' : 'Save reminder'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
