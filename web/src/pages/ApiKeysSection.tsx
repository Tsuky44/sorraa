import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useEffect, useId, useRef, useState } from 'react'

import { type ApiKey, createApiKey, getApiAccess, listApiKeys, revokeApiKey, setApiAccess } from '../api/client'
import { accessSwitchable, revokeLiftsRule } from '../apiKeys'
import { fill } from '../decision'
import { formatDateTime, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { problemText } from './problem'

/** The query keys of the API keys and of the rule that makes them compulsory. */
export const API_KEYS = ['api-keys'] as const
export const API_ACCESS = ['api-access'] as const

/** The key just made, which is shown once. */
interface Made {
  name: string
  key: string
}

/** What sits below the list: the button that opens the form, the form, or the key just made. */
type Below = { kind: 'form' } | ({ kind: 'made' } & Made) | null

export function ApiKeysSection() {
  const queryClient = useQueryClient()
  const keys = useQuery({ queryKey: API_KEYS, queryFn: listApiKeys })
  const access = useQuery({ queryKey: API_ACCESS, queryFn: getApiAccess })
  const [below, setBelow] = useState<Below>(null)
  // The key whose revocation is being confirmed, if any, and the name of the last one revoked.
  const [revoking, setRevoking] = useState<ApiKey | null>(null)
  const [revoked, setRevoked] = useState('')
  const revoke = useMutation({
    mutationFn: (key: ApiKey) => revokeApiKey(key.id),
    onSuccess: (_, key) => {
      setRevoking(null)
      setRevoked(key.name)

      // Revoking the last key also lifts the rule.
      return Promise.all([
        queryClient.invalidateQueries({ queryKey: API_KEYS }),
        queryClient.invalidateQueries({ queryKey: API_ACCESS }),
      ])
    },
  })
  const failure = keys.error ?? revoke.error

  return (
    <section aria-labelledby="api-keys-title">
      <h2 id="api-keys-title">{t('settings.apikeys.title')}</h2>
      <p className="meta">{t('settings.apikeys.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {keys.data?.length === 0 && <p className="empty">{t('settings.apikeys.none')}</p>}
      {keys.data !== undefined && keys.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.apikeys.name')}</th>
                <th scope="col">{t('settings.apikeys.prefix')}</th>
                <th scope="col">{t('settings.apikeys.created')}</th>
                <th scope="col">{t('settings.apikeys.lastUsed')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.apikeys.revoke')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {keys.data.map(key => (
                <tr key={key.id}>
                  <th scope="row">{key.name}</th>
                  <td className="key">{key.prefix}…</td>
                  <td className="nowrap">{formatDateTime(key.createdAt)}</td>
                  {key.lastUsedAt === undefined ? (
                    <td className="meta">{t('settings.apikeys.never')}</td>
                  ) : (
                    <td className="nowrap">{formatDateTime(key.lastUsedAt)}</td>
                  )}
                  <td className="narrow">
                    <button
                      type="button"
                      className="quiet"
                      aria-label={`${t('settings.apikeys.revoke')} : ${key.name}`}
                      onClick={() => {
                        setRevoking(key)
                        setRevoked('')
                      }}
                    >
                      {t('settings.apikeys.revoke')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p role="status" className="meta">
        {revoked === '' ? '' : fill(t('settings.apikeys.revoked'), { name: revoked })}
      </p>
      {revoking !== null && (
        <RevokeConfirm
          apiKey={revoking}
          liftsRule={revokeLiftsRule(keys.data?.length ?? 0, access.data === true)}
          pending={revoke.isPending}
          onConfirm={() => revoke.mutate(revoking)}
          onCancel={() => setRevoking(null)}
        />
      )}
      {below === null && (
        <p>
          <button type="button" onClick={() => setBelow({ kind: 'form' })}>
            {t('settings.apikeys.make')}
          </button>
        </p>
      )}
      {below?.kind === 'form' && <NewKeyForm onMade={made => setBelow({ kind: 'made', ...made })} onClose={() => setBelow(null)} />}
      {below?.kind === 'made' && <MadeKey name={below.name} apiKey={below.key} onDone={() => setBelow(null)} />}
      <AccessRule keys={keys.data?.length} />
    </section>
  )
}

/** Asks before a key is revoked, and says when the last one takes the rule along. */
export function RevokeConfirm({
  apiKey,
  liftsRule,
  pending,
  onConfirm,
  onCancel,
}: {
  apiKey: ApiKey
  liftsRule: boolean
  pending: boolean
  onConfirm: () => void
  onCancel: () => void
}) {
  const id = useId()

  return (
    <section className="summary" aria-labelledby={`${id}-title`}>
      <h3 id={`${id}-title`}>{fill(t('settings.apikeys.revoke.title'), { name: apiKey.name })}</h3>
      <p className="meta">{t('settings.apikeys.revoke.hint')}</p>
      {liftsRule && <p className="notice">{t('settings.apikeys.revoke.last')}</p>}
      <div className="toolbar">
        <button type="button" className="danger" disabled={pending} onClick={onConfirm}>
          {pending ? t('settings.apikeys.revoke.pending') : t('settings.apikeys.revoke.confirm')}
        </button>
        <button type="button" className="quiet" disabled={pending} onClick={onCancel}>
          {t('settings.profiles.cancel')}
        </button>
      </div>
    </section>
  )
}

function NewKeyForm({ onMade, onClose }: { onMade: (made: Made) => void; onClose: () => void }) {
  const [name, setName] = useState('')
  const id = useId()
  const field = useRef<HTMLInputElement>(null)
  const queryClient = useQueryClient()
  const create = useMutation({
    mutationFn: createApiKey,
    onSuccess: created => {
      onMade({ name: created.apiKey.name, key: created.key })

      return queryClient.invalidateQueries({ queryKey: API_KEYS })
    },
  })

  // The form opens on the button that asked for it: the name is what to type next.
  useEffect(() => field.current?.focus(), [])

  function submit(event: FormEvent) {
    event.preventDefault()
    create.mutate(name.trim())
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.apikeys.editing')}>
      <div className="field">
        <label htmlFor={`${id}-name`}>{t('settings.apikeys.name')}</label>
        <input
          id={`${id}-name`}
          ref={field}
          type="text"
          required
          maxLength={100}
          autoComplete="off"
          aria-describedby={`${id}-name-hint`}
          value={name}
          onChange={event => setName(event.target.value)}
        />
        <p id={`${id}-name-hint`} className="meta">
          {t('settings.apikeys.name.hint')}
        </p>
      </div>
      <p role="alert" className="error">
        {create.isError ? problemText(create.error) : ''}
      </p>
      <div className="actions">
        <button type="submit" disabled={create.isPending || name.trim() === ''}>
          {t('settings.apikeys.generate')}
        </button>
        <button type="button" className="quiet" disabled={create.isPending} onClick={onClose}>
          {t('settings.profiles.cancel')}
        </button>
      </div>
    </form>
  )
}

/** The key just made, in full, the only time it is shown; it goes away with the card. */
export function MadeKey({ name, apiKey, onDone }: { name: string; apiKey: string; onDone: () => void }) {
  const id = useId()
  const field = useRef<HTMLInputElement>(null)
  const copyButton = useRef<HTMLButtonElement>(null)
  const [copied, setCopied] = useState<'done' | 'failed' | null>(null)

  // Copying is what comes next.
  useEffect(() => copyButton.current?.focus(), [])

  function copy() {
    // Off a secure origin (sorraa reached over plain http from another
    // machine) the browser has no clipboard API: the key is then selected and
    // copied the older way, or left selected for Ctrl+C.
    const fallback = () => {
      field.current?.focus()
      field.current?.select()
      setCopied(document.execCommand('copy') ? 'done' : 'failed')
    }
    if (typeof navigator.clipboard?.writeText !== 'function') {
      fallback()

      return
    }
    void navigator.clipboard.writeText(apiKey).then(() => setCopied('done'), fallback)
  }

  return (
    <section className="summary" aria-labelledby={`${id}-title`}>
      <h3 id={`${id}-title`}>{fill(t('settings.apikeys.made.title'), { name })}</h3>
      <p className="meta">{t('settings.apikeys.made.hint')}</p>
      <div className="search">
        <label htmlFor={`${id}-key`} className="visually-hidden">
          {t('settings.apikeys.made.label')}
        </label>
        <input
          id={`${id}-key`}
          ref={field}
          type="text"
          readOnly
          spellCheck={false}
          autoComplete="off"
          className="key"
          value={apiKey}
          onFocus={event => event.target.select()}
        />
        <button ref={copyButton} type="button" onClick={copy}>
          {copied === 'done' && <Icon name="check" size={16} />}
          {copied === 'done' ? t('settings.apikeys.copied') : t('settings.apikeys.copy')}
        </button>
      </div>
      <p role="status" className="meta">
        {copied === 'done' ? t('settings.apikeys.copied.hint') : copied === 'failed' ? t('settings.apikeys.copy.failed') : ''}
      </p>
      <div className="actions">
        <button type="button" className="quiet" onClick={onDone}>
          {t('settings.apikeys.done')}
        </button>
      </div>
    </section>
  )
}

/** Whether calls from other machines need a key: on only once a key exists. */
function AccessRule({ keys }: { keys: number | undefined }) {
  const id = useId()
  const queryClient = useQueryClient()
  const access = useQuery({ queryKey: API_ACCESS, queryFn: getApiAccess })
  const require = useMutation({
    mutationFn: setApiAccess,
    onSuccess: required => queryClient.setQueryData(API_ACCESS, required),
  })
  const required = access.data === true
  const switchable = keys !== undefined && access.data !== undefined && accessSwitchable(keys, required)
  const noKey = keys === 0 && !required
  const failure = access.error ?? require.error

  return (
    <section className="settings-part" aria-labelledby={`${id}-title`}>
      <h3 id={`${id}-title`}>{t('settings.apikeys.access')}</h3>
      <span className="checks">
        <label>
          <input
            type="checkbox"
            checked={required}
            disabled={!switchable || require.isPending}
            aria-describedby={noKey ? `${id}-hint ${id}-nokey` : `${id}-hint`}
            onChange={event => require.mutate(event.target.checked)}
          />
          {t('settings.apikeys.required')}
        </label>
      </span>
      <p id={`${id}-hint`} className="meta">
        {t('settings.apikeys.required.hint')}
      </p>
      {noKey && (
        <p id={`${id}-nokey`} className="meta">
          {t('settings.apikeys.required.nokey')}
        </p>
      )}
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
    </section>
  )
}
