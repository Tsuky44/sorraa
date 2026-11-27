import { describe, expect, it } from 'vitest'

import type { ImportSettings, PathMapping } from './api/client'
import { IMPORT_MODES, importDraftOf, importFormOf, importFormValid, mappedExample, mappingDraftOf, mappingFormComplete, mappingFormOf } from './imports'

const naming = { movieFile: '{title}', seriesFolder: '{title}', seasonFolder: 'Season {season}', episodeFile: '{title} {code}' }

const settings: ImportSettings = {
  mode: 'move',
  naming,
  seedMinRatio: 1.5,
  seedMinHours: 72,
  minFreeGB: 20,
  examples: { movie: '', episode: '', multiEpisode: '' },
}

describe('IMPORT_MODES', () => {
  it('offers the hard link first, then the copy, then the move', () => {
    expect(IMPORT_MODES).toEqual(['hardlink', 'copy', 'move'])
  })
})

describe('importFormOf', () => {
  it('opens on the settings, the numbers as typed', () => {
    expect(importFormOf(settings)).toEqual({ mode: 'move', seedRatio: '1.5', seedHours: '72', minFree: '20' })
  })

  it('reads a number the server leaves out as 0', () => {
    expect(importFormOf({ mode: 'copy', naming, examples: { movie: '', episode: '', multiEpisode: '' } })).toEqual({ mode: 'copy', seedRatio: '0', seedHours: '0', minFree: '0' })
  })
})

describe('importDraftOf', () => {
  it('sends the numbers with the names as they are', () => {
    expect(importDraftOf({ mode: 'hardlink', seedRatio: '2', seedHours: '24', minFree: '50' }, naming)).toEqual({
      mode: 'hardlink',
      naming,
      seedMinRatio: 2,
      seedMinHours: 24,
      minFreeGB: 50,
    })
  })

  it('reads an empty field as 0', () => {
    expect(importDraftOf({ mode: 'move', seedRatio: '', seedHours: ' ', minFree: '' }, naming)).toMatchObject({ seedMinRatio: 0, seedMinHours: 0, minFreeGB: 0 })
  })
})

describe('importFormValid', () => {
  const form = { mode: 'move', seedRatio: '1', seedHours: '72', minFree: '0' } as const

  it('takes numbers in their bounds', () => {
    expect(importFormValid(form)).toBe(true)
    expect(importFormValid({ ...form, seedRatio: '0.8', seedHours: '', minFree: '' })).toBe(true)
  })

  it('refuses what the server would refuse', () => {
    expect(importFormValid({ ...form, seedRatio: '-1' })).toBe(false)
    expect(importFormValid({ ...form, seedRatio: '1001' })).toBe(false)
    expect(importFormValid({ ...form, seedHours: '1.5' })).toBe(false)
    expect(importFormValid({ ...form, seedHours: '8761' })).toBe(false)
    expect(importFormValid({ ...form, minFree: 'abc' })).toBe(false)
  })
})

describe('mappingFormOf', () => {
  const mapping: PathMapping = { id: 3, downloadClientId: 2, remotePath: '/data', localPath: '/downloads', remoteShareId: 5 }

  it('opens a new mapping on the first client and the disk of sorraa', () => {
    expect(mappingFormOf(null, 7)).toEqual({ clientId: 7, shareId: 0, remotePath: '', localPath: '' })
  })

  it('opens a mapping on what it says', () => {
    expect(mappingFormOf(mapping, 7)).toEqual({ clientId: 2, shareId: 5, remotePath: '/data', localPath: '/downloads' })
  })
})

describe('mappingDraftOf', () => {
  it('trims the folders and names the share only when there is one', () => {
    expect(mappingDraftOf({ clientId: 2, shareId: 0, remotePath: ' /data ', localPath: '/downloads ' })).toEqual({
      downloadClientId: 2,
      remotePath: '/data',
      localPath: '/downloads',
    })
    expect(mappingDraftOf({ clientId: 2, shareId: 5, remotePath: '/data', localPath: '/files' })).toEqual({
      downloadClientId: 2,
      remotePath: '/data',
      localPath: '/files',
      remoteShareId: 5,
    })
  })
})

describe('mappingFormComplete', () => {
  it('wants a client and both folders', () => {
    expect(mappingFormComplete({ clientId: 2, shareId: 0, remotePath: '/data', localPath: '/downloads' })).toBe(true)
    expect(mappingFormComplete({ clientId: undefined, shareId: 0, remotePath: '/data', localPath: '/downloads' })).toBe(false)
    expect(mappingFormComplete({ clientId: 2, shareId: 0, remotePath: ' ', localPath: '/downloads' })).toBe(false)
  })
})

describe('mappedExample', () => {
  it('shows one file as the client names it and as sorraa finds it', () => {
    expect(mappedExample('/data/', '/downloads', 'Dune (2021).mkv')).toEqual({ remote: '/data/Dune (2021).mkv', local: '/downloads/Dune (2021).mkv' })
  })

  it('follows the separator of each side', () => {
    expect(mappedExample('/downloads', 'D:\\Downloads\\', 'Dune (2021).mkv')).toEqual({ remote: '/downloads/Dune (2021).mkv', local: 'D:\\Downloads\\Dune (2021).mkv' })
  })

  it('shows nothing until both folders are typed', () => {
    expect(mappedExample('/data', ' ', 'Dune (2021).mkv')).toBeUndefined()
  })
})
