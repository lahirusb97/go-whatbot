import { Outlet, useMatch } from 'react-router-dom'

import ConversationList from '@/components/ConversationList'
import { cn } from '@/lib/utils'

// Two panes like WhatsApp Web. On phones only one pane shows at a time.
export default function InboxPage() {
  const open = useMatch('/c/:conversationId') !== null

  return (
    <div className="flex h-full overflow-hidden">
      <aside className={cn('w-full shrink-0 border-r md:w-[380px] md:max-w-[40%]', open ? 'hidden md:block' : 'block')}>
        <ConversationList />
      </aside>
      <main className={cn('min-w-0 flex-1', open ? 'block' : 'hidden md:block')}>
        <Outlet />
      </main>
    </div>
  )
}
