import type { MediaKind, RootFolder, RootFolderSuggestion } from './api/client'

/**
 * What adding a suggestion asks for: to make it the default of its kind when
 * that kind has no default folder yet, else nothing more.
 */
export function suggestionDefaults(suggestion: RootFolderSuggestion, folders: readonly RootFolder[]): MediaKind[] {
  const kind = suggestion.kind
  if (kind === undefined || folders.some(folder => folder.defaultFor.includes(kind))) return []

  return [kind]
}

/** The share of the videos that are episodes, or films, in whole percent. */
export function shareOf(suggestion: RootFolderSuggestion, of: 'episodes' | 'films'): number {
  if (suggestion.videos === 0) return 0
  const episodes = suggestion.episodes / suggestion.videos

  return Math.round(100 * (of === 'episodes' ? episodes : 1 - episodes))
}

/** The separator of the folders of a path: a backslash on Windows. */
export function separatorOf(path: string): string {
  return /^[A-Za-z]:\\/.test(path) || (path.includes('\\') && !path.includes('/')) ? '\\' : '/'
}

/** One step of the path of a folder: its name, and the path to open it. */
export interface Crumb {
  name: string
  path: string
}

/**
 * The steps of an absolute path, the top first: `/media/Series` is `/`,
 * `media`, `Series`; `D:\Films` is `D:\`, `Films`.
 */
export function crumbsOf(path: string): Crumb[] {
  const separator = separatorOf(path)
  const top = separator === '\\' ? path.slice(0, path.indexOf('\\') + 1) : '/'
  const crumbs: Crumb[] = [{ name: top, path: top }]
  let current = top
  for (const name of path.slice(top.length).split(separator)) {
    if (name === '') continue
    current = current.endsWith(separator) ? current + name : current + separator + name
    crumbs.push({ name, path: current })
  }

  return crumbs
}
