import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import { createApiKey, getApiAccess, listApiKeys, revokeApiKey, setApiAccess } from '../api/client'
import { formatDateTime, t } from '../i18n'
import { problemText } from './problem'

/** The query keys of the API keys and of the rule that makes them compulsory. */
export const API_KEYS = ['api-keys'] as const
export const API_ACCESS = ['api-access'] as const

/** The key just made, which is shown once. */
interface Made {
  name: string
  key: string
}

export function ApiKeysSection() {
  const queryClient = useQueryClient()
  const id = useId()
  const keys = useQuery({ queryKey: API_KEYS, queryFn: listApiKeys })
  const access = useQuery({ queryKey: API_ACCESS, queryFn: getApiAccess })
  const [name, setName] = useState('')
  const [made, setMade] = useState<Made | null>(null)
  const [copied, setCopied] = useState(false)

  // Revoking the last key also releases the requirement.
  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: API_KEYS }),
      queryClient.invalidateQueries({ queryKey: API_ACCESS }),
    ])
  const create = useMutation({
    mutationFn: createApiKey,
    onSuccess: created => {
      setMade({ name: created.apiKey.name, key: created.key })
      setCopied(false)
      setName('')

      return refresh()
    },
  })
  const revoke = useMutation({ mutationFn: revokeApiKey, onSuccess: refresh })
  const require = useMutation({
    mutationFn: setApiAccess,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: API_ACCESS }),
  })
  const failure = keys.error ?? access.error ?? create.error ?? revoke.error ?? require.error

  function submit(event: FormEvent) {
    event.preventDefault()
    create.mutate(name)
  }

  async function copy(key: string) {
    try {
      await navigator.clipboard.writeText(key)
      setCopied(true)
    } catch {
      // The key stays selectable in its field.
      setCopied(false)
    }
  }

  return (
    <section aria-labelledby="api-keys-title">
      <h2 id="api-keys-title">{t('settings.apikeys.title')}</h2>
      <p className="meta">{t('settings.apikeys.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {made !== null && (
        <div role="status" className="editor">
          <p>{t('settings.apikeys.new').replace('{name}', made.name)}</p>
          <div className="field">
            <label htmlFor={`${id}-made`} className="visually-hidden">
              {t('settings.apikeys.prefix')}
            </label>
            <input
              id={`${id}-made`}
              type="text"
              readOnly
              spellCheck={false}
              className="path"
              value={made.key}
              onFocus={event => event.target.select()}
            />
          </div>
          <p>
            <button type="button" onClick={() => void copy(made.key)}>
              {copied ? t('settings.apikeys.copied') : t('settings.apikeys.copy')}
            </button>
          </p>
        </div>
      )}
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
                  <td className="path">{key.prefix}…</td>
                  <td>{formatDateTime(key.createdAt)}</td>
                  <td>{key.lastUsedAt === undefined ? t('settings.apikeys.never') : formatDateTime(key.lastUsedAt)}</td>
                  <td className="narrow">
                    <button
                      type="button"
                      className="quiet"
                      disabled={revoke.isPending}
                      aria-label={`${t('settings.apikeys.revoke')} : ${key.name}`}
                      onClick={() => revoke.mutate(key.id)}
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
      <form className="editor" onSubmit={submit}>
        <div className="field">
          <label htmlFor={`${id}-name`}>{t('settings.apikeys.name')}</label>
          <input
            id={`${id}-name`}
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
        <p>
          <button type="submit" disabled={create.isPending || name.trim() === ''}>
            {t('settings.apikeys.make')}
          </button>
        </p>
      </form>
      <div className="field">
        <label>
          <input
            type="checkbox"
            checked={access.data === true}
            disabled={access.data === undefined || require.isPending}
            onChange={event => require.mutate(event.target.checked)}
          />{' '}
          {t('settings.apikeys.required')}
        </label>
        <p className="meta">{t('settings.apikeys.required.hint')}</p>
      </div>
    </section>
  )
}
