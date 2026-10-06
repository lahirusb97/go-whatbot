import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'

import { endpoints } from '@/api/endpoints'

/** Subscribes to server events and refreshes whatever changed. No polling. */
export function useEvents() {
  const qc = useQueryClient()

  useEffect(() => {
    const es = new EventSource(endpoints.events, { withCredentials: true })

    es.onmessage = (e) => {
      const ev = JSON.parse(e.data) as { type: string; conversationId: number }
      qc.invalidateQueries({ queryKey: ['conversations'] })
      qc.invalidateQueries({ queryKey: ['thread', ev.conversationId] })
    }
    // After a dropped connection, anything may have changed.
    es.onopen = () => {
      qc.invalidateQueries({ queryKey: ['conversations'] })
      qc.invalidateQueries({ queryKey: ['thread'] })
    }

    return () => es.close()
  }, [qc])
}
