import { FileText, ImageIcon, MapPin, Mic, Video } from 'lucide-react'
import { useState, type ReactNode } from 'react'

import { endpoints } from '@/api/endpoints'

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

/** Plays a customer's voice note. The browser sends the sign-in cookie, so the audio URL needs no token. */
function VoicePlayer({ id }: { id: number }) {
  const [failed, setFailed] = useState(false)
  if (failed) {
    return (
      <div className="mb-1 flex items-center gap-2 rounded-md bg-black/5 px-2 py-2 text-muted-foreground dark:bg-white/5">
        <Mic className="size-4" />
        <span>Voice message can't be played (expired or unsupported format)</span>
      </div>
    )
  }
  return (
    <audio
      controls
      preload="none"
      src={endpoints.messageMedia(id)}
      onError={() => setFailed(true)}
      className="mb-1 h-10 w-full min-w-56 max-w-72"
    />
  )
}

/** Shows a customer's photo; tapping opens the full size in a new tab. */
function Photo({ id }: { id: number }) {
  const [failed, setFailed] = useState(false)
  if (failed) {
    return (
      <div className="mb-1 flex items-center gap-2 rounded-md bg-black/5 px-2 py-2 text-muted-foreground dark:bg-white/5">
        <ImageIcon className="size-4" />
        <span>Photo can't be shown (expired or unsupported format)</span>
      </div>
    )
  }
  return (
    <a href={endpoints.messageMedia(id)} target="_blank" rel="noreferrer">
      <img
        src={endpoints.messageMedia(id)}
        alt="Photo"
        loading="lazy"
        onError={() => setFailed(true)}
        className="mb-1 max-h-72 rounded-md object-cover"
      />
    </a>
  )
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
        {m.type === 'audio' && m.body.mediaId ? (
          <VoicePlayer id={m.id} />
        ) : m.type === 'image' && m.body.mediaId ? (
          <Photo id={m.id} />
        ) : (
          media && (
            <div className="mb-1 flex items-center gap-2 rounded-md bg-black/5 px-2 py-2 text-muted-foreground dark:bg-white/5">
              {media.icon}
              <span>{m.body.filename || media.label}</span>
            </div>
          )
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
