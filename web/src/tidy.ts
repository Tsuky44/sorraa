import type { LibraryRenameItem, LibraryTidyItem, RenameStatus, TidyCategory } from './api/client'
import { matches } from './navigation'

export type TidyFilter = 'all' | TidyCategory
export type RenameFilter = 'all' | RenameStatus

/** Stable key identifying a tidy item across renders and selections. */
export function tidyItemKey(item: Pick<LibraryTidyItem, 'rootFolderId' | 'path' | 'mediaFileId'>): string {
  return `${item.rootFolderId}:${item.mediaFileId ?? 0}:${item.path}`
}

/** Stable key identifying a rename item across renders and selections. */
export function renameItemKey(item: Pick<LibraryRenameItem, 'rootFolderId' | 'from'>): string {
  return `${item.rootFolderId}:${item.from}`
}

/** Filters tidy items by category and search text. */
export function filterTidyItems(items: readonly LibraryTidyItem[], category: TidyFilter, query: string): LibraryTidyItem[] {
  const q = query.trim()

  return items.filter(item => {
    if (category !== 'all' && item.category !== category) return false
    if (q === '') return true

    return matches(`${item.path} ${item.mediaTitle ?? ''} ${item.keptPath ?? ''}`, q)
  })
}

/** Sums the size in bytes of the selected tidy items. */
export function selectedTidyBytes(items: readonly LibraryTidyItem[], selected: ReadonlySet<string>): number {
  let total = 0
  for (const item of items) {
    if (selected.has(tidyItemKey(item))) total += item.size
  }

  return total
}

/** Filters rename items by status and search text. */
export function filterRenameItems(items: readonly LibraryRenameItem[], status: RenameFilter, query: string): LibraryRenameItem[] {
  const q = query.trim()

  return items.filter(item => {
    if (status !== 'all' && item.status !== status) return false
    if (q === '') return true

    return matches(`${item.mediaTitle} ${item.from} ${item.to}`, q)
  })
}
