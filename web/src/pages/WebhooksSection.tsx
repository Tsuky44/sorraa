import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'

import {
  type Webhook,
  type WebhookDraft,
  type WebhookTest,
  addWebhook,
  listWebhooks,
  removeWebhook,
  replaceWebhook,
  testWebhook,
  testWebhookSettings,
} from '../api/client'
import type { TestOutcome } from '../connections'
import { fill } from '../decision'
import { t } from '../i18n'
import { deliveryTone, orderedEvents } from '../notifications'
import { type WebhookForm, WEBHOOK_EVENTS, webhookComplete, webhookDraftOf, webhookFormOf, webhookToggled } from '../webhooks'
import { EditorDialog, EnabledSwitch, RowActions, RowNote, SectionHead, TonePill, useRowTests } from './ConnectionParts'
import { EventChoice } from './EventChoice'
import { problemText } from './problem'

/** The query key of the webhooks. */
export const WEBHOOKS = ['webhooks'] as const

/** What is open over the list: the settings of a webhook, a new one or not. */
type Open = { webhook: Webhook | null } | null

/** The outcome of a test, written to follow the words that announce it on a row. */
function outcomeOf(test: WebhookTest): TestOutcome {
  if (test.ok) return { ok: true, text: t('settings.webhooks.test.ok') }

  return { ok: false, text: `${t('settings.webhooks.test.failed')}${test.detail === undefined ? '' : ` (${test.detail})`}` }
}

/** The events a webhook delivers, as a line; an empty list is every event. */
function eventsText(webhook: Webhook): string {
  if (webhook.events.length === 0) return t('settings.webhooks.events.all')

  return orderedEvents(webhook.events)
    .map(kind => t(`event.${kind}`))
    .join(', ')
}

/** Settings → Notifications and webhooks, first block: the signed webhooks MediaHub follows the history by. */
export function WebhooksSection() {
  const queryClient = useQueryClient()
  const webhooks = useQuery({ queryKey: WEBHOOKS, queryFn: listWebhooks })
  const [open, setOpen] = useState<Open>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: WEBHOOKS })
  const tests = useRowTests(async (webhook: Webhook) => outcomeOf(await testWebhook(webhook.id)))
  const toggle = useMutation({
    mutationFn: (webhook: Webhook) => replaceWebhook({ webhookId: webhook.id, draft: webhookToggled(webhook) }),
    onSuccess: refresh,
  })
  const failure = webhooks.error ?? toggle.error ?? tests.error

  return (
    <section aria-labelledby="webhooks-title">
      <SectionHead
        id="webhooks-title"
        title={t('settings.webhooks.title')}
        hint={t('settings.webhooks.hint')}
        add={t('settings.webhooks.add')}
        onAdd={() => setOpen({ webhook: null })}
      />
      <details className="connection-help">
        <summary>{t('settings.webhooks.help')}</summary>
        <p>{t('settings.webhooks.mediahub')}</p>
        <p>{t('settings.webhooks.delivery')}</p>
      </details>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {webhooks.data?.length === 0 && <p className="empty">{t('settings.webhooks.none')}</p>}
      {webhooks.data !== undefined && webhooks.data.length > 0 && (
        <div className="table-wrap">
          <table className="connections">
            <thead>
              <tr>
                <th scope="col" className="narrow">
                  {t('connection.enabled')}
                </th>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.indexers.state')}</th>
                <th scope="col">{t('settings.webhooks.events')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('connection.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {webhooks.data.map(webhook => {
                const outcome = tests.outcomes[webhook.id]
                const events = eventsText(webhook)
                const problem =
                  webhook.enabled && webhook.lastError !== undefined ? `${t('settings.webhooks.lastError')} ${webhook.lastError}` : undefined

                return (
                  <tr key={webhook.id} data-off={!webhook.enabled}>
                    <td className="narrow">
                      <EnabledSwitch
                        checked={webhook.enabled}
                        label={`${t('settings.webhooks.enabled')} : ${webhook.name}`}
                        disabled={toggle.isPending && toggle.variables?.id === webhook.id}
                        onChange={() => toggle.mutate(webhook)}
                      />
                    </td>
                    <th scope="row">
                      <span className="row-name">{webhook.name}</span>
                      <RowNote outcome={outcome} problem={problem} where={webhook.url} />
                    </th>
                    <td>
                      <TonePill tone={deliveryTone({ enabled: webhook.enabled, lastError: webhook.lastError, outcome })} />
                    </td>
                    <td>
                      <span className="row-events" title={events}>
                        {events}
                      </span>
                    </td>
                    <td className="narrow">
                      <RowActions
                        name={webhook.name}
                        testing={tests.testing(webhook)}
                        onTest={() => tests.test(webhook)}
                        onEdit={() => setOpen({ webhook })}
                      />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      {open !== null && <WebhookEditor key={open.webhook?.id ?? 'new'} webhook={open.webhook} onClose={() => setOpen(null)} />}
    </section>
  )
}

function WebhookEditor({ webhook, onClose }: { webhook: Webhook | null; onClose: () => void }) {
  const [form, setForm] = useState<WebhookForm>(() => webhookFormOf(webhook))
  const [outcome, setOutcome] = useState<TestOutcome>()
  const id = useId()
  const queryClient = useQueryClient()
  const done = () => {
    onClose()

    return queryClient.invalidateQueries({ queryKey: WEBHOOKS })
  }
  const save = useMutation({
    mutationFn: (draft: WebhookDraft) => (webhook === null ? addWebhook(draft) : replaceWebhook({ webhookId: webhook.id, draft })),
    onSuccess: done,
  })
  const remove = useMutation({ mutationFn: removeWebhook, onSuccess: done })
  const test = useMutation({
    mutationFn: (draft: WebhookDraft) => testWebhookSettings({ webhookId: webhook?.id, draft }),
    onMutate: () => setOutcome(undefined),
    onSuccess: result => setOutcome(outcomeOf(result)),
  })
  const change = (patch: Partial<WebhookForm>) => setForm({ ...form, ...patch })
  const hasSecret = webhook?.hasSecret === true

  return (
    <EditorDialog
      title={webhook === null ? t('settings.webhooks.new') : fill(t('settings.webhooks.edit'), { name: webhook.name })}
      kind={t('settings.webhooks.kind')}
      draft={form}
      complete={webhookComplete(form, webhook)}
      saving={save.isPending}
      saveError={save.error}
      test={{ run: () => test.mutate(webhookDraftOf(form)), pending: test.isPending, outcome, error: test.error }}
      removal={
        webhook === null
          ? undefined
          : {
              question: fill(t('settings.webhooks.remove.question'), { name: webhook.name }),
              run: () => remove.mutate(webhook.id),
              pending: remove.isPending,
              error: remove.error,
            }
      }
      onSave={() => save.mutate(webhookDraftOf(form))}
      onClose={onClose}
    >
      <div className="field">
        <label htmlFor={`${id}-name`}>{t('settings.profiles.name')}</label>
        <input
          id={`${id}-name`}
          type="text"
          required
          maxLength={100}
          autoComplete="off"
          value={form.name}
          onChange={event => change({ name: event.target.value })}
        />
      </div>
      <div className="field">
        <label htmlFor={`${id}-url`}>{t('settings.indexers.url')}</label>
        <input
          id={`${id}-url`}
          type="url"
          required
          maxLength={500}
          spellCheck={false}
          autoComplete="off"
          placeholder="http://mediahub:3000/api/webhooks/sorraa"
          aria-describedby={`${id}-url-hint`}
          value={form.url}
          onChange={event => change({ url: event.target.value })}
        />
        <p id={`${id}-url-hint`} className="meta">
          {t('settings.webhooks.url.hint')}
        </p>
      </div>
      <div className="field">
        <label htmlFor={`${id}-secret`}>{t('settings.webhooks.secret')}</label>
        <input
          id={`${id}-secret`}
          type="password"
          required={!hasSecret}
          maxLength={200}
          autoComplete="new-password"
          placeholder={hasSecret ? t('notifications.secret.kept') : ''}
          aria-describedby={`${id}-secret-hint`}
          value={form.secret}
          onChange={event => change({ secret: event.target.value })}
        />
        <p id={`${id}-secret-hint`} className="meta">
          {t(hasSecret ? 'settings.webhooks.secret.kept' : 'settings.webhooks.secret.hint')}
        </p>
      </div>
      <EventChoice
        offered={WEBHOOK_EVENTS}
        ticked={form.events}
        hint={t('settings.webhooks.events.hint')}
        onChange={events => change({ events })}
      />
      <span className="checks">
        <label>
          <input type="checkbox" checked={form.enabled} onChange={event => change({ enabled: event.target.checked })} />
          {t('settings.webhooks.enabled')}
        </label>
      </span>
    </EditorDialog>
  )
}
