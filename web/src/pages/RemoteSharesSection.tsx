import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import {
  type RemoteShare,
  type RemoteShareDraft,
  type RemoteShareTest,
  addRemoteShare,
  listRemoteShares,
  removeRemoteShare,
  replaceRemoteShare,
  testRemoteShare,
} from '../api/client'
import { t } from '../i18n'
import { DEFAULT_PORTS, REMOTE_SHARE_PROTOCOLS, type RemoteShareForm, shareDraftOf, shareFormComplete, shareFormOf } from '../remoteShares'
import { problemText } from './problem'

/** The query key of the remote shares, shared by every screen that lists them. */
export const REMOTE_SHARES = ['remote-shares'] as const

/** What the editor is open on: a new share, an existing one, or nothing. */
type Editing = { share: RemoteShare | null } | null

/** The outcome of the last test, as a sentence. */
function testText(name: string, test: RemoteShareTest): string {
  if (test.ok) return `${name} : ${t('settings.shares.test.ok')}`
  const reason = t(`share.failure.${test.failure ?? 'unreachable'}`)

  return `${name} : ${reason}${test.detail === undefined ? '' : ` (${test.detail})`}`
}

export function RemoteSharesSection() {
  const queryClient = useQueryClient()
  const shares = useQuery({ queryKey: REMOTE_SHARES, queryFn: listRemoteShares })
  const [editing, setEditing] = useState<Editing>(null)
  const [tested, setTested] = useState('')
  const remove = useMutation({
    mutationFn: removeRemoteShare,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: REMOTE_SHARES }),
  })
  const test = useMutation({
    mutationFn: (share: RemoteShare) => testRemoteShare(share.id),
    onMutate: () => setTested(''),
    onSuccess: (outcome, share) => {
      setTested(testText(share.name, outcome))

      // The first connection pinned the host key: the list shows it.
      return queryClient.invalidateQueries({ queryKey: REMOTE_SHARES })
    },
  })
  const failure = shares.error ?? remove.error ?? test.error

  return (
    <section aria-labelledby="remote-shares-title">
      <h2 id="remote-shares-title">{t('settings.shares.title')}</h2>
      <p className="meta">{t('settings.shares.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {shares.data?.length === 0 && <p className="empty">{t('settings.shares.none')}</p>}
      {shares.data !== undefined && shares.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.shares.protocol')}</th>
                <th scope="col">{t('settings.shares.hostkey')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.profiles.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {shares.data.map(share => (
                <tr key={share.id}>
                  <th scope="row">
                    {share.name}
                    <br />
                    <span className="meta path">
                      {share.host}:{share.port}
                      {share.share === '' ? '' : `/${share.share}`}
                    </span>
                  </th>
                  <td>{t(`share.protocol.${share.protocol}`)}</td>
                  <td className="path">{share.hostKey === '' ? '—' : share.hostKey}</td>
                  <td className="narrow">
                    <span className="actions">
                      <button
                        type="button"
                        className="quiet"
                        disabled={test.isPending}
                        aria-label={`${t('settings.indexers.test')} : ${share.name}`}
                        onClick={() => test.mutate(share)}
                      >
                        {t('settings.indexers.test')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.profiles.edit')} : ${share.name}`}
                        onClick={() => setEditing({ share })}
                      >
                        {t('settings.profiles.edit')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        disabled={remove.isPending}
                        aria-label={`${t('settings.folders.remove')} : ${share.name}`}
                        onClick={() => remove.mutate(share.id)}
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
      {editing === null ? (
        <p>
          <button type="button" onClick={() => setEditing({ share: null })}>
            {t('settings.shares.add')}
          </button>
        </p>
      ) : (
        <ShareEditor key={editing.share?.id ?? 'new'} share={editing.share} onClose={() => setEditing(null)} />
      )}
    </section>
  )
}

function ShareEditor({ share, onClose }: { share: RemoteShare | null; onClose: () => void }) {
  const [form, setForm] = useState<RemoteShareForm>(() => shareFormOf(share))
  const id = useId()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (draft: RemoteShareDraft) =>
      share === null ? addRemoteShare(draft) : replaceRemoteShare({ remoteShareId: share.id, draft }),
    onSuccess: () => {
      onClose()

      return queryClient.invalidateQueries({ queryKey: REMOTE_SHARES })
    },
  })
  const change = (patch: Partial<RemoteShareForm>) => setForm({ ...form, ...patch })
  const hasPassword = share?.hasPassword === true

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate(shareDraftOf(form))
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.shares.editing')}>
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
        <label htmlFor={`${id}-protocol`}>{t('settings.shares.protocol')}</label>
        <select
          id={`${id}-protocol`}
          value={form.protocol}
          onChange={event => change({ protocol: event.target.value as RemoteShareForm['protocol'] })}
        >
          {REMOTE_SHARE_PROTOCOLS.map(protocol => (
            <option key={protocol} value={protocol}>
              {t(`share.protocol.${protocol}`)}
            </option>
          ))}
        </select>
      </div>
      <div className="field">
        <label htmlFor={`${id}-host`}>{t('settings.shares.host')}</label>
        <input
          id={`${id}-host`}
          type="text"
          required
          maxLength={255}
          spellCheck={false}
          autoComplete="off"
          placeholder="seedbox.example.net"
          aria-describedby={`${id}-host-hint`}
          value={form.host}
          onChange={event => change({ host: event.target.value })}
        />
        <p id={`${id}-host-hint`} className="meta">
          {t('settings.shares.host.hint')}
        </p>
      </div>
      <div className="field">
        <label htmlFor={`${id}-port`}>{t('settings.shares.port')}</label>
        <input
          id={`${id}-port`}
          type="number"
          step={1}
          min={1}
          max={65535}
          placeholder={String(DEFAULT_PORTS[form.protocol])}
          value={form.port}
          onChange={event => change({ port: event.target.value })}
        />
      </div>
      {form.protocol === 'smb' && (
        <div className="field">
          <label htmlFor={`${id}-share`}>{t('settings.shares.share')}</label>
          <input
            id={`${id}-share`}
            type="text"
            required
            maxLength={255}
            spellCheck={false}
            autoComplete="off"
            placeholder="media"
            aria-describedby={`${id}-share-hint`}
            value={form.share}
            onChange={event => change({ share: event.target.value })}
          />
          <p id={`${id}-share-hint`} className="meta">
            {t('settings.shares.share.hint')}
          </p>
        </div>
      )}
      <div className="field">
        <label htmlFor={`${id}-username`}>{t('settings.clients.username')}</label>
        <input
          id={`${id}-username`}
          type="text"
          maxLength={255}
          spellCheck={false}
          autoComplete="off"
          value={form.username}
          onChange={event => change({ username: event.target.value })}
        />
      </div>
      <div className="field">
        <label htmlFor={`${id}-password`}>{t('settings.clients.password')}</label>
        <input
          id={`${id}-password`}
          type="password"
          maxLength={255}
          autoComplete="new-password"
          disabled={form.removePassword}
          placeholder={hasPassword ? t('settings.indexers.key.kept') : ''}
          aria-describedby={`${id}-password-hint`}
          value={form.password}
          onChange={event => change({ password: event.target.value })}
        />
        <p id={`${id}-password-hint`} className="meta">
          {t('settings.clients.password.hint')}
        </p>
        {hasPassword && (
          <span className="checks">
            <label>
              <input
                type="checkbox"
                checked={form.removePassword}
                onChange={event => change({ removePassword: event.target.checked, password: '' })}
              />
              {t('settings.clients.password.remove')}
            </label>
          </span>
        )}
      </div>
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ''}
      </p>
      <div className="actions">
        <button type="submit" disabled={!shareFormComplete(form) || save.isPending}>
          {t('settings.profiles.save')}
        </button>
        <button type="button" className="quiet" onClick={onClose}>
          {t('settings.profiles.cancel')}
        </button>
      </div>
    </form>
  )
}
