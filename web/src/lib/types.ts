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
  /** Product the customer asked about; '' when not known yet. */
  product: Product | ''
  /** Support's free-text note about the client (thread view only). */
  note?: string
  lastMessage?: {
    type: string
    body: MessageBody
    direction: 'in' | 'out'
    status: MessageStatus
  }
}

export type Product = 'channeling' | 'clinic' | 'optical'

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
