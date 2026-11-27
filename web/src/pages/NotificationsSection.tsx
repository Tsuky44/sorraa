import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Fragment, useId, useRef, useState } from 'react'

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
import type { TestOutcome } from '../connections'
import { fill } from '../decision'
import { lookup, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { useModal } from '../layout/modal'
import {
  EVENT_TONES,
  LEGEND,
  type NotificationForm,
  deliveryTone,
  eventKey,
  fieldShown,
  isRecommended,
  missingFields,
  notificationDraftOf,
  notificationFormOf,
  notificationToggled,
  orderedEvents,
  servicesOf,
} from '../notifications'
import { EditorDialog, EnabledSwitch, RowActions, RowNote, SectionHead, TonePill, useRowTests } from './ConnectionParts'
import { EventChoice, EventDot } from './EventChoice'
import { NotificationPreview } from './NotificationPreview'
import { problemText } from './problem'
import { WebhooksSection } from './WebhooksSection'

/** The query keys of the notifications and of the services they speak to. */
export const NOTIFICATIONS = ['notifications'] as const
const PROVIDERS = ['notification-providers'] as const

const CATEGORIES = ['chat', 'push', 'email', 'machine'] as const satisfies readonly NotificationProvider['category'][]

/** What is open over the list: the choice of a service, or the settings of a connection. */
type Open = { step: 'pick' } | { step: 'edit'; provider: NotificationProvider; notification: Notification | null } | null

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

/** The outcome of a test, written to follow the words that announce it on a row. */
function outcomeOf(test: NotificationTest): TestOutcome {
  if (test.ok) return { ok: true, text: t('notifications.test.ok') }

  return { ok: false, text: `${t('notifications.test.failed')}${test.detail === undefined ? '' : ` (${test.detail})`}` }
}

/** The events a connection is given, as a line; none chosen is every one. */
function eventsText(notification: Notification, person: boolean): string {
  if (notification.events.length === 0) return t('notifications.events.all')

  return orderedEvents(notification.events)
    .map(kind => t(eventKey(kind, person)))
    .join(', ')
}

/** The events a connection is given, each after the colour of its messages for a person. */
function EventsCell({ notification, person }: { notification: Notification; person: boolean }) {
  const text = eventsText(notification, person)
  if (notification.events.length === 0 || !person) {
    return (
      <span className="row-events" title={text}>
        {text}
      </span>
    )
  }

  return (
    <span className="row-events" title={text}>
      {orderedEvents(notification.events).map((kind, index) => (
        <Fragment key={kind}>
          {index > 0 && ', '}
          <span className="event-tag">
            <EventDot tone={EVENT_TONES[kind]} />
            {t(eventKey(kind, person))}
          </span>
        </Fragment>
      ))}
    </span>
  )
}

function ConnectionsSection() {
  const queryClient = useQueryClient()
  const providers = useQuery({ queryKey: PROVIDERS, queryFn: listNotificationProviders, staleTime: Infinity })
  const notifications = useQuery({ queryKey: NOTIFICATIONS, queryFn: listNotifications })
  const [open, setOpen] = useState<Open>(null)
  const [legend, setLegend] = useState(false)
  const refresh = () => queryClient.invalidateQueries({ queryKey: NOTIFICATIONS })
  const tests = useRowTests(async (notification: Notification) => outcomeOf(await testNotification(notification.id)))
  const toggle = useMutation({
    mutationFn: (notification: Notification) =>
      replaceNotification({ notificationId: notification.id, draft: notificationToggled(notification) }),
    onSuccess: refresh,
  })
  const failure = providers.error ?? notifications.error ?? toggle.error ?? tests.error
  const providerOf = (notification: Notification) => providers.data?.find(provider => provider.provider === notification.provider)

  return (
    <section aria-labelledby="notifications-title" className="notification-connections">
      <SectionHead
        id="notifications-title"
        title={t('notifications.title')}
        hint={t('notifications.hint')}
        add={t('notifications.add')}
        onAdd={() => setOpen({ step: 'pick' })}
        extra={
          <button type="button" className="quiet" aria-haspopup="dialog" onClick={() => setLegend(true)}>
            <span className="legend-swatch" aria-hidden="true">
              {LEGEND.slice(0, 4).map(({ tone }) => (
                <EventDot key={tone} tone={tone} />
              ))}
            </span>
            {t('notifications.legend')}
          </button>
        }
      />
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {notifications.data?.length === 0 && <p className="empty">{t('notifications.none')}</p>}
      {notifications.data !== undefined && notifications.data.length > 0 && (
        <div className="table-wrap">
          <table className="connections">
            <thead>
              <tr>
                <th scope="col" className="narrow">
                  {t('connection.enabled')}
                </th>
                <th scope="col">{t('notifications.name')}</th>
                <th scope="col">{t('notifications.state')}</th>
                <th scope="col">{t('notifications.service')}</th>
                <th scope="col">{t('notifications.events')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('connection.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {notifications.data.map(notification => {
                const provider = providerOf(notification)
                const outcome = tests.outcomes[notification.id]
                const person = provider?.wholeHistory !== true
                const problem =
                  notification.enabled && notification.lastError !== undefined
                    ? `${t('notifications.lastError')} ${notification.lastError}`
                    : undefined

                return (
                  <tr key={notification.id} data-off={!notification.enabled}>
                    <td className="narrow">
                      <EnabledSwitch
                        checked={notification.enabled}
                        label={`${t('notifications.enabled')} : ${notification.name}`}
                        disabled={toggle.isPending && toggle.variables?.id === notification.id}
                        onChange={() => toggle.mutate(notification)}
                      />
                    </td>
                    <th scope="row">
                      <span className="row-name">{notification.name}</span>
                      <RowNote
                        outcome={outcome}
                        problem={problem}
                        where={notification.provider === 'webhook' ? (notification.settings.url ?? '') : ''}
                      />
                    </th>
                    <td>
                      <TonePill tone={deliveryTone({ enabled: notification.enabled, lastError: notification.lastError, outcome })} />
                    </td>
                    <td>{provider?.name ?? notification.provider}</td>
                    <td>
                      <EventsCell notification={notification} person={person} />
                    </td>
                    <td className="narrow">
                      <RowActions
                        name={notification.name}
                        testing={tests.testing(notification)}
                        onTest={() => tests.test(notification)}
                        onEdit={() => provider !== undefined && setOpen({ step: 'edit', provider, notification })}
                      />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      {legend && <Legend onClose={() => setLegend(false)} />}
      {open?.step === 'pick' && providers.data !== undefined && (
        <ServicePicker
          providers={providers.data}
          onPick={provider => setOpen({ step: 'edit', provider, notification: null })}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.step === 'edit' && (
        <NotificationEditor
          key={open.notification?.id ?? `new-${open.provider.provider}`}
          provider={open.provider}
          notification={open.notification}
          onRechoose={() => setOpen({ step: 'pick' })}
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  )
}

/** The window that says the colour and the mark of the messages of each event, with an example of each (ADR 0053). */
function Legend({ onClose }: { onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const [picked, setPicked] = useState<(typeof LEGEND)[number]['tone']>('grab')

  useModal(dialog)
  const close = () => dialog.current?.close()

  return (
    <dialog ref={dialog} className="search-dialog connection-dialog legend-dialog" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <h2 id={titleId}>{t('notifications.legend.title')}</h2>
        <button type="button" className="icon-button" aria-label={t('connection.close')} onClick={close}>
          <Icon name="close" />
        </button>
      </header>
      <div className="dialog-body">
        <p className="meta">{t('notifications.legend.hint')}</p>
        <div className="legend-layout">
          <table className="legend">
            <thead>
              <tr>
                <th scope="col">{t('notifications.legend.event')}</th>
                <th scope="col" className="narrow">
                  {t('notifications.legend.mark')}
                </th>
                <th scope="col">{t('notifications.legend.meaning')}</th>
              </tr>
            </thead>
            <tbody>
              {LEGEND.map(({ tone, mark }) => (
                <tr key={tone} data-selected={picked === tone || undefined}>
                  <th scope="row">
                    <button
                      type="button"
                      className="legend-pick"
                      aria-pressed={picked === tone}
                      title={t('notifications.preview.pick')}
                      onClick={() => setPicked(tone)}
                    >
                      <span className="legend-chip" data-tone={tone}>
                        {t(`notifications.tone.${tone}`)}
                      </span>
                    </button>
                  </th>
                  <td className="narrow legend-mark">{mark}</td>
                  <td className="meta">{t(`notifications.tone.${tone}.hint`)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <NotificationPreview tone={picked} />
        </div>
      </div>
      <footer>
        <span className="grow" />
        <button type="button" className="quiet" onClick={close}>
          {t('connection.close')}
        </button>
      </footer>
    </dialog>
  )
}

/** The window that offers the services, by family: the kinds a connection is added by. */
function ServicePicker({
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

  useModal(dialog)

  const groups = CATEGORIES.map(category => ({ category, services: servicesOf(providers, category, query) })).filter(
    group => group.services.length > 0,
  )
  const close = () => dialog.current?.close()

  return (
    <dialog ref={dialog} className="search-dialog connection-dialog service-picker" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <h2 id={titleId}>{t('notifications.pick.title')}</h2>
        <button type="button" className="icon-button" aria-label={t('connection.close')} onClick={close}>
          <Icon name="close" />
        </button>
      </header>
      <div className="dialog-body">
        <div className="service-search">
          <p className="meta">{t('notifications.pick.hint')}</p>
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
        </div>
        {groups.length === 0 && <p className="empty">{t('notifications.pick.none')}</p>}
        {groups.map(group => (
          <section key={group.category} className="service-group" aria-label={t(`notifications.category.${group.category}`)}>
            <h3 className="group-label">{t(`notifications.category.${group.category}`)}</h3>
            <div className="kinds">
              {group.services.map(provider => (
                <button
                  key={provider.provider}
                  type="button"
                  className="kind"
                  data-recommended={isRecommended(provider) ? 'true' : undefined}
                  onClick={() => onPick(provider)}
                >
                  <strong>
                    {provider.name}
                    {isRecommended(provider) && <span className="tag">{t('notifications.recommended')}</span>}
                  </strong>
                  <span>{lookup(`notifications.provider.${provider.provider}`) ?? ''}</span>
                </button>
              ))}
            </div>
          </section>
        ))}
        <p className="kinds-note">{t('notifications.pick.later')}</p>
      </div>
      <footer>
        <span className="grow" />
        <button type="button" className="quiet" onClick={close}>
          {t('connection.cancel')}
        </button>
      </footer>
    </dialog>
  )
}

function NotificationEditor({
  provider,
  notification,
  onRechoose,
  onClose,
}: {
  provider: NotificationProvider
  notification: Notification | null
  onRechoose: () => void
  onClose: () => void
}) {
  const [form, setForm] = useState<NotificationForm>(() => notificationFormOf(provider, notification))
  const [outcome, setOutcome] = useState<TestOutcome>()
  const id = useId()
  const queryClient = useQueryClient()
  const done = () => {
    onClose()

    return queryClient.invalidateQueries({ queryKey: NOTIFICATIONS })
  }
  const save = useMutation({
    mutationFn: (draft: NotificationDraft) =>
      notification === null ? addNotification(draft) : replaceNotification({ notificationId: notification.id, draft }),
    onSuccess: done,
  })
  const remove = useMutation({ mutationFn: removeNotification, onSuccess: done })
  const test = useMutation({
    mutationFn: (draft: NotificationDraft) =>
      testNotificationDraft(notification === null ? { draft } : { draft, notificationId: notification.id }),
    onMutate: () => setOutcome(undefined),
    onSuccess: result => setOutcome(outcomeOf(result)),
  })
  const change = (patch: Partial<NotificationForm>) => setForm({ ...form, ...patch })
  const missing = missingFields(provider, form, notification)
  // None ticked would be sent as every event.
  const complete = form.name.trim() !== '' && missing.length === 0 && form.events.length > 0

  return (
    <EditorDialog
      title={notification === null ? t('notifications.editing.new') : fill(t('notifications.editing.edit'), { name: notification.name })}
      kind={provider.name}
      draft={form}
      complete={complete}
      saving={save.isPending}
      saveError={save.error}
      test={{ run: () => test.mutate(notificationDraftOf(provider, form)), pending: test.isPending, outcome, error: test.error }}
      removal={
        notification === null
          ? undefined
          : {
              question: fill(t('notifications.remove.question'), { name: notification.name }),
              run: () => remove.mutate(notification.id),
              pending: remove.isPending,
              error: remove.error,
            }
      }
      rechoose={notification === null ? { label: t('notifications.change'), run: onRechoose } : undefined}
      onSave={() => save.mutate(notificationDraftOf(provider, form))}
      onClose={onClose}
    >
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
      <EventChoice
        offered={provider.events}
        ticked={form.events}
        hint={t(provider.wholeHistory ? 'notifications.events.machine' : 'notifications.events.person')}
        person={!provider.wholeHistory}
        onChange={events => change({ events })}
      />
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
    </EditorDialog>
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
  const hint = lookup(`notifications.hint.${provider.provider}.${field.key}`) ?? lookup(`notifications.hint.${field.key}`)
  const held = notification?.secrets.includes(field.key) === true
  const hintId = hint === undefined && !held ? undefined : `${id}-hint`
  const setting = form.settings[field.key] ?? ''
  const setSetting = (value: string) => change({ settings: { ...form.settings, [field.key]: value } })

  if (field.kind === 'boolean') {
    return (
      <div className="field-check">
        <span className="checks">
          <label>
            <input
              type="checkbox"
              aria-describedby={hintId}
              checked={setting === 'true'}
              onChange={event => setSetting(event.target.checked ? 'true' : 'false')}
            />
            {label}
          </label>
        </span>
        {hint !== undefined && (
          <p id={hintId} className="meta">
            {hint}
          </p>
        )}
      </div>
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
