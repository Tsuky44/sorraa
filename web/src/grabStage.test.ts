import { describe, expect, it } from 'vitest'

import type { Grab } from './api/client'
import { fileShareOf, groupGrabs, importStepOf, progressOf, refreshOf, secondsSince, secondsUntil, spanText, stageOf, stepsOf, timesOf } from './grabStage'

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

describe('timesOf', () => {
  const now = Date.parse('2026-11-27T03:00:00Z')
  // Asked for at 0:04, taken at 1:04, downloaded at 1:34, imported from 1:40 to 1:42.
  const moments = {
    requestedAt: '2026-11-27T00:04:00Z',
    downloadedAt: '2026-11-27T01:34:00Z',
    importStartedAt: '2026-11-27T01:40:00Z',
    statusSince: '2026-11-27T01:42:00Z',
  }
  const read = (it: Grab) => timesOf(it, now).map(({ kind, seconds, running }) => `${kind} ${seconds / 60}${running ? '…' : ''}`)

  it('says each part of an imported grab, and the whole', () => {
    expect(read(grab(1, 'imported', moments))).toEqual(['wait 60', 'download 30', 'import_wait 6', 'import 2', 'total 98'])
    expect(read(grab(1, 'imported', { ...moments, requestedAt: undefined, importStartedAt: undefined }))).toEqual(['download 30', 'import 8', 'total 38'])
  })

  it('does not tell apart what was not kept', () => {
    expect(read(grab(1, 'imported', { statusSince: moments.statusSince }))).toEqual(['download_import 38'])
    expect(read(grab(1, 'imported'))).toEqual([])
  })

  it('counts on while a grab is under way', () => {
    expect(read(grab(1, 'downloading', { requestedAt: moments.requestedAt }))).toEqual(['wait 60', 'download 116…'])
    const completed = { downloadedAt: moments.downloadedAt, statusSince: moments.downloadedAt }
    expect(read(grab(1, 'completed', { ...completed, importJob: { state: 'waiting', attempts: 0 } }))).toEqual(['download 30', 'import_wait 86…'])
    expect(
      read(grab(1, 'completed', { ...completed, importStartedAt: moments.importStartedAt, importJob: { state: 'running', attempts: 0 } })),
    ).toEqual(['download 30', 'import_wait 6', 'import 80…'])
  })

  it('leaves out the import before the one asked for again', () => {
    const again = { ...moments, statusSince: '2026-11-27T02:00:00Z', importJob: { state: 'running', attempts: 0 } } as const

    expect(read(grab(1, 'completed', again))).toEqual(['wait 60', 'download 30'])
  })

  it('says when a failed grab stopped, and what one with nothing better took', () => {
    expect(read(grab(1, 'failed', { statusSince: '2026-11-27T02:04:00Z' }))).toEqual(['stopped 60'])
    expect(read(grab(1, 'unneeded', { downloadedAt: moments.downloadedAt, statusSince: moments.downloadedAt }))).toEqual(['download 30'])
  })
})

describe('an import under way', () => {
  const importing = (more: Partial<NonNullable<Grab['importProgress']>> = {}) =>
    grab(1, 'completed', {
      importJob: { state: 'running', attempts: 0 },
      importProgress: { files: 10, filesDone: 3, bytes: 1000, bytesDone: 370, step: 'copying', speed: 24, idleSeconds: 0, currentBytes: 200, currentBytesDone: 120, ...more },
    })

  it('counts what is written of the file under way', () => {
    expect(progressOf(importing())).toEqual({ share: 0.37, of: 'import' })
    expect(fileShareOf(importing())).toBe(0.6)
  })

  it('says nothing of the file of a film, which is the whole', () => {
    expect(fileShareOf(importing({ files: 1, filesDone: 0 }))).toBeUndefined()
    expect(fileShareOf(importing({ currentBytes: undefined, currentBytesDone: undefined }))).toBeUndefined()
  })

  it('tells a copy that writes nothing from one that does, but not a file being put on disk', () => {
    expect(importStepOf(importing())).toBe('copying')
    expect(importStepOf(importing({ idleSeconds: 45 }))).toBe('stuck')
    expect(importStepOf(importing({ step: 'flushing', idleSeconds: 45 }))).toBe('flushing')
    expect(importStepOf(grab(1, 'completed', { importJob: { state: 'running', attempts: 0 } }))).toBe('preparing')
  })

  it('has the grabs read again closely', () => {
    expect(refreshOf([grab(2, 'stalled'), importing()], 30000)).toBe(2000)
    expect(refreshOf([grab(2, 'stalled')], 30000)).toBe(30000)
    expect(refreshOf(undefined, 5000)).toBe(5000)
  })
})
