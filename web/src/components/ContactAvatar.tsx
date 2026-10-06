import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { cn } from '@/lib/utils'
import { initials } from '@/lib/format'

// Stable colour per contact, like the grey/coloured default avatars in WhatsApp.
const PALETTE = ['bg-emerald-600', 'bg-sky-600', 'bg-violet-600', 'bg-amber-600', 'bg-rose-600', 'bg-teal-600']

export default function ContactAvatar({ name, seed, className }: { name: string; seed: string; className?: string }) {
  const color = PALETTE[[...seed].reduce((a, c) => a + c.charCodeAt(0), 0) % PALETTE.length]
  return (
    <Avatar className={cn('size-11', className)}>
      <AvatarFallback className={cn('text-white', color)}>{initials(name)}</AvatarFallback>
    </Avatar>
  )
}
