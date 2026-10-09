import type { ExistingFolder, FolderCandidate, ImportMonitoring, Title } from './api/client'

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

/**
 * Whether a folder is imported with all the others, without a look: its
 * title was chosen by the user, or the proposal is exact.
 */
export function sureOf(folder: ExistingFolder, choice: FolderChoice | undefined): boolean {
  if (chosenTitle(folder, choice) === undefined) return false

  return typeof choice?.tmdbId === 'number' || (folder.exact && choice?.searched === undefined)
}
