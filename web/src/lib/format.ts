import type { Conversation, MessageBody } from './types'

const DAY = 86_400_000

const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()
const daysAgo = (ts: number) => Math.round((startOfDay(new Date()) - startOfDay(new Date(ts * 1000))) / DAY)

export function formatTime(ts: number) {
  return new Date(ts * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

/** Divider label inside a thread: Today / Yesterday / weekday / full date. */
export function dayLabel(ts: number) {
  const n = daysAgo(ts)
  if (n === 0) return 'Today'
  if (n === 1) return 'Yesterday'
  const d = new Date(ts * 1000)
  if (n < 7) return d.toLocaleDateString([], { weekday: 'long' })
  return d.toLocaleDateString([], { day: 'numeric', month: 'long', year: 'numeric' })
}

/** Short timestamp for the conversation list. */
export function listTime(ts: number) {
  if (!ts) return ''
  const n = daysAgo(ts)
  if (n === 0) return formatTime(ts)
  if (n === 1) return 'Yesterday'
  const d = new Date(ts * 1000)
  if (n < 7) return d.toLocaleDateString([], { weekday: 'short' })
  return d.toLocaleDateString([], { day: '2-digit', month: '2-digit', year: '2-digit' })
}

export const displayName = (c: Pick<Conversation, 'contactName' | 'waId'>) =>
  c.contactName || `+${c.waId}`

export function initials(name: string) {
  const parts = name.replace(/^\+/, '').trim().split(/\s+/)
  return (parts[0]?.[0] ?? '?').toUpperCase() + (parts.length > 1 ? parts[parts.length - 1][0].toUpperCase() : '')
}

const MEDIA_LABEL: Record<string, string> = {
  image: '📷 Photo',
  video: '🎥 Video',
  audio: '🎵 Audio',
  document: '📄 Document',
  sticker: 'Sticker',
  location: '📍 Location',
  reaction: 'Reaction',
  unsupported: 'Unsupported message',
}

/** Text shown for a message in the list preview. */
export function previewText(type: string, body: MessageBody) {
  if (type === 'text' || type === 'button' || type === 'interactive') return body.text ?? ''
  const label = MEDIA_LABEL[type] ?? type
  return body.text ? `${label} ${body.text}` : label
}
