import { describe, expect, it } from 'vitest'

import type { DownloadClient } from './api/client'
import { fill } from './decision'
import { clientDraftOf, clientFormOf, clientTestText } from './downloadClients'
import { t } from './i18n'

const client: DownloadClient = {
  id: 1,
  name: 'qBit',
  kind: 'qbittorrent',
  protocol: 'torrent',
  url: 'http://localhost:8080',
  username: 'admin',
  hasPassword: true,
  enabled: true,
  priority: 2,
  movieCategory: 'films',
  seriesCategory: 'sorraa-series',
}

describe('clientFormOf', () => {
  it('starts a new client enabled, used first, with the default categories left to the server', () => {
    expect(clientFormOf(null)).toMatchObject({ kind: 'qbittorrent', enabled: true, priority: '1', movieCategory: '', password: '' })
  })

  it('opens a client on its settings, without a password to show', () => {
    expect(clientFormOf(client)).toMatchObject({ name: 'qBit', username: 'admin', password: '', priority: '2', movieCategory: 'films' })
  })
})

describe('clientDraftOf', () => {
  it('sends no password when none was typed, so that the client keeps its own', () => {
    const draft = clientDraftOf({ ...clientFormOf(client), name: ' qBittorrent ' })

    expect(draft).toEqual({
      name: 'qBittorrent',
      kind: 'qbittorrent',
      url: 'http://localhost:8080',
      username: 'admin',
      enabled: true,
      priority: 2,
      movieCategory: 'films',
      seriesCategory: 'sorraa-series',
    })
  })

  it('sends the password as typed, spaces included', () => {
    expect(clientDraftOf({ ...clientFormOf(client), password: ' p w ' }).password).toBe(' p w ')
  })

  it('sends an empty password to remove the one there is', () => {
    expect(clientDraftOf({ ...clientFormOf(client), removePassword: true }).password).toBe('')
  })

  it('falls back on the first priority for a number left empty', () => {
    expect(clientDraftOf({ ...clientFormOf(null), priority: '' }).priority).toBe(1)
  })
})

describe('clientTestText', () => {
  it('says the version of a client that lets sorraa in, and why one does not', () => {
    expect(clientTestText({ ok: true, version: 'v5.0.2' })).toBe(fill(t('settings.clients.test.ok'), { version: 'v5.0.2' }))
    expect(clientTestText({ ok: false, failure: 'unauthorized' })).toBe(t('client.failure.unauthorized'))
  })
})
