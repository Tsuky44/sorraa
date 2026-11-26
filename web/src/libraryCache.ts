import type { LibraryItemPage } from './api/client'

/**
 * The lists of the library kept on this device between two visits (ADR 0044): shown as soon as the page opens, then
 * refreshed. A list is named by its criteria and its sort.
 */

const STORAGE_KEY = 'sorraa.library.lists'
/** Raised when what is stored changes shape: an older value is then ignored. */
const FORMAT = 1
/** How many lists are kept, the last shown first. */
export const KEPT_LISTS = 4
/** How many media of the last list shown are kept, in whole pages; the other lists keep their first page. */
export const KEPT_MEDIA = 1000

export interface KeptList {
  key: string
  /** When the list was received, in milliseconds since 1970. */
  savedAt: number
  pages: LibraryItemPage[]
}

type Store = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>

function storage(): Store | undefined {
  try {
    return globalThis.localStorage
  } catch {
    // Storage can be blocked: nothing is kept then.
    return undefined
  }
}

function isList(value: unknown): value is KeptList {
  const list = value as Partial<KeptList> | null
  return (
    typeof list?.key === 'string' &&
    typeof list.savedAt === 'number' &&
    Array.isArray(list.pages) &&
    list.pages.length > 0 &&
    list.pages.every(page => Array.isArray((page as Partial<LibraryItemPage> | null)?.items))
  )
}

function readAll(store: Store | undefined): KeptList[] {
  try {
    const parsed = JSON.parse(store?.getItem(STORAGE_KEY) ?? 'null') as { format?: unknown; lists?: unknown } | null
    if (parsed?.format !== FORMAT || !Array.isArray(parsed.lists)) return []

    return parsed.lists.filter(isList)
  } catch {
    // An unreadable value is as good as none.
    return []
  }
}

/** The list kept under key, if any. */
export function keptList(key: string, store = storage()): KeptList | undefined {
  return readAll(store).find(list => list.key === key)
}

/** The first pages of a list that hold at most limit media, the first page always. */
function firstPages(pages: LibraryItemPage[], limit: number): LibraryItemPage[] {
  const kept: LibraryItemPage[] = []
  let media = 0
  for (const page of pages) {
    if (kept.length > 0 && media + page.items.length > limit) break
    kept.push(page)
    media += page.items.length
  }

  return kept
}

/** Keeps a list as the last one shown; when the storage is full the older lists make room, then the later pages. */
export function keepList(key: string, pages: LibraryItemPage[], savedAt = Date.now(), store = storage()): void {
  if (store === undefined || pages.length === 0) return
  const others = readAll(store)
    .filter(list => list.key !== key)
    .slice(0, KEPT_LISTS - 1)
    .map(list => ({ ...list, pages: list.pages.slice(0, 1) }))
  const attempts = [
    [{ key, savedAt, pages: firstPages(pages, KEPT_MEDIA) }, ...others],
    [{ key, savedAt, pages: firstPages(pages, KEPT_MEDIA) }],
    [{ key, savedAt, pages: pages.slice(0, 1) }],
  ]
  for (const lists of attempts) {
    try {
      store.setItem(STORAGE_KEY, JSON.stringify({ format: FORMAT, lists }))

      return
    } catch {
      // Too large for what is left of the storage: try with less.
    }
  }
}

/** Forgets every list kept, as at sign-out. */
export function forgetLists(store = storage()): void {
  try {
    store?.removeItem(STORAGE_KEY)
  } catch {
    // Nothing kept, nothing to forget.
  }
}
