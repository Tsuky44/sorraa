import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useEffect, useId, useRef, useState } from 'react'

import {
  type Notification,
  type NotificationDraft,
  type NotificationField,
  type NotificationProvider,
  type NotificationTest,
  addNotification,
  listNotificationProviders,
  listNotifications,
  removeNotification,
  replaceNotification,
  testNotification,
  testNotificationDraft,
} from '../api/client'
import { lookup, t } from '../i18n'
import {
  EVENT_GROUPS,
  type NotificationForm,
  fieldShown,
  isRecommended,
  missingFields,
  notificationDraftOf,
  notificationFormOf,
  notificationToggled,
  orderedEvents,
  servicesOf,
} from '../notifications'
import { problemText } from './problem'
import { WebhooksSection } from './WebhooksSection'

/** The query keys of the notifications and of the services they speak to. */
export const NOTIFICATIONS = ['notifications'] as const
const PROVIDERS = ['notification-providers'] as const

const CATEGORIES = ['chat', 'push', 'email', 'machine'] as const satisfies readonly NotificationProvider['category'][]

/** What the editor is open on: a service for a new connection, or a connection to change. */
type Editing = { provider: NotificationProvider; notification: Notification | null } | null

/** Settings → Notifications and webhooks: the webhook of MediaHub, then the connections to the services. */
export function NotificationsSection() {
  return (
    <>
      <WebhooksSection />
      <ConnectionsSection />
    </>
  )
}

/** How a field is called in the form: the name the service gives it, or the shared one. */
function fieldLabel(provider: string, key: string): string {
  return lookup(`notifications.field.${provider}.${key}`) ?? lookup(`notifications.field.${key}`) ?? key
}

/** How a value of a choice is called. */
function choiceLabel(key: string, value: string): string {
  return lookup(`notifications.choice.${key}.${value}`) ?? value
}

/** The outcome of a test, as a sentence. */
function testText(name: string, test: NotificationTest): string {
  if (test.ok) return `${name} : ${t('notifications.test.ok')}`

  return `${name} : ${t('notifications.test.failed')}${test.detail === undefined ? '' : ` (${test.detail})`}`
}

/** The events a connection is given, as a line; none chosen is every one. */
function eventsText(notification: Notification): string {
  if (notification.events.length === 0) return t('notifications.events.all')

  return orderedEvents(notification.events)
    .map(kind => t(`event.${kind}`))
    .join(', ')
}

function ConnectionsSection() {
  const queryClient = useQueryClient()
  const providers = useQuery({ queryKey: PROVIDERS, queryFn: listNotificationProviders, staleTime: Infinity })
  const notifications = useQuery({ queryKey: NOTIFICATIONS, queryFn: listNotifications })
  const [picking, setPicking] = useState(false)
  const [editing, setEditing] = useState<Editing>(null)
  const [removing, setRemoving] = useState<Notification | null>(null)
  const [tested, setTested] = useState('')
  const refresh = () => queryClient.invalidateQueries({ queryKey: NOTIFICATIONS })
  const remove = useMutation({
    mutationFn: removeNotification,
    onSuccess: () => {
      setRemoving(null)
      setTested('')

      return refresh()
    },
  })
  const toggle = useMutation({
    mutationFn: (notification: Notification) =>
      replaceNotification({ notificationId: notification.id, draft: notificationToggled(notification) }),
    onSuccess: refresh,
  })
  const test = useMutation({
    mutationFn: (notification: Notification) => testNotification(notification.id),
    onMutate: () => setTested(''),
    onSuccess: (outcome, notification) => setTested(testText(notification.name, outcome)),
  })
  const failure = providers.error ?? notifications.error ?? remove.error ?? toggle.error ?? test.error
  const providerOf = (notification: Notification) => providers.data?.find(provider => provider.provider === notification.provider)

  return (
    <section aria-labelledby="notifications-title" className="connections">
      <div className="toolbar section-head">
        <div className="grow">
          <h2 id="notifications-title">{t('notifications.title')}</h2>
          <p className="meta">{t('notifications.hint')}</p>
        </div>
        <button type="button" disabled={providers.data === undefined} onClick={() => setPicking(true)}>
          {t('notifications.add')}
        </button>
      </div>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {notifications.data?.length === 0 && <p className="empty">{t('notifications.none')}</p>}
      {notifications.data !== undefined && notifications.data.length > 0 && (
        <div className="table-wrap">
          <table className="connections-table">
            <thead>
              <tr>
                <th scope="col">{t('notifications.name')}</th>
                <th scope="col">{t('notifications.service')}</th>
                <th scope="col">{t('notifications.events')}</th>
                <th scope="col">{t('notifications.state')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('notifications.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {notifications.data.map(notification => {
                const provider = providerOf(notification)

                return (
                  <tr key={notification.id}>
                    <th scope="row">
                      {notification.name}
                      {notification.provider === 'webhook' && notification.settings.url !== undefined && (
                        <>
                          <br />
                          <span className="meta path">{notification.settings.url}</span>
                        </>
                      )}
                    </th>
                    <td>{provider?.name ?? notification.provider}</td>
                    <td>{eventsText(notification)}</td>
                    <td>
                      {!notification.enabled ? (
                        <span className="status">{t('notifications.enabled.off')}</span>
                      ) : notification.lastError === undefined ? (
                        <span className="status" data-health="healthy">
                          {t('notifications.enabled.on')}
                        </span>
                      ) : (
                        <span className="status" data-severity="error">
                          {t('notifications.failing')}
                        </span>
                      )}
                      {notification.lastError !== undefined && (
                        <>
                          <br />
                          <span className="meta error-text">
                            {t('notifications.lastError')} {notification.lastError}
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
                          aria-label={`${t('notifications.test.list')} : ${notification.name}`}
                          onClick={() => test.mutate(notification)}
                        >
                          {t('notifications.test.list')}
                        </button>
                        <button
                          type="button"
                          className="quiet"
                          disabled={toggle.isPending}
                          aria-label={`${t(notification.enabled ? 'notifications.disable' : 'notifications.enable')} : ${notification.name}`}
                          onClick={() => toggle.mutate(notification)}
                        >
                          {t(notification.enabled ? 'notifications.disable' : 'notifications.enable')}
                        </button>
                        <button
                          type="button"
                          className="quiet"
                          disabled={provider === undefined}
                          aria-label={`${t('notifications.edit')} : ${notification.name}`}
                          onClick={() => provider !== undefined && setEditing({ provider, notification })}
                        >
                          {t('notifications.edit')}
                        </button>
                        <button
                          type="button"
                          className="quiet"
                          aria-label={`${t('notifications.remove')} : ${notification.name}`}
                          onClick={() => setRemoving(notification)}
                        >
                          {t('notifications.remove')}
                        </button>
                      </span>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      <p role="status">{test.isPending ? t('notifications.testing') : tested}</p>
      {removing !== null && (
        <section className="summary" aria-labelledby="notification-remove-title">
          <h3 id="notification-remove-title">{t('notifications.remove.title').replace('{name}', removing.name)}</h3>
          <p className="meta">{t('notifications.remove.hint')}</p>
          <div className="toolbar">
            <button type="button" className="danger" disabled={remove.isPending} onClick={() => remove.mutate(removing.id)}>
              {t('notifications.remove.confirm')}
            </button>
            <button type="button" className="quiet" disabled={remove.isPending} onClick={() => setRemoving(null)}>
              {t('notifications.cancel')}
            </button>
          </div>
        </section>
      )}
      {picking && providers.data !== undefined && (
        <ProviderPicker
          providers={providers.data}
          onPick={provider => setEditing({ provider, notification: null })}
          onClose={() => setPicking(false)}
        />
      )}
      {editing !== null && (
        <NotificationEditor
          key={editing.notification?.id ?? `new-${editing.provider.provider}`}
          provider={editing.provider}
          notification={editing.notification}
          onChange={() => {
            setEditing(null)
            setPicking(true)
          }}
          onClose={() => setEditing(null)}
        />
      )}
    </section>
  )
}

/** The window that lists the services, by family, for a new connection. */
function ProviderPicker({
  providers,
  onPick,
  onClose,
}: {
  providers: readonly NotificationProvider[]
  onPick: (provider: NotificationProvider) => void
  onClose: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const searchId = useId()
  const [query, setQuery] = useState('')

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  const groups = CATEGORIES.map(category => ({ category, services: servicesOf(providers, category, query) })).filter(
    group => group.services.length > 0,
  )

  return (
    <dialog ref={dialog} className="search-dialog picker-dialog" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <div>
          <h2 id={titleId}>{t('notifications.pick.title')}</h2>
          <p className="meta">{t('notifications.pick.hint')}</p>
        </div>
        <div className="actions">
          <label htmlFor={searchId} className="visually-hidden">
            {t('notifications.pick.search')}
          </label>
          <input
            id={searchId}
            type="search"
            autoComplete="off"
            placeholder={t('notifications.pick.search')}
            value={query}
            onChange={event => setQuery(event.target.value)}
          />
          <button type="button" className="quiet" onClick={() => dialog.current?.close()}>
            {t('notifications.pick.close')}
          </button>
        </div>
      </header>
      <div className="dialog-body">
        {groups.length === 0 && <p className="empty">{t('notifications.pick.none')}</p>}
        {groups.map(group => (
          <section key={group.category} className="provider-group" aria-label={t(`notifications.category.${group.category}`)}>
            <h3 className="group-label">{t(`notifications.category.${group.category}`)}</h3>
            <div className="providers">
              {group.services.map(provider => (
                <button
                  key={provider.provider}
                  type="button"
                  className="provider-tile"
                  data-recommended={isRecommended(provider) ? 'true' : undefined}
                  onClick={() => {
                    onPick(provider)
                    dialog.current?.close()
                  }}
                >
                  <span className="provider-name">
                    {provider.name}
                    {isRecommended(provider) && <span className="tag">{t('notifications.recommended')}</span>}
                  </span>
                  <span className="meta">{lookup(`notifications.provider.${provider.provider}`) ?? ''}</span>
                </button>
              ))}
            </div>
          </section>
        ))}
        <p className="meta picker-later">{t('notifications.pick.later')}</p>
      </div>
    </dialog>
  )
}

function NotificationEditor({
  provider,
  notification,
  onChange,
  onClose,
}: {
  provider: NotificationProvider
  notification: Notification | null
  onChange: () => void
  onClose: () => void
}) {
  const [form, setForm] = useState<NotificationForm>(() => notificationFormOf(provider, notification))
  const [tested, setTested] = useState('')
  const id = useId()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (draft: NotificationDraft) =>
      notification === null ? addNotification(draft) : replaceNotification({ notificationId: notification.id, draft }),
    onSuccess: () => {
      onClose()

      return queryClient.invalidateQueries({ queryKey: NOTIFICATIONS })
    },
  })
  const test = useMutation({
    mutationFn: (draft: NotificationDraft) =>
      testNotificationDraft(notification === null ? { draft } : { draft, notificationId: notification.id }),
    onMutate: () => setTested(''),
    onSuccess: outcome => setTested(testText(form.name.trim() === '' ? provider.name : form.name.trim(), outcome)),
  })
  const change = (patch: Partial<NotificationForm>) => setForm({ ...form, ...patch })
  const missing = missingFields(provider, form, notification)
  const events = EVENT_GROUPS.map(group => ({ ...group, events: group.events.filter(kind => provider.events.includes(kind)) })).filter(
    group => group.events.length > 0,
  )
  const title =
    notification === null
      ? t('notifications.editing.new').replace('{service}', provider.name)
      : t('notifications.editing.edit').replace('{name}', notification.name).replace('{service}', provider.name)
  const blocked = form.name.trim() === '' || missing.length > 0

  function tick(kind: (typeof provider.events)[number], on: boolean) {
    change({ events: on ? [...form.events, kind] : form.events.filter(other => other !== kind) })
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate(notificationDraftOf(provider, form))
  }

  return (
    <form className="editor" onSubmit={submit} aria-labelledby={`${id}-title`}>
      <div className="toolbar">
        <h3 id={`${id}-title`} className="grow">
          {title}
        </h3>
        {notification === null && (
          <button type="button" className="ghost" onClick={onChange}>
            {t('notifications.change')}
          </button>
        )}
      </div>
      {provider.provider === 'webhook' && <p className="meta">{t('notifications.webhook.body')}</p>}
      <div className="field">
        <label htmlFor={`${id}-name`}>{t('notifications.name')}</label>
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
      {provider.fields
        .filter(field => fieldShown(provider, field, form))
        .map(field => (
          <FieldInput key={field.key} provider={provider} field={field} form={form} notification={notification} change={change} />
        ))}
      <fieldset>
        <legend>{t('notifications.events')}</legend>
        {events.map(group => (
          <div key={group.label} className="event-group">
            <h4 className="group-label">{t(group.label)}</h4>
            <span className="checks">
              {group.events.map(kind => (
                <label key={kind}>
                  <input type="checkbox" checked={form.events.includes(kind)} onChange={event => tick(kind, event.target.checked)} />
                  {t(`event.${kind}`)}
                </label>
              ))}
            </span>
          </div>
        ))}
        <p className="meta">{t(provider.wholeHistory ? 'notifications.events.machine' : 'notifications.events.person')}</p>
      </fieldset>
      <span className="checks">
        <label>
          <input type="checkbox" checked={form.enabled} onChange={event => change({ enabled: event.target.checked })} />
          {t('notifications.enabled')}
        </label>
      </span>
      {missing.length > 0 && (
        <p className="meta">
          {t('notifications.missing')} {missing.map(key => fieldLabel(provider.provider, key)).join(', ')}
        </p>
      )}
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : test.isError ? problemText(test.error) : ''}
      </p>
      <p role="status" className={test.data?.ok === false ? 'error-text' : 'meta'}>
        {test.isPending ? t('notifications.testing') : tested}
      </p>
      <div className="actions">
        <button type="submit" disabled={blocked || save.isPending}>
          {t('notifications.save')}
        </button>
        <button
          type="button"
          className="quiet"
          disabled={blocked || test.isPending}
          onClick={() => test.mutate(notificationDraftOf(provider, form))}
        >
          {test.isPending ? t('notifications.testing') : t('notifications.test')}
        </button>
        <button type="button" className="quiet" onClick={onClose}>
          {t('notifications.cancel')}
        </button>
        <span className="meta">{t('notifications.test.hint')}</span>
      </div>
    </form>
  )
}

/** One field of a service, drawn from what its schema says of it. */
function FieldInput({
  provider,
  field,
  form,
  notification,
  change,
}: {
  provider: NotificationProvider
  field: NotificationField
  form: NotificationForm
  notification: Notification | null
  change: (patch: Partial<NotificationForm>) => void
}) {
  const id = useId()
  const label = fieldLabel(provider.provider, field.key)
  const hint = lookup(`notifications.hint.${provider.provider}.${field.key}`)
  const held = notification?.secrets.includes(field.key) === true
  const hintId = hint === undefined && !held ? undefined : `${id}-hint`
  const setting = form.settings[field.key] ?? ''
  const setSetting = (value: string) => change({ settings: { ...form.settings, [field.key]: value } })

  if (field.kind === 'boolean') {
    return (
      <span className="checks">
        <label>
          <input type="checkbox" checked={setting === 'true'} onChange={event => setSetting(event.target.checked ? 'true' : 'false')} />
          {label}
        </label>
      </span>
    )
  }

  const optional = !field.required && field.default === undefined && field.kind !== 'choice'
  let control
  if (field.secret) {
    const cleared = form.cleared.includes(field.key)
    const common = {
      id,
      maxLength: field.maxLength,
      spellCheck: false,
      autoComplete: 'new-password',
      placeholder: held ? t('notifications.secret.kept') : '',
      disabled: cleared,
      'aria-describedby': hintId,
      value: form.secrets[field.key] ?? '',
    }
    const setSecret = (value: string) => change({ secrets: { ...form.secrets, [field.key]: value } })
    control = (
      <>
        {field.multiline ? (
          <textarea {...common} rows={3} onChange={event => setSecret(event.target.value)} />
        ) : (
          <input {...common} type="password" onChange={event => setSecret(event.target.value)} />
        )}
        {held && !field.required && (
          <span className="checks">
            <label>
              <input
                type="checkbox"
                checked={cleared}
                onChange={event =>
                  change({ cleared: event.target.checked ? [...form.cleared, field.key] : form.cleared.filter(key => key !== field.key) })
                }
              />
              {t('notifications.secret.clear')}
            </label>
          </span>
        )}
      </>
    )
  } else if (field.kind === 'choice') {
    control = (
      <select id={id} aria-describedby={hintId} value={setting} onChange={event => setSetting(event.target.value)}>
        {(field.choices ?? []).map(choice => (
          <option key={choice} value={choice}>
            {choiceLabel(field.key, choice)}
          </option>
        ))}
      </select>
    )
  } else if (field.multiline) {
    control = (
      <textarea
        id={id}
        rows={3}
        maxLength={field.maxLength}
        spellCheck={false}
        aria-describedby={hintId}
        value={setting}
        onChange={event => setSetting(event.target.value)}
      />
    )
  } else {
    control = (
      <input
        id={id}
        type={field.kind === 'number' ? 'number' : field.kind === 'url' ? 'url' : 'text'}
        min={field.min}
        max={field.max}
        maxLength={field.kind === 'number' ? undefined : field.maxLength}
        spellCheck={false}
        autoComplete="off"
        aria-describedby={hintId}
        value={setting}
        onChange={event => setSetting(event.target.value)}
      />
    )
  }

  return (
    <div className="field">
      <label htmlFor={id}>
        {label}
        {optional && <span className="meta"> {t('notifications.optional')}</span>}
      </label>
      {control}
      {hintId !== undefined && (
        <p id={hintId} className="meta">
          {[hint, held ? t('notifications.secret.keptHint') : undefined].filter(part => part !== undefined).join(' ')}
        </p>
      )}
    </div>
  )
}
