import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import {
  type Webhook,
  type WebhookDraft,
  type WebhookTest,
  addWebhook,
  listWebhooks,
  removeWebhook,
  replaceWebhook,
  testWebhook,
} from '../api/client'
import { t } from '../i18n'
import { type WebhookForm, WEBHOOK_EVENTS, webhookDraftOf, webhookFormOf, webhookToggled } from '../webhooks'
import { problemText } from './problem'

/** The query key of the webhooks. */
export const WEBHOOKS = ['webhooks'] as const

/** What the editor is open on: a new webhook, an existing one, or nothing. */
type Editing = { webhook: Webhook | null } | null

/** The outcome of the last test, as a sentence. */
function testText(name: string, test: WebhookTest): string {
  if (test.ok) return `${name} : ${t('settings.webhooks.test.ok')}`

  return `${name} : ${t('settings.webhooks.test.failed')}${test.detail === undefined ? '' : ` (${test.detail})`}`
}

/** The events a webhook delivers, as a line; an empty list is every event. */
function eventsText(webhook: Webhook): string {
  if (webhook.events.length === 0) return t('settings.webhooks.events.all')

  return webhook.events.map(kind => t(`event.${kind}`)).join(', ')
}

export function WebhooksSection() {
  const queryClient = useQueryClient()
  const webhooks = useQuery({ queryKey: WEBHOOKS, queryFn: listWebhooks })
  const [editing, setEditing] = useState<Editing>(null)
  // The webhook whose removal is being confirmed, if any.
  const [removing, setRemoving] = useState<Webhook | null>(null)
  const [tested, setTested] = useState('')
  const refresh = () => queryClient.invalidateQueries({ queryKey: WEBHOOKS })
  const remove = useMutation({
    mutationFn: removeWebhook,
    onSuccess: () => {
      setRemoving(null)
      setTested('')

      return refresh()
    },
  })
  const toggle = useMutation({
    mutationFn: (webhook: Webhook) => replaceWebhook({ webhookId: webhook.id, draft: webhookToggled(webhook) }),
    onSuccess: refresh,
  })
  const test = useMutation({
    mutationFn: (webhook: Webhook) => testWebhook(webhook.id),
    onMutate: () => setTested(''),
    onSuccess: (outcome, webhook) => setTested(testText(webhook.name, outcome)),
  })
  const failure = webhooks.error ?? remove.error ?? toggle.error ?? test.error

  return (
    <section aria-labelledby="webhooks-title">
      <h2 id="webhooks-title">{t('settings.webhooks.title')}</h2>
      <p className="meta">{t('settings.webhooks.hint')}</p>
      <p className="meta">{t('settings.webhooks.mediahub')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {webhooks.data?.length === 0 && <p className="empty">{t('settings.webhooks.none')}</p>}
      {webhooks.data !== undefined && webhooks.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.webhooks.events')}</th>
                <th scope="col">{t('settings.indexers.state')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.profiles.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {webhooks.data.map(webhook => (
                <tr key={webhook.id}>
                  <th scope="row">
                    {webhook.name}
                    <br />
                    <span className="meta path">{webhook.url}</span>
                  </th>
                  <td>{eventsText(webhook)}</td>
                  <td>
                    {t(webhook.enabled ? 'settings.indexers.enabled' : 'settings.indexers.disabled')}
                    {webhook.lastError !== undefined && (
                      <>
                        <br />
                        <span className="meta error">
                          {t('settings.webhooks.lastError')} {webhook.lastError}
                        </span>
                      </>
                    )}
                  </td>
                  <td className="narrow">
                    <span className="actions">
                      <button
                        type="button"
                        className="quiet"
                        disabled={test.isPending}
                        aria-label={`${t('settings.indexers.test')} : ${webhook.name}`}
                        onClick={() => test.mutate(webhook)}
                      >
                        {t('settings.indexers.test')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        disabled={toggle.isPending}
                        aria-label={`${t(webhook.enabled ? 'settings.webhooks.disable' : 'settings.webhooks.enable')} : ${webhook.name}`}
                        onClick={() => toggle.mutate(webhook)}
                      >
                        {t(webhook.enabled ? 'settings.webhooks.disable' : 'settings.webhooks.enable')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.profiles.edit')} : ${webhook.name}`}
                        onClick={() => setEditing({ webhook })}
                      >
                        {t('settings.profiles.edit')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.folders.remove')} : ${webhook.name}`}
                        onClick={() => setRemoving(webhook)}
                      >
                        {t('settings.folders.remove')}
                      </button>
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p role="status">{test.isPending ? t('settings.indexers.testing') : tested}</p>
      {removing !== null && (
        <section className="summary" aria-labelledby="webhook-remove-title">
          <h3 id="webhook-remove-title">{t('settings.webhooks.remove.title').replace('{name}', removing.name)}</h3>
          <p className="meta">{t('settings.webhooks.remove.hint')}</p>
          <div className="toolbar">
            <button type="button" className="danger" disabled={remove.isPending} onClick={() => remove.mutate(removing.id)}>
              {remove.isPending ? t('media.remove.pending') : t('settings.webhooks.remove.confirm')}
            </button>
            <button type="button" className="quiet" disabled={remove.isPending} onClick={() => setRemoving(null)}>
              {t('settings.profiles.cancel')}
            </button>
          </div>
        </section>
      )}
      {editing === null ? (
        <p>
          <button type="button" onClick={() => setEditing({ webhook: null })}>
            {t('settings.webhooks.add')}
          </button>
        </p>
      ) : (
        <WebhookEditor key={editing.webhook?.id ?? 'new'} webhook={editing.webhook} onClose={() => setEditing(null)} />
      )}
    </section>
  )
}

function WebhookEditor({ webhook, onClose }: { webhook: Webhook | null; onClose: () => void }) {
  const [form, setForm] = useState<WebhookForm>(() => webhookFormOf(webhook))
  const id = useId()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (draft: WebhookDraft) =>
      webhook === null ? addWebhook(draft) : replaceWebhook({ webhookId: webhook.id, draft }),
    onSuccess: () => {
      onClose()

      return queryClient.invalidateQueries({ queryKey: WEBHOOKS })
    },
  })
  const change = (patch: Partial<WebhookForm>) => setForm({ ...form, ...patch })
  const hasSecret = webhook?.hasSecret === true
  // A new webhook is signed from its first delivery: its secret is not optional.
  const needsSecret = webhook === null && form.secret === ''

  function tick(kind: (typeof WEBHOOK_EVENTS)[number], on: boolean) {
    change({ events: on ? [...form.events, kind] : form.events.filter(other => other !== kind) })
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate(webhookDraftOf(form))
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.webhooks.editing')}>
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
          required={webhook === null}
          maxLength={200}
          autoComplete="new-password"
          placeholder={hasSecret ? t('settings.indexers.key.kept') : ''}
          aria-describedby={`${id}-secret-hint`}
          value={form.secret}
          onChange={event => change({ secret: event.target.value })}
        />
        <p id={`${id}-secret-hint`} className="meta">
          {t(hasSecret ? 'settings.webhooks.secret.kept' : 'settings.webhooks.secret.hint')}
        </p>
      </div>
      <fieldset>
        <legend>{t('settings.webhooks.events')}</legend>
        <p className="meta">{t('settings.webhooks.events.hint')}</p>
        <span className="checks">
          {WEBHOOK_EVENTS.map(kind => (
            <label key={kind}>
              <input type="checkbox" checked={form.events.includes(kind)} onChange={event => tick(kind, event.target.checked)} />
              {t(`event.${kind}`)}
            </label>
          ))}
        </span>
      </fieldset>
      <span className="checks">
        <label>
          <input type="checkbox" checked={form.enabled} onChange={event => change({ enabled: event.target.checked })} />
          {t('settings.webhooks.enabled')}
        </label>
      </span>
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ''}
      </p>
      <div className="actions">
        <button
          type="submit"
          disabled={form.name.trim() === '' || form.url.trim() === '' || needsSecret || form.events.length === 0 || save.isPending}
        >
          {t('settings.profiles.save')}
        </button>
        <button type="button" className="quiet" onClick={onClose}>
          {t('settings.profiles.cancel')}
        </button>
      </div>
    </form>
  )
}
