import { useSyncExternalStore } from 'react'

import type { LibraryRenameRun, LibraryTidyDeletionRun, TrashCopy } from './api/client'

/** The long work that runs on the server and is followed in its window (ADR 0075). */
export type TaskKind = 'rename' | 'scan' | 'deletion'

export const TASK_KINDS = ['rename', 'scan', 'deletion'] as const satisfies readonly TaskKind[]

/** The rename run started last, wherever it was started (ADR 0073). */
export const RENAME_RUN = ['library', 'rename-run'] as const
/** The tidy scan started last (ADR 0051). */
export const TIDY_SCAN = ['library', 'tidy-scan'] as const
/** The removal of tidy findings started last (ADR 0075). */
export const TIDY_DELETION = ['library', 'tidy-deletion'] as const
/** How often a task that runs is read again, in milliseconds. */
export const TASK_REFRESH = 1000

/** Reads a task again every second while it runs, and not at all once it ended. */
export function refreshWhileRunning(query: { state: { data?: { status: string } | null } }): number | false {
  return query.state.data?.status === 'running' ? TASK_REFRESH : false
}

/**
 * What changed between two names: the part they share before, the part of
 * each that differs, and the part they share after. Shared parts are cut at a
 * separator, so that a word is never half kept.
 */
export function changedParts(from: string, to: string): { before: string; removed: string; added: string; after: string } {
  let start = 0
  while (start < from.length && start < to.length && from[start] === to[start]) start++
  let end = 0
  while (end < from.length - start && end < to.length - start && from[from.length - 1 - end] === to[to.length - 1 - end]) end++
  // Back to the last separator, forward to the next: whole words only.
  if (start < from.length || start < to.length) {
    while (start > 0 && !SEPARATOR.test(from[start - 1] ?? '')) start--
  }
  if (end < from.length - start || end < to.length - start) {
    while (end > 0 && !SEPARATOR.test(from[from.length - end] ?? '')) end--
  }

  return {
    before: from.slice(0, start),
    removed: from.slice(start, from.length - end),
    added: to.slice(start, to.length - end),
    after: from.slice(from.length - end),
  }
}

const SEPARATOR = /[\s/\\.\-_()[\]]/

/** The pace of a task: how many it goes through a second, at the pace it kept since the step began. */
export function pacePerSecond(done: number, stepMs: number): number | undefined {
  if (done === 0 || !(stepMs > 0)) return undefined

  return done / (stepMs / 1000)
}

/** How long the rename step of a run has run, in milliseconds, by the times of the server. */
export function renameStepMs(run: Pick<LibraryRenameRun, 'startedAt' | 'stepStartedAt' | 'durationMs'>): number {
  return run.durationMs - (Date.parse(run.stepStartedAt) - Date.parse(run.startedAt))
}

/** How far a removal run has come, from 0 to 1. */
export function deletionShare(run: Pick<LibraryTidyDeletionRun, 'status' | 'done' | 'total'>): number {
  if (run.status !== 'running') return 1
  if (run.total === 0) return 0

  return Math.min(run.done / run.total, 1)
}

/** How many seconds a removal run still needs at the pace it kept; undefined once over or before its first item. */
export function deletionRemaining(run: Pick<LibraryTidyDeletionRun, 'status' | 'done' | 'total' | 'durationMs'>): number | undefined {
  if (run.status !== 'running' || run.done === 0 || run.done >= run.total || !(run.durationMs > 0)) return undefined

  return ((run.durationMs / run.done) * (run.total - run.done)) / 1000
}

/** How far the copy of a file to the trash has come, from 0 to 1; undefined when its size is not known. */
export function copyShare(copy: Pick<TrashCopy, 'written' | 'size' | 'flushing'>): number | undefined {
  if (copy.flushing) return 1
  if (!(copy.size > 0)) return undefined

  return Math.min(copy.written / copy.size, 1)
}

/** Which entries of a journal are shown. */
export type JournalFilter = 'all' | 'ok' | 'failed'

/** The entries a filter keeps. */
export function filterJournal<T extends { ok: boolean }>(entries: readonly T[], filter: JournalFilter): T[] {
  if (filter === 'all') return [...entries]

  return entries.filter(entry => entry.ok === (filter === 'ok'))
}

/**
 * What the screen keeps of the tasks: the window open, if any, the runs seen
 * running here, whose end is shown until put away, and those put away.
 */
export interface TaskState {
  open: TaskKind | null
  watched: Readonly<Record<TaskKind, number>>
  dismissed: Readonly<Record<TaskKind, number>>
}

const NONE: Readonly<Record<TaskKind, number>> = { rename: 0, scan: 0, deletion: 0 }

let state: TaskState = { open: null, watched: NONE, dismissed: NONE }
const listeners = new Set<() => void>()

function change(next: TaskState) {
  state = next
  for (const listener of listeners) listener()
}

/** Opens the window of a task. */
export function openTask(kind: TaskKind) {
  if (state.open !== kind) change({ ...state, open: kind })
}

/** Puts the window away: the task goes on, in its pill. */
export function closeTask() {
  if (state.open !== null) change({ ...state, open: null })
}

/** Notes a run seen running, whose end is then shown until put away. */
export function watchTask(kind: TaskKind, id: number) {
  if (state.watched[kind] !== id) change({ ...state, watched: { ...state.watched, [kind]: id } })
}

/** Puts away the pill of a run that ended. */
export function dismissTask(kind: TaskKind, id: number) {
  change({ ...state, open: state.open === kind ? null : state.open, dismissed: { ...state.dismissed, [kind]: id } })
}

/** How long the pill of a run that ended well stays before it goes by itself. */
export const TASK_PILL_KEPT = 8000

/**
 * How long the pill of a run that ended is kept before it goes by itself: a
 * run done or stopped says so for a few seconds; one that failed stays until
 * put away, so that its failure is read.
 */
export function pillKeptFor(status: string): number | undefined {
  return status === 'done' || status === 'stopped' ? TASK_PILL_KEPT : undefined
}

/** Whether the pill of a run is shown: while it runs, then once over until put away, when it was seen running. */
export function showsPill(tasks: TaskState, kind: TaskKind, run: { id: number; status: string }): boolean {
  if (run.status === 'running') return true

  return tasks.watched[kind] === run.id && tasks.dismissed[kind] !== run.id
}

function subscribe(listener: () => void) {
  listeners.add(listener)

  return () => listeners.delete(listener)
}

/** What the screen keeps of the tasks, read again as it changes. */
export function useTasks(): TaskState {
  return useSyncExternalStore(subscribe, () => state)
}
