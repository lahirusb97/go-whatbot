import { useEffect, type RefObject } from 'react'

/** Calls [loadMore] when the [sentinel] element (placed after the last row) scrolls into view. */
export function useLoadMoreOnVisible(
  sentinel: RefObject<Element | null>,
  hasMore: boolean,
  loading: boolean,
  loadMore: () => void,
  rows: number,
) {
  useEffect(() => {
    const el = sentinel.current
    if (!el || !hasMore || loading || typeof IntersectionObserver === 'undefined') return
    const io = new IntersectionObserver((entries) => entries[0]?.isIntersecting && loadMore())
    io.observe(el)
    return () => io.disconnect()
    // rows: after a page arrives and the sentinel is still visible, observe again to load the next one
  }, [sentinel, hasMore, loading, loadMore, rows])
}
