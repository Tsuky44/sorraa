import { describe, expect, it } from 'vitest'

import type { HealthIssue } from './api/client'
import { connectionTone, issueOf } from './connections'

const failing: HealthIssue = {
  code: 'indexer_failing',
  severity: 'error',
  subjectKind: 'indexer',
  subjectId: 3,
  subjectName: 'Usenet',
  since: '2026-11-26T18:52:00Z',
}
const paused: HealthIssue = { ...failing, code: 'indexer_paused', severity: 'info' }

describe('issueOf', () => {
  it('finds what the health check says of one indexer or client, and of nothing else', () => {
    const clientIssue: HealthIssue = { ...failing, code: 'download_client_unreachable', subjectKind: 'download_client' }
    const issues = [clientIssue, failing]

    expect(issueOf(issues, 'indexer', 3)).toBe(failing)
    expect(issueOf(issues, 'download_client', 3)).toBe(clientIssue)
    expect(issueOf(issues, 'indexer', 4)).toBeUndefined()
    expect(issueOf(undefined, 'indexer', 3)).toBeUndefined()
  })
})

describe('connectionTone', () => {
  it('says a disabled connection is disabled, whatever else is known', () => {
    expect(connectionTone({ watched: true, enabled: false, issue: failing, outcome: { ok: false, text: '' } })).toBe('disabled')
  })

  it('says a limit is a pause, not a failure', () => {
    expect(connectionTone({ watched: true, enabled: true, limitedUntil: '2026-11-26T20:15:00Z', outcome: { ok: false, text: '' } })).toBe('limited')
    expect(connectionTone({ watched: true, enabled: true, issue: paused })).toBe('limited')
  })

  it('trusts the last test made here over the health check', () => {
    expect(connectionTone({ watched: true, enabled: true, issue: failing, outcome: { ok: true, text: '' } })).toBe('ok')
    expect(connectionTone({ watched: true, enabled: true, outcome: { ok: false, text: '' } })).toBe('failing')
  })

  it('reads the health check when nothing was tested', () => {
    expect(connectionTone({ watched: true, enabled: true, issue: failing })).toBe('failing')
    expect(connectionTone({ watched: true, enabled: true })).toBe('ok')
  })

  it('claims nothing of what the health check does not watch until it is tested', () => {
    expect(connectionTone({ watched: false, enabled: true })).toBe('unchecked')
    expect(connectionTone({ watched: false, enabled: true, outcome: { ok: true, text: '' } })).toBe('ok')
  })
})
