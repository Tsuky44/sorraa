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

/** A span as people read it, or nothing when it is too short to say. */
export function spanText(seconds: number): string | undefined {
  return seconds < SAME_MOMENT ? undefined : formatDuration(seconds)
}
