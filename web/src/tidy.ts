import type {
  LibraryRenameItem,
  LibraryTidyCounts,
  LibraryTidyItem,
  LibraryTidyScan,
  RenameStatus,
  TidyCategory,
} from './api/client'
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

/** The folders a scan has read out of those it reads, over every root folder it could read. */
export function scanFolders(scan: Pick<LibraryTidyScan, 'roots'>): { done: number; total: number } {
  let done = 0
  let total = 0
  for (const root of scan.roots) {
    done += root.foldersDone
    total += root.folders
  }

  return { done, total }
}

/** How far a scan has come, from 0 to 1: reading the library is the start, the folders all the rest. */
export function scanShare(scan: Pick<LibraryTidyScan, 'roots' | 'status' | 'step'>): number {
  if (scan.status !== 'running' || scan.step === 'classify') return 1
  if (scan.step === 'library') return 0
  const { done, total } = scanFolders(scan)

  return total === 0 ? 1 : done / total
}

const COUNT_OF: Readonly<Record<TidyCategory, keyof LibraryTidyCounts>> = {
  duplicate: 'duplicate',
  identical_quality: 'identicalQuality',
  sample: 'sample',
  extra: 'extra',
  orphan: 'orphan',
  empty_dir: 'emptyDir',
}

/** The categories found so far, in the order given, with how many of each; none that is empty. */
export function foundCategories(
  counts: LibraryTidyCounts,
  order: readonly TidyCategory[],
): { category: TidyCategory; count: number }[] {
  return order.map(category => ({ category, count: counts[COUNT_OF[category]] })).filter(found => found.count > 0)
}
