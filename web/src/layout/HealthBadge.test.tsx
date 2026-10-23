import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'

import type { HealthIssue, SystemHealth } from '../api/client'
import { SYSTEM_HEALTH } from '../visibility'
import { HealthBadge } from './HealthBadge'

const issue = (severity: HealthIssue['severity'], code: HealthIssue['code'] = 'indexer_failing'): HealthIssue => ({
  code,
  severity,
  since: '2026-10-09T10:00:00Z',
})

/** The badge as the menu shows it, once the health is known. */
function badge(health: SystemHealth): string {
  const client = new QueryClient()
  client.setQueryData(SYSTEM_HEALTH, health)

  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <HealthBadge />
    </QueryClientProvider>,
  )
}

describe('HealthBadge', () => {
  it('is absent while all is well', () => {
    expect(badge({ status: 'healthy', issues: [] })).toBe('')
  })

  it('is absent when the only news is information', () => {
    expect(badge({ status: 'healthy', issues: [issue('info', 'files_orphaned')] })).toBe('')
  })

  it('counts what is to be looked at, amber for a warning', () => {
    const markup = badge({ status: 'degraded', issues: [issue('warning'), issue('warning', 'no_indexer_enabled'), issue('info', 'files_orphaned')] })

    expect(markup).toContain('data-tone="warning"')
    expect(markup).toContain('>2<')
  })

  it('is red as soon as one problem is an error, and says so to those who do not see colours', () => {
    const markup = badge({ status: 'degraded', issues: [issue('warning'), issue('error')] })

    expect(markup).toContain('data-tone="error"')
    expect(markup).toMatch(/role="img"/)
    expect(markup).toMatch(/aria-label="[^"]+"/)
  })
})
