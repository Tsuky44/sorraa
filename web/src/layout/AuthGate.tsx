import { useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, type ReactNode, useEffect, useId, useState } from 'react'

import { UNAUTHORIZED_EVENT, getAuthStatus, login, setupAccount } from '../api/client'
import { t } from '../i18n'
import { problemText } from '../pages/problem'
import { BrandMark } from './Icon'

/** The query key of the sign-in state of this browser. */
export const AUTH = ['auth'] as const

/** Shows the screen when this browser may use sorraa, a sign-in or the first-account form when it may not. */
export function AuthGate({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const status = useQuery({ queryKey: AUTH, queryFn: getAuthStatus })

  // A call refused for want of a session (it ran out) asks again where we stand.
  useEffect(() => {
    const onRefusal = () => void queryClient.invalidateQueries({ queryKey: AUTH })
    window.addEventListener(UNAUTHORIZED_EVENT, onRefusal)

    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onRefusal)
  }, [queryClient])

  if (status.data === undefined) {
    return <p className="sign-in">{status.error === null ? t('auth.loading') : problemText(status.error)}</p>
  }
  if (status.data.required && !status.data.signedIn) return <SignIn accountExists={status.data.accountExists} />

  return children
}

function SignIn({ accountExists }: { accountExists: boolean }) {
  const queryClient = useQueryClient()
  const id = useId()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [failure, setFailure] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setFailure(null)
    try {
      await (accountExists ? login : setupAccount)({ username, password })
      // Everything shown so far was asked for before signing in.
      await queryClient.invalidateQueries()
    } catch (error) {
      setFailure(error)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="sign-in" onSubmit={event => void submit(event)}>
      <span className="brand">
        <BrandMark />
        {t('app.title')}
      </span>
      <h1>{accountExists ? t('auth.title.signIn') : t('auth.title.setup')}</h1>
      <p className="meta">{accountExists ? t('auth.hint.signIn') : t('auth.hint.setup')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <div className="field">
        <label htmlFor={`${id}-username`}>{t('auth.username')}</label>
        <input
          id={`${id}-username`}
          type="text"
          autoComplete="username"
          required
          value={username}
          onChange={event => setUsername(event.target.value)}
        />
      </div>
      <div className="field">
        <label htmlFor={`${id}-password`}>{t('auth.password')}</label>
        <input
          id={`${id}-password`}
          type="password"
          autoComplete={accountExists ? 'current-password' : 'new-password'}
          required
          minLength={accountExists ? undefined : 8}
          value={password}
          onChange={event => setPassword(event.target.value)}
        />
        {!accountExists && <small className="meta">{t('auth.password.hint')}</small>}
      </div>
      <button type="submit" disabled={busy}>
        {accountExists ? t('auth.signIn') : t('auth.setup')}
      </button>
    </form>
  )
}
