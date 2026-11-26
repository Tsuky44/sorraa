import { describe, expect, it } from 'vitest'

import type { LibraryRenameItem, LibraryTidyItem } from './api/client'
import { filterRenameItems, filterTidyItems, renameItemKey, selectedTidyBytes, tidyItemKey } from './tidy'

describe('tidy helpers', () => {
  const items: LibraryTidyItem[] = [
    {
      rootFolderId: 1,
      rootPath: '/movies',
      path: 'The Matrix (1999)/The.Matrix.720p.avi',
      isDir: false,
      category: 'duplicate',
      size: 1500,
      mediaId: 10,
      mediaTitle: 'The Matrix',
      keptPath: 'The Matrix (1999)/The Matrix.mkv',
    },
    {
      rootFolderId: 1,
      rootPath: '/movies',
      path: 'The Matrix (1999)/sample.mkv',
      isDir: false,
      category: 'sample',
      size: 200,
    },
    {
      rootFolderId: 1,
      rootPath: '/movies',
      path: 'Old Dir',
      isDir: true,
      category: 'empty_dir',
      size: 50,
    },
  ]

  it('filters by category and search text and sums selected bytes', () => {
    expect(filterTidyItems(items, 'all', '')).toHaveLength(3)
    expect(filterTidyItems(items, 'duplicate', '')).toHaveLength(1)
    expect(filterTidyItems(items, 'all', 'sample')).toHaveLength(1)
    expect(filterTidyItems(items, 'all', 'matrix')).toHaveLength(2)

    const [first, , third] = items
    expect(first).toBeDefined()
    expect(third).toBeDefined()
    if (first !== undefined && third !== undefined) {
      const selected = new Set([tidyItemKey(first), tidyItemKey(third)])
      expect(selectedTidyBytes(items, selected)).toBe(1550)
    }
  })
})

describe('rename helpers', () => {
  const items: LibraryRenameItem[] = [
    {
      mediaId: 1,
      mediaKind: 'movie',
      mediaTitle: 'The Matrix',
      rootFolderId: 1,
      rootPath: '/movies',
      from: 'matrix.mkv',
      to: 'The Matrix (1999)/The Matrix (1999).mkv',
      status: 'ready',
    },
    {
      mediaId: 2,
      mediaKind: 'movie',
      mediaTitle: 'Inception',
      rootFolderId: 1,
      rootPath: '/movies',
      from: 'inc.mkv',
      to: 'Inception (2010)/Inception (2010).mkv',
      status: 'conflict',
      reason: 'destination_exists',
    },
  ]

  it('filters by status and search query and builds stable keys', () => {
    expect(filterRenameItems(items, 'all', '')).toHaveLength(2)
    expect(filterRenameItems(items, 'ready', '')).toHaveLength(1)
    expect(filterRenameItems(items, 'all', 'inception')).toHaveLength(1)
    const [first] = items
    expect(first).toBeDefined()
    if (first !== undefined) {
      expect(renameItemKey(first)).toBe('1:matrix.mkv')
    }
  })
})
