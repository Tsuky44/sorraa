import { describe, expect, it } from 'vitest'

import type { Grab } from './api/client'
import { groupGrabs, progressOf, secondsSince, secondsUntil, spanText, stageOf, stepsOf } from './grabStage'

function grab(id: number, status: Grab['status'], more: Partial<Grab> = {}): Grab {
  return {
    id,
    mediaId: 1,
    versionId: 1,
    indexerId: 1,
    indexer: 'Tracker',
    downloadClientId: 1,
    downloadClient: 'qBit',
    releaseName: `Release.${id}`,
    protocol: 'torrent',
    size: 1000,
    downloadId: 'hash',
    status,
    grabbedAt: '2026-11-27T01:04:00Z',
    progress: 0,
    sizeLeft: 1000,
    speed: 0,
    ...more,
  }
}

describe('stageOf', () => {
  it('tells a download waiting for its import from one being imported', () => {
    expect(stageOf(grab(1, 'completed', { importJob: { state: 'waiting', attempts: 0 } }))).toBe('import_waiting')
    expect(stageOf(grab(1, 'completed', { importJob: { state: 'running', attempts: 0 } }))).toBe('importing')
    expect(stageOf(grab(1, 'completed', { importJob: { state: 'retrying', attempts: 2 } }))).toBe('import_retrying')
    expect(stageOf(grab(1, 'completed'))).toBe('import_unplanned')
  })

  it('tells a failed import tried again from one left failed', () => {
    expect(stageOf(grab(1, 'import_failed'))).toBe('import_failed')
    expect(stageOf(grab(1, 'import_failed', { importJob: { state: 'running', attempts: 0 } }))).toBe('importing')
  })

  it('names what the client does with the others', () => {
    expect(stageOf(grab(1, 'sent'))).toBe('sent')
    expect(stageOf(grab(1, 'queued'))).toBe('client_queue')
    expect(stageOf(grab(1, 'stalled'))).toBe('stalled')
    expect(stageOf(grab(1, 'missing'))).toBe('missing')
  })
})

describe('groupGrabs', () => {
  it('lists the groups closest to the library first, each grab keeping its place in its group', () => {
    const grabs = [
      grab(9, 'stalled'),
      grab(8, 'downloading'),
      grab(7, 'completed', { importJob: { state: 'waiting', attempts: 0 } }),
      grab(6, 'queued'),
      grab(5, 'paused'),
      grab(4, 'import_failed'),
      grab(3, 'completed', { importJob: { state: 'running', attempts: 0 } }),
      grab(2, 'sent'),
    ]

    expect(groupGrabs(grabs).map(({ group, grabs }) => [group, grabs.map(item => item.id)])).toEqual([
      ['importing', [3]],
      ['import_waiting', [7]],
      ['import_failed', [4]],
      ['downloading', [8]],
      ['waiting', [6, 2]],
      ['stalled', [9, 5]],
    ])
  })
})

describe('stepsOf', () => {
  it('draws the four steps, client, download, import and library', () => {
    expect(stepsOf('client_queue')).toEqual(['now', 'todo', 'todo', 'todo'])
    expect(stepsOf('stalled')).toEqual(['done', 'stuck', 'todo', 'todo'])
    expect(stepsOf('import_waiting')).toEqual(['done', 'done', 'wait', 'todo'])
    expect(stepsOf('import_failed')).toEqual(['done', 'done', 'bad', 'todo'])
    expect(stepsOf('imported')).toEqual(['done', 'done', 'done', 'done'])
  })
})

describe('progressOf', () => {
  it('follows the import once it runs, the download until then', () => {
    const importProgress = { files: 4, filesDone: 1, bytes: 400, bytesDone: 100 }
    expect(progressOf(grab(1, 'completed', { progress: 1, importProgress, importJob: { state: 'running', attempts: 0 } }))).toEqual({ share: 0.25, of: 'import' })
    expect(progressOf(grab(1, 'downloading', { progress: 0.4 }))).toEqual({ share: 0.4, of: 'download' })
  })
})

describe('times', () => {
  const now = Date.parse('2026-11-27T12:10:00Z')

  it('never says a moment of the server is in the future, whatever the clocks', () => {
    expect(secondsSince('2026-11-27T12:09:52Z', now)).toBe(8)
    expect(secondsSince('2026-11-27T12:10:44Z', now)).toBe(0)
    expect(secondsUntil('2026-11-27T12:10:30Z', now)).toBe(30)
    expect(secondsUntil('2026-11-27T12:09:00Z', now)).toBe(0)
  })

  it('says nothing of a span too short to read', () => {
    expect(spanText(1)).toBeUndefined()
    expect(spanText(8)).toBe('8 s')
    expect(spanText(78)).toBe('1 min')
  })
})
