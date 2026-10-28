export interface MessageBody {
  text?: string
  mediaId?: string
  mimeType?: string
  filename?: string
}

export type MessageStatus = 'queued' | 'sent' | 'delivered' | 'read' | 'failed' | 'received'

export interface Message {
  id: number
  wamid?: string
  conversationId: number
  direction: 'in' | 'out'
  type: string
  body: MessageBody
  status: MessageStatus
  error?: string
  createdAt: number // unix seconds
}

export interface Conversation {
  id: number
  contactName: string
  waId: string
  lastMessageAt: number
  unreadCount: number
  lastInboundAt: number
  windowOpen: boolean
  /** False while support has switched the AI auto-reply off for this chat. */
  aiEnabled: boolean
  /** Product the customer asked about; '' when not known yet. */
  product: Product | ''
  lastMessage?: {
    type: string
    body: MessageBody
    direction: 'in' | 'out'
    status: MessageStatus
  }
}

export type Product = 'channeling' | 'hotel' | 'optical'

/** An inbox tab: one product, 'other' (not known yet) or '' (all chats). */
export type ProductTab = Product | 'other' | ''

export type CallOutcome = 'answered' | 'not_answered'

/** One phone call support made to the client. */
export interface CallLog {
  id: number
  outcome: CallOutcome
  note: string
  createdBy: string
  createdAt: number // unix seconds
}

export interface Thread {
  conversation: Conversation
  messages: Message[]
  /** Latest calls, newest first. */
  calls: CallLog[]
}

export interface User {
  email: string
  role: string
}

/** A follow-up set on a chat, e.g. "call me next Monday". */
export interface Reminder {
  id: number
  conversationId: number
  contactName: string
  waId: string
  product: Product | ''
  dueAt: number // unix seconds
  note: string
  doneAt: number // 0 while still open
  createdBy: string
  createdAt: number
}
