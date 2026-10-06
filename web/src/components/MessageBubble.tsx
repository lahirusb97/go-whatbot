import { FileText, ImageIcon, MapPin, Mic, Video } from 'lucide-react'
import type { ReactNode } from 'react'

import { formatTime } from '@/lib/format'
import type { Message } from '@/lib/types'
import { cn } from '@/lib/utils'

import MessageTicks from './MessageTicks'

const MEDIA: Record<string, { icon: ReactNode; label: string }> = {
  image: { icon: <ImageIcon className="size-4" />, label: 'Photo' },
  video: { icon: <Video className="size-4" />, label: 'Video' },
  audio: { icon: <Mic className="size-4" />, label: 'Audio' },
  document: { icon: <FileText className="size-4" />, label: 'Document' },
  sticker: { icon: <ImageIcon className="size-4" />, label: 'Sticker' },
  location: { icon: <MapPin className="size-4" />, label: 'Location' },
}

export default function MessageBubble({ m }: { m: Message }) {
  const out = m.direction === 'out'
  const media = MEDIA[m.type]
  const text = m.body.text

  return (
    <div className={cn('flex', out ? 'justify-end' : 'justify-start')}>
      <div
        className={cn(
          'max-w-[85%] rounded-lg px-2.5 py-1.5 text-sm shadow-sm sm:max-w-[65%]',
          out ? 'rounded-tr-none bg-bubble-out' : 'rounded-tl-none bg-bubble-in',
        )}
      >
        {media && (
          <div className="mb-1 flex items-center gap-2 rounded-md bg-black/5 px-2 py-2 text-muted-foreground dark:bg-white/5">
            {media.icon}
            <span>{m.body.filename || media.label}</span>
          </div>
        )}
        {m.type === 'unsupported' && <p className="italic text-muted-foreground">Unsupported message type</p>}
        {text && <p className="whitespace-pre-wrap break-words">{text}</p>}

        <div className="-mb-0.5 mt-0.5 flex items-center justify-end gap-1 text-[11px] leading-none text-muted-foreground">
          <span>{formatTime(m.createdAt)}</span>
          {out && <MessageTicks status={m.status} error={m.error} />}
        </div>
        {m.status === 'failed' && m.error && <p className="mt-1 text-xs text-destructive">{m.error}</p>}
      </div>
    </div>
  )
}
