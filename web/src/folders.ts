import type { ExistingFolder, FolderCandidate, FolderPreview, ImportMonitoring, Title } from './api/client'

/** What the user decided for one folder; what is absent follows the proposal. */
export interface FolderChoice {
  /** The title the folder is; null for none, undefined for the proposed one. */
  tmdbId?: number | null | undefined
  /** What is done for the media afterwards; undefined for the choice made for all folders. */
  monitoring?: ImportMonitoring
  /** The titles a search of the user found, shown in place of the proposed ones. */
  searched?: Title[]
}

/** The titles a folder can be given: those the user searched, else those proposed. */
export function candidatesOf(folder: ExistingFolder, choice: FolderChoice | undefined): FolderCandidate[] {
  return choice?.searched?.map(title => ({ title })) ?? folder.candidates
}

/** The title a folder will be imported as: the one chosen, else the first proposed. */
export function chosenTitle(folder: ExistingFolder, choice: FolderChoice | undefined): number | undefined {
  if (choice?.tmdbId === null) return undefined
  if (choice?.tmdbId !== undefined) return choice.tmdbId

  return candidatesOf(folder, choice)[0]?.title.tmdbId
}

/** What importing a folder would bring the title chosen for it, when the library has that title (ADR 0079). */
export function previewOf(folder: ExistingFolder, choice: FolderChoice | undefined): FolderPreview | undefined {
  const tmdbId = chosenTitle(folder, choice)
  if (tmdbId === undefined) return undefined

  return candidatesOf(folder, choice).find(candidate => candidate.title.tmdbId === tmdbId)?.preview
}

/** Whether a folder only holds copies of what the library has of its title: importing it would bring nothing. */
export function bringsNothing(folder: ExistingFolder, choice: FolderChoice | undefined): boolean {
  const preview = previewOf(folder, choice)

  return preview !== undefined && preview.brings === 0 && preview.held > 0
}

/** Whether no video of a folder is read as a film or an episode of its title: the user has a look before importing it. */
export function readsNothing(folder: ExistingFolder, choice: FolderChoice | undefined): boolean {
  const preview = previewOf(folder, choice)

  return preview !== undefined && preview.brings === 0 && preview.held === 0
}

/**
 * Whether a folder is imported with all the others, without a look: its
 * title was chosen by the user, or the proposal is exact.
 */
export function sureOf(folder: ExistingFolder, choice: FolderChoice | undefined): boolean {
  if (chosenTitle(folder, choice) === undefined) return false

  return typeof choice?.tmdbId === 'number' || (folder.exact && choice?.searched === undefined)
}

export type FolderFilter = 'all' | 'review' | 'ready' | 'held' | 'done'

export type FolderCounts = Record<FolderFilter, number>

/** Which status bucket a scanned folder belongs to. */
export function folderBucket(folder: ExistingFolder, choice: FolderChoice | undefined, done: boolean): Exclude<FolderFilter, 'all'> {
  if (done) return 'done'
  if (bringsNothing(folder, choice)) return 'held'
  if (readsNothing(folder, choice)) return 'review'
  if (sureOf(folder, choice)) return 'ready'

  return 'review'
}

/** Counts scanned folders across every status bucket. */
export function countFolders(
  folders: readonly ExistingFolder[],
  choices: Record<string, FolderChoice | undefined>,
  doneNames: ReadonlySet<string>,
): FolderCounts {
  const counts: FolderCounts = { all: folders.length, review: 0, ready: 0, held: 0, done: 0 }
  for (const folder of folders) {
    counts[folderBucket(folder, choices[folder.name], doneNames.has(folder.name))]++
  }

  return counts
}

/** Whether a scanned folder matches the active status tab and text filter. */
export function matchesFolderFilter(
  folder: ExistingFolder,
  choice: FolderChoice | undefined,
  done: boolean,
  filter: FolderFilter,
  query: string,
): boolean {
  if (filter !== 'all' && folderBucket(folder, choice, done) !== filter) return false
  const needle = query.trim().toLowerCase()
  if (needle === '') return true
  if (folder.name.toLowerCase().includes(needle) || folder.title.toLowerCase().includes(needle)) return true

  return candidatesOf(folder, choice).some(
    candidate => candidate.title.title.toLowerCase().includes(needle) || candidate.title.originalTitle.toLowerCase().includes(needle),
  )
}
