import type { ImportMode, ImportSettings, ImportSettingsDraft, NamingTemplates, PathMapping, PathMappingDraft } from './api/client'
import { separatorOf } from './rootFolders'

/** The ways a file is brought into the library, in the order to offer them. */
export const IMPORT_MODES = ['hardlink', 'copy', 'move'] as const satisfies readonly ImportMode[]

/** The bounds the server holds the numbers of the import to. */
const MAX_SEED_RATIO = 1000
const MAX_SEED_HOURS = 24 * 365
const MAX_FREE_GB = 1 << 20

/** How downloads are brought in, as the form holds it: the numbers as typed. */
export interface ImportForm {
  mode: ImportMode
  seedRatio: string
  seedHours: string
  minFree: string
}

export function importFormOf(settings: ImportSettings): ImportForm {
  return {
    mode: settings.mode,
    seedRatio: String(settings.seedMinRatio ?? 0),
    seedHours: String(settings.seedMinHours ?? 0),
    minFree: String(settings.minFreeGB ?? 0),
  }
}

/** A number as typed; an empty field is 0. */
function typed(value: string): number {
  return value.trim() === '' ? 0 : Number(value)
}

/** What the form asks the server; the names are sent as they are, Naming changes them. */
export function importDraftOf(form: ImportForm, naming: NamingTemplates): ImportSettingsDraft {
  return {
    mode: form.mode,
    naming,
    seedMinRatio: typed(form.seedRatio),
    seedMinHours: typed(form.seedHours),
    minFreeGB: typed(form.minFree),
  }
}

/** Whether the numbers typed are ones the server takes. */
export function importFormValid(form: ImportForm): boolean {
  const ratio = typed(form.seedRatio)
  const hours = typed(form.seedHours)
  const free = typed(form.minFree)

  return (
    Number.isFinite(ratio) &&
    ratio >= 0 &&
    ratio <= MAX_SEED_RATIO &&
    Number.isInteger(hours) &&
    hours >= 0 &&
    hours <= MAX_SEED_HOURS &&
    Number.isInteger(free) &&
    free >= 0 &&
    free <= MAX_FREE_GB
  )
}

/** A path mapping as its form holds it; share 0 is the disk sorraa runs on. */
export interface MappingForm {
  clientId: number | undefined
  shareId: number
  remotePath: string
  localPath: string
}

/** The form of a new mapping, for the client given, or of one to change. */
export function mappingFormOf(mapping: PathMapping | null, firstClient: number | undefined): MappingForm {
  return {
    clientId: mapping?.downloadClientId ?? firstClient,
    shareId: mapping?.remoteShareId ?? 0,
    remotePath: mapping?.remotePath ?? '',
    localPath: mapping?.localPath ?? '',
  }
}

export function mappingFormComplete(form: MappingForm): boolean {
  return form.clientId !== undefined && form.remotePath.trim() !== '' && form.localPath.trim() !== ''
}

export function mappingDraftOf(form: MappingForm): PathMappingDraft {
  return {
    downloadClientId: form.clientId ?? 0,
    remotePath: form.remotePath.trim(),
    localPath: form.localPath.trim(),
    ...(form.shareId === 0 ? {} : { remoteShareId: form.shareId }),
  }
}

/** A folder with a file in it, written with the separator the folder uses. */
function within(folder: string, file: string): string {
  const separator = separatorOf(folder)
  const trimmed = folder.replace(/[\\/]+$/, '')

  return `${trimmed}${separator}${file}`
}

/** One file as the client names it and as sorraa finds it; undefined until both folders are typed. */
export function mappedExample(remote: string, local: string, file: string): { remote: string; local: string } | undefined {
  if (remote.trim() === '' || local.trim() === '') return undefined

  return { remote: within(remote.trim(), file), local: within(local.trim(), file) }
}
