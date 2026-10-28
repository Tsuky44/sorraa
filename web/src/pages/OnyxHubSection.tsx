import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import { clearHubLink, getHubLink, setHubLink, testHubLink } from '../api/client'
import { t } from '../i18n'
import { problemText } from './problem'

const HUB_LINK = ['hub-link'] as const

/**
 * The link to OnyxHub (ADR 0021): the address and key it is told through.
 * OnyxHub can write them itself; this is the way to do it from here.
 */
export function OnyxHubSection() {
  const queryClient = useQueryClient()
  const id = useId()
  const link = useQuery({ queryKey: HUB_LINK, queryFn: getHubLink })
  const [url, setUrl] = useState<string | null>(null)
  const [key, setKey] = useState('')
  const refresh = () => queryClient.invalidateQueries({ queryKey: HUB_LINK })
  const test = useMutation({ mutationFn: testHubLink, onSettled: refresh })
  const save = useMutation({
    mutationFn: setHubLink,
    onSuccess: saved => {
      queryClient.setQueryData(HUB_LINK, saved)
      setKey('')
      // A link that does not work is said at once, not at the first download.
      test.mutate()
    },
  })
  const clear = useMutation({
    mutationFn: clearHubLink,
    onSuccess: () => {
      test.reset()
      setUrl(null)

      return refresh()
    },
  })
  const failure = link.error ?? save.error ?? test.error ?? clear.error
  const address = url ?? link.data?.url ?? ''
  const busy = save.isPending || test.isPending || clear.isPending

  function submit(event: FormEvent) {
    event.preventDefault()
    test.reset()
    save.mutate({ url: address.trim(), key: key.trim() })
  }

  return (
    <section aria-labelledby="onyxhub-title">
      <h2 id="onyxhub-title">{t('settings.onyxhub.title')}</h2>
      <p className="meta">{t('settings.onyxhub.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {link.data !== undefined && (
        <p role="status">
          {link.data.linked && link.data.url !== undefined
            ? t('settings.onyxhub.linked').replace('{url}', link.data.url)
            : t('settings.onyxhub.unlinked')}
        </p>
      )}
      {link.data?.lastError !== undefined && (
        <p className="error">{t('settings.onyxhub.lastError').replace('{error}', link.data.lastError)}</p>
      )}
      <form className="editor" onSubmit={submit} aria-label={t('settings.onyxhub.title')}>
        <div className="field">
          <label htmlFor={`${id}-url`}>{t('settings.onyxhub.url')}</label>
          <input
            id={`${id}-url`}
            type="url"
            required
            maxLength={500}
            spellCheck={false}
            autoComplete="off"
            placeholder="http://192.168.1.10:4400"
            value={address}
            onChange={event => setUrl(event.target.value)}
          />
        </div>
        <div className="field">
          <label htmlFor={`${id}-key`}>{t('settings.onyxhub.key')}</label>
          <input
            id={`${id}-key`}
            type="password"
            required
            maxLength={200}
            spellCheck={false}
            autoComplete="new-password"
            aria-describedby={`${id}-key-hint`}
            value={key}
            onChange={event => setKey(event.target.value)}
          />
          <p id={`${id}-key-hint`} className="meta">
            {t('settings.onyxhub.key.hint')}
          </p>
        </div>
        <div className="actions">
          <button type="submit" disabled={busy || address.trim() === '' || key.trim() === ''}>
            {t('settings.onyxhub.link')}
          </button>
          {link.data?.linked === true && (
            <>
              <button type="button" className="quiet" disabled={busy} onClick={() => test.mutate()}>
                {t('settings.onyxhub.test')}
              </button>
              <button type="button" className="quiet" disabled={busy} onClick={() => clear.mutate()}>
                {t('settings.onyxhub.unlink')}
              </button>
            </>
          )}
          <span role="status" className={test.data?.ok === false ? 'error' : 'meta'}>
            {test.data === undefined
              ? ''
              : test.data.ok
                ? t('settings.onyxhub.test.ok')
                : t('settings.onyxhub.test.failed').replace('{error}', test.data.detail ?? '')}
          </span>
        </div>
      </form>
    </section>
  )
}
