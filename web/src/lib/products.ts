import type { Product, ProductTab } from './types'

/** Inbox tabs, in display order. */
export const PRODUCT_TABS: { value: ProductTab; label: string }[] = [
  { value: '', label: 'All' },
  { value: 'channeling', label: 'Channeling' },
  { value: 'clinic', label: 'Personal Channeling' },
  { value: 'optical', label: 'Optical' },
  { value: 'other', label: 'Other' },
]

/** Short label and colour for a chat's product tag. */
export const PRODUCT_TAG: Record<Product, { label: string; className: string }> = {
  channeling: { label: 'Channeling', className: 'bg-sky-100 text-sky-800 dark:bg-sky-950 dark:text-sky-300' },
  clinic: { label: 'Personal', className: 'bg-violet-100 text-violet-800 dark:bg-violet-950 dark:text-violet-300' },
  optical: { label: 'Optical', className: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300' },
}
