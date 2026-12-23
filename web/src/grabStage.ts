import type { Grab } from './api/client'
import { formatDuration } from './search'

/**
 * Where a grab stands (ADR 0054): a finer word than its status, which tells a download that waits for its import from
 * one being imported, and a failed import tried again from one left failed.
 */
export type Stage =
  | 'sent'
  | 'client_queue'
  | 'downloading'
  | 'stalled'
  | 'paused'
  | 'import_waiting'
  | 'importing'
  | 'import_retrying'
  | 'import_unplanned'
  | 'import_failed'
  | 'imported'
  | 'unneeded'
  | 'failed'
  | 'missing'

/** The stage of a grab, from its status and where its import stands. */
export function stageOf(grab: Grab): Stage {
  const job = grab.importJob?.state
  switch (grab.status) {
    case 'sent':
      return 'sent'
    case 'queued':
      return 'client_queue'
    case 'downloading':
      return 'downloading'
    case 'stalled':
      return 'stalled'
    case 'paused':
      return 'paused'
    case 'completed':
    case 'import_failed':
      if (job === 'running') return 'importing'
      if (job === 'waiting') return 'import_waiting'
      if (job === 'retrying') return 'import_retrying'

      return grab.status === 'completed' ? 'import_unplanned' : 'import_failed'
    case 'imported':
      return 'imported'
    case 'unneeded':
      return 'unneeded'
    case 'failed':
      return 'failed'
    case 'missing':
      return 'missing'
  }
}

/** The groups the queue lists its grabs in, the closest to the library first; each is a segment of its bar. */
export const QUEUE_GROUPS = ['importing', 'import_waiting', 'import_failed', 'downloading', 'waiting', 'stalled'] as const
export type QueueGroup = (typeof QUEUE_GROUPS)[number] | 'ended'

/** The group of the queue a stage belongs to. */
export function groupOf(stage: Stage): QueueGroup {
  switch (stage) {
    case 'importing':
      return 'importing'
    case 'import_waiting':
    case 'import_retrying':
    case 'import_unplanned':
      return 'import_waiting'
    case 'import_failed':
      return 'import_failed'
    case 'downloading':
      return 'downloading'
    case 'sent':
    case 'client_queue':
      return 'waiting'
    case 'stalled':
    case 'paused':
      return 'stalled'
    default:
      return 'ended'
  }
}

/** The grabs in the groups of the queue, in its order; a grab keeps its place within its group. */
export function groupGrabs(grabs: readonly Grab[]): { group: QueueGroup; grabs: Grab[] }[] {
  const order: QueueGroup[] = [...QUEUE_GROUPS, 'ended']
  const byGroup = new Map<QueueGroup, Grab[]>()
  for (const grab of grabs) {
    const group = groupOf(stageOf(grab))
    byGroup.set(group, [...(byGroup.get(group) ?? []), grab])
  }

  return order.filter(group => byGroup.has(group)).map(group => ({ group, grabs: byGroup.get(group) ?? [] }))
}

/** How one of the four steps of a grab stands: client, download, import, library. */
export type StepState = 'todo' | 'done' | 'now' | 'wait' | 'run' | 'stuck' | 'bad'

/** The four steps of a grab, as its stage draws them. */
export function stepsOf(stage: Stage): readonly [StepState, StepState, StepState, StepState] {
  switch (stage) {
    case 'sent':
    case 'client_queue':
      return ['now', 'todo', 'todo', 'todo']
    case 'downloading':
      return ['done', 'now', 'todo', 'todo']
    case 'stalled':
    case 'paused':
      return ['done', 'stuck', 'todo', 'todo']
    case 'import_waiting':
      return ['done', 'done', 'wait', 'todo']
    case 'importing':
      return ['done', 'done', 'run', 'todo']
    case 'import_retrying':
    case 'import_unplanned':
      return ['done', 'done', 'stuck', 'todo']
    case 'import_failed':
      return ['done', 'done', 'bad', 'todo']
    case 'imported':
      return ['done', 'done', 'done', 'done']
    case 'unneeded':
      return ['done', 'done', 'done', 'todo']
    case 'failed':
      return ['done', 'bad', 'todo', 'todo']
    case 'missing':
      return ['bad', 'todo', 'todo', 'todo']
  }
}

/** How far a grab has come, for its bar: the import once it began, the download until then. */
export function progressOf(grab: Grab): { share: number; of: 'download' | 'import' } {
  const imported = grab.importProgress
  const stage = stageOf(grab)
  if (imported !== undefined && (stage === 'importing' || stage === 'import_failed')) {
    return { share: imported.bytes > 0 ? imported.bytesDone / imported.bytes : 0, of: 'import' }
  }

  return { share: grab.progress, of: 'download' }
}

/** How often the grabs are read again while one is being imported (ADR 0062). */
export const IMPORT_REFRESH = 2000

/** How often to read grabs again: closely while one is being imported. */
export function refreshOf(grabs: readonly Grab[] | undefined, otherwise: number): number {
  return grabs?.some(grab => grab.importJob?.state === 'running') ? Math.min(IMPORT_REFRESH, otherwise) : otherwise
}

/** From how long without a byte written a copy reads as stuck, in seconds. */
export const COPY_STUCK = 15

/** What an import is doing, for its words and its tint: a copy that writes nothing for a while is stuck. */
export function importStepOf(grab: Grab): 'preparing' | 'copying' | 'stuck' | 'flushing' | 'finishing' {
  const progress = grab.importProgress
  if (progress?.step === undefined) return 'preparing'

  return progress.step === 'copying' && (progress.idleSeconds ?? 0) >= COPY_STUCK ? 'stuck' : progress.step
}

/** How much of the file being placed is written, from 0 to 1; undefined when there is none, or a single one to place. */
export function fileShareOf(grab: Grab): number | undefined {
  const progress = grab.importProgress
  if (progress === undefined || progress.files < 2 || !progress.currentBytes) return undefined

  return (progress.currentBytesDone ?? 0) / progress.currentBytes
}

/** Under this many seconds apart, two moments are the same for whoever reads them: the clocks may differ that much. */
const SAME_MOMENT = 2

/**
 * How long ago a moment of the server was, seen at now (milliseconds of the browser), in seconds; never below 0,
 * since the clock of the browser may be behind the server's.
 */
export function secondsSince(value: string, now: number): number {
  return Math.max((now - Date.parse(value)) / 1000, 0)
}

/** How long until a moment of the server, seen at now, in seconds; 0 once it is past. */
export function secondsUntil(value: string, now: number): number {
  return Math.max((Date.parse(value) - now) / 1000, 0)
}

/** What a time of a grab counts (ADR 0086). */
export type GrabTimeKind = 'wait' | 'download' | 'import_wait' | 'import' | 'download_import' | 'stopped' | 'total'

/** How long a part of a grab took, in seconds, or how long it has lasted so far. */
export interface GrabTime {
  kind: GrabTimeKind
  seconds: number
  running: boolean
}

/** From how long the wait for an import is worth saying, in seconds. */
const IMPORT_WAIT = 60

/**
 * The times of a grab, in their order, seen at now: the wait since it was asked for, its download, its import, and the
 * whole once it is over. A part whose ends are not known is left out; a download and an import that cannot be told
 * apart are one.
 */
export function timesOf(grab: Grab, now: number): GrabTime[] {
  const times: GrabTime[] = []
  const at = (value: string | undefined) => (value === undefined ? undefined : Date.parse(value))
  const add = (kind: GrabTimeKind, from: number | undefined, to: number | undefined, running = false) => {
    if (from === undefined || to === undefined || (to < from && !running)) return
    times.push({ kind, seconds: Math.max((to - from) / 1000, 0), running })
  }
  const stage = stageOf(grab)
  const [asked, taken, downloaded, importing, since] = [grab.requestedAt, grab.grabbedAt, grab.downloadedAt, grab.importStartedAt, grab.statusSince].map(at)
  const over = stage === 'imported' || stage === 'unneeded'

  add('wait', asked, taken)
  if (stage === 'failed' || stage === 'missing') {
    add('stopped', taken, since)

    return times
  }
  if (groupOf(stage) === 'downloading' || groupOf(stage) === 'waiting' || groupOf(stage) === 'stalled') {
    add('download', taken, now, true)
  } else if (downloaded !== undefined) {
    add('download', taken, downloaded)
  } else if (stage === 'imported') {
    add('download_import', taken, since)
  }

  // An import begun before the grab came back to its status was the one before.
  const begun = importing !== undefined && (over || stage === 'import_failed' || since === undefined || importing >= since) ? importing : undefined
  if (downloaded !== undefined && begun !== undefined && begun - downloaded >= IMPORT_WAIT * 1000) add('import_wait', downloaded, begun)
  if (stage === 'import_waiting') add('import_wait', since, now, true)
  if (stage === 'importing') add('import', begun, now, true)
  if (stage === 'import_failed') add('import', begun, since)
  if (stage === 'imported' && (begun !== undefined || downloaded !== undefined) && !times.some(time => time.kind === 'download_import')) {
    add('import', begun ?? downloaded, since)
  }
  if (over && times.length > 1) add('total', asked ?? taken, since)

  return times
}

/** A span as people read it, or nothing when it is too short to say. */
export function spanText(seconds: number): string | undefined {
  return seconds < SAME_MOMENT ? undefined : formatDuration(seconds)
}
