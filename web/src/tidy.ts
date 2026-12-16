import type {
  LibraryRenameItem,
  LibraryRenameRun,
  LibraryTidyCounts,
  LibraryTidyDeleteItem,
  LibraryTidyIgnoreItem,
  LibraryTidyItem,
  LibraryTidyScan,
  MediaKind,
  RenameStatus,
  TidyCategory,
  TidyScanStep,
} from './api/client'
import { matches } from './navigation'

/** The categories of findings, in the order they are shown. */
export const TIDY_CATEGORIES = ['duplicate', 'identical_quality', 'sample', 'extra', 'orphan', 'empty_dir'] as const satisfies readonly TidyCategory[]
/** The steps of a tidy scan, in their order. */
export const TIDY_STEPS = ['library', 'folders', 'classify'] as const satisfies readonly TidyScanStep[]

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

/** Sums the space the selected tidy items free, each the way it is turned. */
export function selectedTidyBytes(
  items: readonly LibraryTidyItem[],
  selected: ReadonlySet<string>,
  inverted: ReadonlySet<string> = new Set(),
): number {
  let total = 0
  for (const item of items) {
    const key = tidyItemKey(item)
    if (selected.has(key)) total += freedBytes(item, inverted.has(key))
  }

  return total
}

/** Whether the two files of a finding can be swapped: keeping the file found, removing the one kept. */
export function canInvert(item: LibraryTidyItem): boolean {
  return item.keptPath !== undefined && (item.category === 'duplicate' || item.category === 'identical_quality')
}

/** The space removing a finding frees: the file found, or the kept one when the pair is inverted. */
export function freedBytes(item: LibraryTidyItem, inverted: boolean): number {
  return inverted && canInvert(item) ? (item.keptSize ?? 0) : item.size
}

/** Whether removing a finding, the way it is turned, replaces a library file by the file found (ADR 0052). */
export function replacesLibraryFile(item: LibraryTidyItem, inverted: boolean): boolean {
  return inverted && item.category === 'duplicate' && item.keptMediaFileId !== undefined
}

/** What the deletion of a finding asks the server, the way it is turned. */
export function deletionOf(item: LibraryTidyItem, inverted: boolean): LibraryTidyDeleteItem {
  if (!inverted || !canInvert(item) || item.keptPath === undefined) {
    return {
      rootFolderId: item.rootFolderId,
      path: item.path,
      isDir: item.isDir,
      ...(item.mediaFileId === undefined ? {} : { mediaFileId: item.mediaFileId }),
    }
  }
  const kept: LibraryTidyDeleteItem = {
    rootFolderId: item.keptRootFolderId ?? item.rootFolderId,
    path: item.keptPath,
    ...(item.keptMediaFileId === undefined ? {} : { mediaFileId: item.keptMediaFileId }),
  }

  return replacesLibraryFile(item, true) ? { ...kept, replacement: { rootFolderId: item.rootFolderId, path: item.path } } : kept
}

/** What ignoring a finding asks the server. */
export function ignoreOf(item: LibraryTidyItem): LibraryTidyIgnoreItem {
  return {
    rootFolderId: item.rootFolderId,
    path: item.path,
    isDir: item.isDir,
    category: item.category,
    ...(item.mediaTitle === undefined ? {} : { mediaTitle: item.mediaTitle }),
    ...(item.keptPath === undefined ? {} : { keptPath: item.keptPath }),
  }
}

/** A title, or a folder no title claims, with its findings by season. */
export interface TidyGroup {
  key: string
  title: string
  mediaId?: number
  mediaKind?: MediaKind
  /** The seasons of a series, then what belongs to none; a film has one bucket with no season. */
  seasons: TidySeason[]
  items: LibraryTidyItem[]
}

/** The findings of one season of a group, or those of no season. */
export interface TidySeason {
  key: string
  /** Undefined for the findings of no season. */
  number?: number
  items: LibraryTidyItem[]
}

const SEASON_FOLDER = /\b(?:saison|season|series|staffel|temporada)\s*0*(\d{1,3})\b|(?:^|[\s._-])s0*(\d{1,3})(?=$|[\s._-]|e\d)/i

/** The season a folder name says, as "Saison 7 (1080p)", "Season 01" or "Show.S01.1080p" do. */
export function seasonOfFolder(name: string): number | undefined {
  const found = SEASON_FOLDER.exec(name)
  if (found === null) return undefined
  const number = Number(found[1] ?? found[2])

  return Number.isFinite(number) ? number : undefined
}

/** The season of a finding: the episode it copies, or the season folder it is in. */
export function seasonOf(item: LibraryTidyItem): number | undefined {
  if (item.seasonNumber !== undefined) return item.seasonNumber
  const parts = item.path.split('/')
  const below = parts.slice(1, item.isDir ? parts.length : parts.length - 1)
  for (const folder of below) {
    const season = seasonOfFolder(folder)
    if (season !== undefined) return season
  }

  return undefined
}

const CATEGORY_ORDER: Readonly<Record<TidyCategory, number>> = {
  duplicate: 0,
  identical_quality: 1,
  sample: 2,
  extra: 3,
  orphan: 4,
  empty_dir: 5,
}

/**
 * Groups findings by title, then by season: the findings about a title of the
 * library together, those of a folder no title claims by that folder. Groups
 * come by the space they free, the most first; seasons in order, what belongs
 * to none last; within a season by episode, then category.
 */
export function groupTidyItems(items: readonly LibraryTidyItem[], inverted: ReadonlySet<string> = new Set()): TidyGroup[] {
  const groups = new Map<string, TidyGroup>()
  const freed = new Map<string, number>()
  for (const item of items) {
    const top = item.path.split('/')[0] ?? item.path
    const key = item.mediaId === undefined ? `f:${item.rootFolderId}:${top}` : `m:${item.mediaId}`
    let group = groups.get(key)
    if (group === undefined) {
      group = { key, title: item.mediaTitle ?? top, seasons: [], items: [] }
      if (item.mediaId !== undefined) group.mediaId = item.mediaId
      if (item.mediaKind !== undefined) group.mediaKind = item.mediaKind
      groups.set(key, group)
    }
    group.items.push(item)
    freed.set(key, (freed.get(key) ?? 0) + freedBytes(item, inverted.has(tidyItemKey(item))))
  }

  const byEpisode = (a: LibraryTidyItem, b: LibraryTidyItem) =>
    (a.episodeNumber ?? Number.MAX_SAFE_INTEGER) - (b.episodeNumber ?? Number.MAX_SAFE_INTEGER) ||
    CATEGORY_ORDER[a.category] - CATEGORY_ORDER[b.category] ||
    b.size - a.size ||
    a.path.localeCompare(b.path)

  return [...groups.values()]
    .sort((a, b) => (freed.get(b.key) ?? 0) - (freed.get(a.key) ?? 0) || a.title.localeCompare(b.title))
    .map(group => {
      const film = group.mediaKind === 'movie'
      const seasons = new Map<string, TidySeason>()
      for (const item of group.items) {
        const number = film ? undefined : seasonOf(item)
        const key = `${group.key}:${number ?? 'none'}`
        let season = seasons.get(key)
        if (season === undefined) {
          season = number === undefined ? { key, items: [] } : { key, number, items: [] }
          seasons.set(key, season)
        }
        season.items.push(item)
      }
      const ordered = [...seasons.values()].sort((a, b) => (a.number ?? Number.MAX_SAFE_INTEGER) - (b.number ?? Number.MAX_SAFE_INTEGER))
      for (const season of ordered) season.items.sort(byEpisode)

      return { ...group, seasons: ordered, items: ordered.flatMap(season => season.items) }
    })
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

/** How far a rename run has come in its step, from 0 to 1. */
export function renameRunShare(run: Pick<LibraryRenameRun, 'status' | 'done' | 'total'>): number {
  if (run.status !== 'running') return 1
  if (run.total === 0) return 0

  return Math.min(run.done / run.total, 1)
}

/**
 * How many seconds the step of a rename run still needs at the pace it has
 * kept so far; undefined once the run ended or before anything of the step
 * is done. Every time is the server's, so the clock of the browser plays no part.
 */
export function renameRunRemaining(
  run: Pick<LibraryRenameRun, 'status' | 'done' | 'total' | 'startedAt' | 'stepStartedAt' | 'durationMs'>,
): number | undefined {
  if (run.status !== 'running' || run.done === 0 || run.done >= run.total) return undefined
  const stepMs = run.durationMs - (Date.parse(run.stepStartedAt) - Date.parse(run.startedAt))
  if (!(stepMs > 0)) return undefined

  return ((stepMs / run.done) * (run.total - run.done)) / 1000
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
