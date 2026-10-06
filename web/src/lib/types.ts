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
  lastMessage?: {
    type: string
    body: MessageBody
    direction: 'in' | 'out'
    status: MessageStatus
  }
}

export interface Thread {
  conversation: Conversation
  messages: Message[]
}

export interface User {
  email: string
  role: string
}
