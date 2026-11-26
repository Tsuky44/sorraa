import { describe, expect, it } from 'vitest'

import type { LibraryItem, LibraryItemPage } from './api/client'
import { KEPT_LISTS, KEPT_MEDIA, forgetLists, keepList, keptList } from './libraryCache'

/** A storage in memory that refuses values longer than limit characters. */
function memory(limit = Infinity) {
  const values = new Map<string, string>()

  return {
    values,
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => {
      if (value.length > limit) throw new DOMException('full', 'QuotaExceededError')
      values.set(key, value)
    },
    removeItem: (key: string) => void values.delete(key),
  }
}

function page(size: number, from: number, next?: string): LibraryItemPage {
  const items = Array.from({ length: size }, (_, i) => ({ id: from + i, title: `Title ${from + i}` }) as LibraryItem)

  return { items, total: 10_000, nextCursor: next }
}

describe('the lists kept on this device', () => {
  it('gives back the list kept under a key', () => {
    const store = memory()
    keepList('films', [page(2, 1, 'c2')], 42, store)

    expect(keptList('films', store)).toEqual({ key: 'films', savedAt: 42, pages: [page(2, 1, 'c2')] })
    expect(keptList('series', store)).toBeUndefined()
  })

  it('keeps whole pages up to its bound, the first page always', () => {
    const store = memory()
    keepList('all', [page(100, 1, 'a'), page(500, 101, 'b'), page(500, 601)], 1, store)
    expect(keptList('all', store)?.pages.map(p => p.items.length)).toEqual([100, 500])

    keepList('big', [page(KEPT_MEDIA + 1, 1)], 1, store)
    expect(keptList('big', store)?.pages).toHaveLength(1)
  })

  it('keeps the last lists shown, the older ones with their first page only', () => {
    const store = memory()
    for (let n = 0; n <= KEPT_LISTS; n++) keepList(`list ${n}`, [page(1, n, 'next'), page(1, 100 + n)], n, store)

    expect(keptList('list 0', store)).toBeUndefined()
    expect(keptList(`list ${KEPT_LISTS}`, store)?.pages).toHaveLength(2)
    expect(keptList('list 1', store)?.pages).toHaveLength(1)
  })

  it('makes room when the storage is full, then gives up quietly', () => {
    // Room for the new list with its two pages, not for the old one beside it.
    const store = memory(900)
    keepList('old', [page(5, 1)], 1, store)
    keepList('new', [page(5, 1, 'more'), page(20, 6)], 2, store)
    expect(keptList('old', store)).toBeUndefined()
    expect(keptList('new', store)?.pages).toHaveLength(2)

    keepList('huge', [page(500, 1)], 3, store)
    expect(keptList('huge', store)).toBeUndefined()
    expect(keptList('new', store)).toBeDefined()
  })

  it('ignores what it cannot read, and forgets everything at once', () => {
    const store = memory()
    store.setItem('sorraa.library.lists', '{"format":1,"lists":[{"key":"broken"}]}')
    expect(keptList('broken', store)).toBeUndefined()
    store.setItem('sorraa.library.lists', 'not json')
    expect(keptList('broken', store)).toBeUndefined()

    keepList('films', [page(1, 1)], 1, store)
    forgetLists(store)
    expect(store.values.size).toBe(0)
  })
})
