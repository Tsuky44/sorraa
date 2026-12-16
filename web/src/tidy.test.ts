import { describe, expect, it } from 'vitest'

import type { LibraryRenameItem, LibraryTidyItem } from './api/client'
import {
  canInvert,
  deletionOf,
  filterRenameItems,
  filterTidyItems,
  foundCategories,
  freedBytes,
  groupTidyItems,
  ignoreOf,
  renameItemKey,
  renameRunRemaining,
  renameRunShare,
  replacesLibraryFile,
  scanFolders,
  seasonOf,
  seasonOfFolder,
  scanShare,
  selectedTidyBytes,
  tidyItemKey,
} from './tidy'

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

describe('tidy scan progress', () => {
  const roots = [
    { rootFolderId: 1, path: '/media/Films', folders: 418, foldersDone: 418, files: 2113, skipped: false },
    { rootFolderId: 2, path: '/media/Series', folders: 246, foldersDone: 64, files: 5870, skipped: false },
    { rootFolderId: 3, path: '/media/Gone', folders: 0, foldersDone: 0, files: 0, skipped: true },
  ]

  it('counts the folders read over every root folder', () => {
    expect(scanFolders({ roots })).toEqual({ done: 482, total: 664 })
  })

  it('reads the share from the step and the folders', () => {
    expect(scanShare({ roots, status: 'running', step: 'library' })).toBe(0)
    expect(scanShare({ roots, status: 'running', step: 'folders' })).toBeCloseTo(482 / 664)
    expect(scanShare({ roots, status: 'running', step: 'classify' })).toBe(1)
    expect(scanShare({ roots: [], status: 'running', step: 'folders' })).toBe(1)
    expect(scanShare({ roots, status: 'done', step: 'classify' })).toBe(1)
  })

  it('lists the categories found, in order, leaving out the empty ones', () => {
    const counts = { duplicate: 14, identicalQuality: 0, sample: 23, extra: 0, orphan: 2, emptyDir: 6 }
    expect(foundCategories(counts, ['duplicate', 'identical_quality', 'sample', 'extra', 'orphan', 'empty_dir'])).toEqual([
      { category: 'duplicate', count: 14 },
      { category: 'sample', count: 23 },
      { category: 'orphan', count: 2 },
      { category: 'empty_dir', count: 6 },
    ])
  })
})

describe('tidy pairs and groups', () => {
  const libraryCopy: LibraryTidyItem = {
    rootFolderId: 2,
    rootPath: '/media/Series',
    path: 'Game Of Thrones/Saison 07 (2160p)/HBO - Game Of Thrones S07 E07 Final Multi 2160p.mkv',
    isDir: false,
    category: 'duplicate',
    size: 46_156_865_395,
    mediaId: 462,
    mediaKind: 'series',
    mediaTitle: 'Game of Thrones',
    seasonNumber: 7,
    episodeNumber: 7,
    keptRootFolderId: 2,
    keptPath: 'Game Of Thrones/Saison 7 (1080p)/Game Of Thrones S07E07 [1080p] BluRay x264-PopHD.mkv',
    keptSize: 2_095_497_940,
    keptMediaFileId: 2986,
    keptBecause: 'library_file',
  }
  const bonus: LibraryTidyItem = {
    rootFolderId: 2,
    rootPath: '/media/Series',
    path: 'Game Of Thrones/Saison 7 (1080p)/Bonus/Fire and Steel VOSTFR 1080p BluRay x264-PopHD.mkv',
    isDir: false,
    category: 'extra',
    size: 616_719_956,
    mediaId: 462,
    mediaKind: 'series',
    mediaTitle: 'Game of Thrones',
  }
  const outside: LibraryTidyItem = {
    rootFolderId: 1,
    rootPath: '/media/Films',
    path: 'Inception.2010.720p.mkv',
    isDir: false,
    category: 'duplicate',
    size: 3000,
    keptRootFolderId: 1,
    keptPath: 'Inception.2010.1080p.mkv',
    keptSize: 9000,
    keptBecause: 'larger',
  }
  const emptyDir: LibraryTidyItem = {
    rootFolderId: 2,
    rootPath: '/media/Series',
    path: 'Nine Perfect Strangers/Nine.Perfect.Strangers.S01.MULTi.1080p.AMZN.WEB-DL',
    isDir: true,
    category: 'empty_dir',
    size: 52_974,
  }

  it('deletes the file found, or the kept one once inverted', () => {
    expect(freedBytes(libraryCopy, false)).toBe(46_156_865_395)
    expect(freedBytes(libraryCopy, true)).toBe(2_095_497_940)
    expect(freedBytes(bonus, true)).toBe(616_719_956)
    expect(canInvert(bonus)).toBe(false)

    expect(deletionOf(libraryCopy, false)).toEqual({ rootFolderId: 2, path: libraryCopy.path, isDir: false })
    expect(replacesLibraryFile(libraryCopy, true)).toBe(true)
    expect(deletionOf(libraryCopy, true)).toEqual({
      rootFolderId: 2,
      path: libraryCopy.keptPath,
      mediaFileId: 2986,
      replacement: { rootFolderId: 2, path: libraryCopy.path },
    })
    expect(replacesLibraryFile(outside, true)).toBe(false)
    expect(deletionOf(outside, true)).toEqual({ rootFolderId: 1, path: 'Inception.2010.1080p.mkv' })

    const selected = new Set([tidyItemKey(libraryCopy), tidyItemKey(bonus)])
    expect(selectedTidyBytes([libraryCopy, bonus, outside], selected, new Set([tidyItemKey(libraryCopy)]))).toBe(2_095_497_940 + 616_719_956)
  })

  it('ignores a finding by where it is', () => {
    expect(ignoreOf(emptyDir)).toEqual({ rootFolderId: 2, path: emptyDir.path, isDir: true, category: 'empty_dir' })
    expect(ignoreOf(libraryCopy)).toMatchObject({ mediaTitle: 'Game of Thrones', keptPath: libraryCopy.keptPath })
  })

  it('reads the season of a folder', () => {
    expect(seasonOfFolder('Saison 7 (1080p)')).toBe(7)
    expect(seasonOfFolder('Season 01')).toBe(1)
    expect(seasonOfFolder('Nine.Perfect.Strangers.S01.MULTi.1080p')).toBe(1)
    expect(seasonOfFolder('Bonus')).toBeUndefined()
    expect(seasonOf(bonus)).toBe(7)
    expect(seasonOf(emptyDir)).toBe(1)
  })

  it('groups findings by title, then season, the largest groups first', () => {
    const groups = groupTidyItems([bonus, outside, emptyDir, libraryCopy])
    expect(groups.map(group => group.title)).toEqual(['Game of Thrones', 'Nine Perfect Strangers', 'Inception.2010.720p.mkv'])
    const [got] = groups
    expect(got?.seasons.map(season => season.number)).toEqual([7])
    expect(got?.items.map(item => item.category)).toEqual(['duplicate', 'extra'])

    const inverted = groupTidyItems([bonus, libraryCopy, outside], new Set([tidyItemKey(libraryCopy)]))
    expect(inverted[0]?.title).toBe('Game of Thrones')
  })
})

describe('rename run progress', () => {
  const run = {
    status: 'running' as const,
    done: 30,
    total: 120,
    startedAt: '2026-12-16T20:00:00Z',
    stepStartedAt: '2026-12-16T20:00:40Z',
    durationMs: 100_000,
  }

  it('tells the share of the step done', () => {
    expect(renameRunShare(run)).toBe(0.25)
    expect(renameRunShare({ ...run, done: 0, total: 0 })).toBe(0)
    expect(renameRunShare({ ...run, status: 'done' })).toBe(1)
  })

  it('works out what is left at the pace of the step, by the server clock alone', () => {
    // 60 s into the step for 30 files: 90 left take 180 s.
    expect(renameRunRemaining(run)).toBe(180)
  })

  it('says nothing before a file of the step is done or once the run ended', () => {
    expect(renameRunRemaining({ ...run, done: 0 })).toBeUndefined()
    expect(renameRunRemaining({ ...run, status: 'done' })).toBeUndefined()
    expect(renameRunRemaining({ ...run, done: 120 })).toBeUndefined()
  })
})
