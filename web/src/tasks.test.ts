import { describe, expect, it } from 'vitest'

import { TASK_PILL_KEPT, changedParts, copyShare, deletionRemaining, deletionShare, filterJournal, pacePerSecond, pillKeptFor, renameStepMs, showsPill } from './tasks'

describe('changedParts', () => {
  it('marks the words that change, whole', () => {
    expect(changedParts('Films/Alpha 1080p.mkv', 'Films/Alpha 720p.mkv')).toEqual({
      before: 'Films/Alpha ',
      removed: '1080p',
      added: '720p',
      after: '.mkv',
    })
  })

  it('marks everything when nothing is shared but the extension', () => {
    expect(changedParts('Matrix_legacy/matrix.1999.mkv', 'The Matrix (1999)/The Matrix (1999).mkv')).toEqual({
      before: '',
      removed: 'Matrix_legacy/matrix.1999',
      added: 'The Matrix (1999)/The Matrix (1999)',
      after: '.mkv',
    })
  })

  it('marks nothing between two equal names', () => {
    expect(changedParts('a/b.mkv', 'a/b.mkv')).toEqual({ before: 'a/b.mkv', removed: '', added: '', after: '' })
  })
})

describe('the pace of a task', () => {
  it('counts per second over the step, by the times of the server', () => {
    const run = { startedAt: '2026-12-16T20:00:00Z', stepStartedAt: '2026-12-16T20:00:10Z', durationMs: 30000 }
    expect(renameStepMs(run)).toBe(20000)
    expect(pacePerSecond(50, renameStepMs(run))).toBe(2.5)
    expect(pacePerSecond(0, 20000)).toBeUndefined()
  })

  it('says how long a removal still needs, while it runs', () => {
    expect(deletionRemaining({ status: 'running', done: 10, total: 40, durationMs: 5000 })).toBe(15)
    expect(deletionRemaining({ status: 'done', done: 40, total: 40, durationMs: 20000 })).toBeUndefined()
    expect(deletionShare({ status: 'running', done: 10, total: 40 })).toBe(0.25)
    expect(deletionShare({ status: 'stopped', done: 10, total: 40 })).toBe(1)
  })

  it('says how far the copy of a file to the trash has come', () => {
    expect(copyShare({ written: 350, size: 1400, flushing: false })).toBe(0.25)
    expect(copyShare({ written: 1400, size: 1400, flushing: true })).toBe(1)
    expect(copyShare({ written: 350, size: 0, flushing: false })).toBeUndefined()
  })
})

describe('the journal and the pills', () => {
  const entries = [
    { key: 'a', ok: true },
    { key: 'b', ok: false },
  ]

  it('keeps the entries a filter asks for', () => {
    expect(filterJournal(entries, 'all')).toHaveLength(2)
    expect(filterJournal(entries, 'failed').map(entry => entry.key)).toEqual(['b'])
  })

  it('shows a task while it runs, then until put away when it was seen running', () => {
    const none = { rename: 0, scan: 0, deletion: 0 }
    const watched = { open: null, watched: { ...none, rename: 3 }, dismissed: none }
    expect(showsPill(watched, 'rename', { id: 4, status: 'running' })).toBe(true)
    expect(showsPill(watched, 'rename', { id: 3, status: 'done' })).toBe(true)
    expect(showsPill(watched, 'scan', { id: 1, status: 'done' })).toBe(false)
    expect(showsPill({ ...watched, dismissed: { ...none, rename: 3 } }, 'rename', { id: 3, status: 'done' })).toBe(false)
  })

  it('lets the pill of a task that ended well go by itself, and keeps a failure', () => {
    expect(pillKeptFor('done')).toBe(TASK_PILL_KEPT)
    expect(pillKeptFor('stopped')).toBe(TASK_PILL_KEPT)
    expect(pillKeptFor('failed')).toBeUndefined()
    expect(pillKeptFor('running')).toBeUndefined()
  })
})
