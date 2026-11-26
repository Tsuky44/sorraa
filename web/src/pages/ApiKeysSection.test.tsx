import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'

import type { ApiKey } from '../api/client'
import { t } from '../i18n'
import { API_ACCESS, API_KEYS, ApiKeysSection, MadeKey, RevokeConfirm } from './ApiKeysSection'

const mediahub: ApiKey = { id: 1, name: 'MediaHub', prefix: 'srr_hSHxOZII', createdAt: '2026-11-26T18:52:00Z' }

/** What a screen shows, once the keys and the access rule are known. */
function render(node: ReactNode, keys: ApiKey[] = [], required = false): string {
  const client = new QueryClient()
  client.setQueryData(API_KEYS, keys)
  client.setQueryData(API_ACCESS, required)

  return renderToStaticMarkup(<QueryClientProvider client={client}>{node}</QueryClientProvider>)
}

/** The checkbox of the access rule, as markup. */
function ruleBox(markup: string): string {
  const box = /<input[^>]*type="checkbox"[^>]*>/.exec(markup)?.[0]
  if (box === undefined) throw new Error('no checkbox')

  return box
}

describe('ApiKeysSection', () => {
  it('cannot require a key before one exists, and says so', () => {
    const markup = render(<ApiKeysSection />)

    expect(markup).toContain(t('settings.apikeys.none'))
    expect(ruleBox(markup)).toContain('disabled')
    expect(markup).toContain(t('settings.apikeys.required.nokey'))
  })

  it('lists a key by its beginning only, with a button to make another and no form open', () => {
    const markup = render(<ApiKeysSection />, [mediahub])

    expect(markup).toContain('srr_hSHxOZII…')
    expect(markup).toContain(t('settings.apikeys.make'))
    expect(markup).not.toContain('<form')
    expect(markup).toContain(`aria-label="${t('settings.apikeys.revoke')} : MediaHub"`)
    expect(ruleBox(markup)).not.toContain('disabled')
    expect(markup).not.toContain(t('settings.apikeys.required.nokey'))
  })

  it('shows the rule as it stands', () => {
    expect(ruleBox(render(<ApiKeysSection />, [mediahub], true))).toContain('checked')
  })
})

describe('MadeKey', () => {
  it('shows the whole key once, read-only, with a button to copy it and one to put it away', () => {
    const markup = render(<MadeKey name="MediaHub" apiKey="srr_secret" onDone={() => undefined} />)

    expect(markup).toContain(t('settings.apikeys.made.title').replace('{name}', 'MediaHub'))
    expect(markup).toMatch(/<input[^>]*readonly=""[^>]*value="srr_secret"/i)
    expect(markup).toContain(t('settings.apikeys.copy'))
    expect(markup).toContain(t('settings.apikeys.done'))
  })
})

describe('RevokeConfirm', () => {
  const confirm = (liftsRule: boolean) =>
    render(<RevokeConfirm apiKey={mediahub} liftsRule={liftsRule} pending={false} onConfirm={() => undefined} onCancel={() => undefined} />)

  it('asks before revoking, with a way back', () => {
    const markup = confirm(false)

    expect(markup).toContain(t('settings.apikeys.revoke.title').replace('{name}', 'MediaHub'))
    expect(markup).toContain('class="danger"')
    expect(markup).toContain(t('settings.profiles.cancel'))
    expect(markup).not.toContain(t('settings.apikeys.revoke.last'))
  })

  it('warns that the last key takes the rule along', () => {
    expect(confirm(true)).toContain(t('settings.apikeys.revoke.last'))
  })
})
