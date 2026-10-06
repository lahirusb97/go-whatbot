import { MessageCircle } from 'lucide-react'

export default function EmptyChat() {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-3 bg-panel-header p-6 text-center">
      <MessageCircle className="size-16 text-muted-foreground/50" />
      <h2 className="text-2xl font-light">WhatsApp Hub</h2>
      <p className="max-w-sm text-sm text-muted-foreground">
        Select a conversation to read and reply. New customer messages show up here instantly.
      </p>
    </div>
  )
}
