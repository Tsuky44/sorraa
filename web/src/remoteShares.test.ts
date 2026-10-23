import { describe, expect, it } from 'vitest'

import type { RemoteShare } from './api/client'
import { shareDraftOf, shareFormComplete, shareFormOf } from './remoteShares'

const share: RemoteShare = {
  id: 1,
  name: 'Seedbox',
  protocol: 'sftp',
  host: 'box.example.net',
  port: 2222,
  username: 'me',
  hasPassword: true,
  share: '',
  hostKey: 'SHA256:abc',
}

describe('shareFormOf', () => {
  it('starts a new share on SFTP, with the default port left to the server', () => {
    expect(shareFormOf(null)).toMatchObject({ protocol: 'sftp', port: '', password: '', removePassword: false })
  })

  it('opens a share on its settings, without a password to show', () => {
    expect(shareFormOf(share)).toMatchObject({ name: 'Seedbox', host: 'box.example.net', port: '2222', username: 'me', password: '' })
  })

  it('leaves the port empty when it is the default one', () => {
    expect(shareFormOf({ ...share, port: 22 }).port).toBe('')
  })
})

describe('shareDraftOf', () => {
  it('trims what was typed and sends the port as a number', () => {
    const form = { ...shareFormOf(share), name: ' Box ', host: ' box.example.net ', port: '2200' }
    expect(shareDraftOf(form)).toMatchObject({ name: 'Box', host: 'box.example.net', port: 2200 })
  })

  it('sends no password unless one was typed, or its removal asked', () => {
    expect(shareDraftOf(shareFormOf(share))).not.toHaveProperty('password')
    expect(shareDraftOf({ ...shareFormOf(share), password: 'hunter2' }).password).toBe('hunter2')
    expect(shareDraftOf({ ...shareFormOf(share), removePassword: true }).password).toBe('')
  })

  it('keeps the share name for SMB only', () => {
    expect(shareDraftOf({ ...shareFormOf(null), protocol: 'smb', share: ' media ' }).share).toBe('media')
    expect(shareDraftOf({ ...shareFormOf(null), protocol: 'sftp', share: 'media' }).share).toBe('')
  })
})

describe('shareFormComplete', () => {
  it('needs a name and a host, and a share name for SMB', () => {
    const form = { ...shareFormOf(null), name: 'NAS', host: 'nas' }
    expect(shareFormComplete(form)).toBe(true)
    expect(shareFormComplete({ ...form, protocol: 'smb' })).toBe(false)
    expect(shareFormComplete({ ...form, protocol: 'smb', share: 'media' })).toBe(true)
    expect(shareFormComplete({ ...form, host: ' ' })).toBe(false)
  })
})
