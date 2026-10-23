import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useState } from 'react'

import { ACCESS_KEY_EVENT, keepAccessKey, storedAccessKey } from '../api/accessKey'
import { t } from '../i18n'

/** Asks for an API key when the server refuses this browser for want of one. */
export function AccessKeyPrompt() {
  const [asking, setAsking] = useState(false)
  const [key, setKey] = useState('')
  const queryClient = useQueryClient()
  const inputId = useId()

  useEffect(() => {
    const onRefusal = () => setAsking(true)
    window.addEventListener(ACCESS_KEY_EVENT, onRefusal)

    return () => window.removeEventListener(ACCESS_KEY_EVENT, onRefusal)
  }, [])

  if (!asking) return null

  return (
    <form
      className="access-key"
      role="alert"
      onSubmit={event => {
        event.preventDefault()
        keepAccessKey(key.trim())
        setAsking(false)
        void queryClient.invalidateQueries()
      }}
    >
      <p>{storedAccessKey() === '' ? t('accessKey.needed') : t('accessKey.refused')}</p>
      <label htmlFor={inputId}>{t('accessKey.label')}</label>
      <input id={inputId} type="password" autoComplete="off" value={key} onChange={event => setKey(event.target.value)} />
      <button type="submit" disabled={key.trim() === ''}>
        {t('accessKey.use')}
      </button>
    </form>
  )
}
