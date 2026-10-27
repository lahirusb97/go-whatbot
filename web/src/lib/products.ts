import type { Product, ProductTab } from './types'

/** Inbox tabs, in display order. */
export const PRODUCT_TABS: { value: ProductTab; label: string }[] = [
  { value: '', label: 'All' },
  { value: 'channeling', label: 'Channeling' },
  { value: 'hotel', label: 'Hotel' },
  { value: 'optical', label: 'Optical' },
  { value: 'other', label: 'Other' },
]

/** Short label and colour for a chat's product tag. */
export const PRODUCT_TAG: Record<Product, { label: string; className: string }> = {
  channeling: { label: 'Channeling', className: 'bg-sky-100 text-sky-800 dark:bg-sky-950 dark:text-sky-300' },
  hotel: { label: 'Hotel', className: 'bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-300' },
  optical: { label: 'Optical', className: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300' },
}
