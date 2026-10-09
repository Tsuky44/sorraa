import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import {
  type DownloadClient,
  type DownloadClientDraft,
  type DownloadClientTest,
  addDownloadClient,
  listDownloadClients,
  removeDownloadClient,
  replaceDownloadClient,
  testDownloadClient,
} from '../api/client'
import { fill } from '../decision'
import { type DownloadClientForm, clientDraftOf, clientFormOf } from '../downloadClients'
import { t } from '../i18n'
import { problemText } from './problem'

/** The query key of the download clients, shared by every screen that lists them. */
export const DOWNLOAD_CLIENTS = ['download-clients'] as const

/** What the editor is open on: a new client, an existing one, or nothing. */
type Editing = { client: DownloadClient | null } | null

/** The outcome of the last test, as a sentence. */
function testText(name: string, test: DownloadClientTest): string {
  if (test.ok) return `${name} : ${fill(t('settings.clients.test.ok'), { version: test.version ?? '' })}`
  const reason = t(`client.failure.${test.failure ?? 'unreachable'}`)

  return `${name} : ${reason}${test.detail === undefined ? '' : ` (${test.detail})`}`
}

export function DownloadClientsSection() {
  const queryClient = useQueryClient()
  const clients = useQuery({ queryKey: DOWNLOAD_CLIENTS, queryFn: listDownloadClients })
  const [editing, setEditing] = useState<Editing>(null)
  const [tested, setTested] = useState('')
  const remove = useMutation({
    mutationFn: removeDownloadClient,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: DOWNLOAD_CLIENTS }),
  })
  const test = useMutation({
    mutationFn: (client: DownloadClient) => testDownloadClient(client.id),
    onMutate: () => setTested(''),
    onSuccess: (outcome, client) => setTested(testText(client.name, outcome)),
  })
  const failure = clients.error ?? remove.error ?? test.error

  return (
    <section aria-labelledby="download-clients-title">
      <h2 id="download-clients-title">{t('settings.clients.title')}</h2>
      <p className="meta">{t('settings.clients.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {clients.data?.length === 0 && <p className="empty">{t('settings.clients.none')}</p>}
      {clients.data !== undefined && clients.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.clients.kind')}</th>
                <th scope="col">{t('settings.clients.categories')}</th>
                <th scope="col">{t('settings.indexers.priority')}</th>
                <th scope="col">{t('settings.indexers.state')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.profiles.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {clients.data.map(client => (
                <tr key={client.id}>
                  <th scope="row">
                    {client.name}
                    <br />
                    <span className="meta path">{client.url}</span>
                  </th>
                  <td>{t(`client.kind.${client.kind}`)}</td>
                  <td>
                    {client.movieCategory}
                    <br />
                    {client.seriesCategory}
                  </td>
                  <td>{client.priority}</td>
                  <td>{t(client.enabled ? 'settings.indexers.enabled' : 'settings.indexers.disabled')}</td>
                  <td className="narrow">
                    <span className="actions">
                      <button
                        type="button"
                        className="quiet"
                        disabled={test.isPending}
                        aria-label={`${t('settings.indexers.test')} : ${client.name}`}
                        onClick={() => test.mutate(client)}
                      >
                        {t('settings.indexers.test')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.profiles.edit')} : ${client.name}`}
                        onClick={() => setEditing({ client })}
                      >
                        {t('settings.profiles.edit')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        disabled={remove.isPending}
                        aria-label={`${t('settings.folders.remove')} : ${client.name}`}
                        onClick={() => remove.mutate(client.id)}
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
          <button type="button" onClick={() => setEditing({ client: null })}>
            {t('settings.clients.add')}
          </button>
        </p>
      ) : (
        <ClientEditor key={editing.client?.id ?? 'new'} client={editing.client} onClose={() => setEditing(null)} />
      )}
    </section>
  )
}

function ClientEditor({ client, onClose }: { client: DownloadClient | null; onClose: () => void }) {
  const [form, setForm] = useState<DownloadClientForm>(() => clientFormOf(client))
  const id = useId()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (draft: DownloadClientDraft) =>
      client === null ? addDownloadClient(draft) : replaceDownloadClient({ downloadClientId: client.id, draft }),
    onSuccess: () => {
      onClose()

      return queryClient.invalidateQueries({ queryKey: DOWNLOAD_CLIENTS })
    },
  })
  const change = (patch: Partial<DownloadClientForm>) => setForm({ ...form, ...patch })
  const hasPassword = client?.hasPassword === true

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate(clientDraftOf(form))
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.clients.editing')}>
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
          placeholder="http://localhost:8080"
          aria-describedby={`${id}-url-hint`}
          value={form.url}
          onChange={event => change({ url: event.target.value })}
        />
        <p id={`${id}-url-hint`} className="meta">
          {t('settings.clients.url.hint')}
        </p>
      </div>
      <div className="field">
        <label htmlFor={`${id}-username`}>{t('settings.clients.username')}</label>
        <input
          id={`${id}-username`}
          type="text"
          maxLength={200}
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
          maxLength={200}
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
      <span className="checks">
        <label>
          <input type="checkbox" checked={form.enabled} onChange={event => change({ enabled: event.target.checked })} />
          {t('settings.clients.enable')}
        </label>
      </span>
      <fieldset>
        <legend>{t('settings.clients.categories')}</legend>
        <p className="meta">{t('settings.clients.categories.hint')}</p>
        <div className="field">
          <label htmlFor={`${id}-movies`}>{t('settings.clients.categories.movie')}</label>
          <input
            id={`${id}-movies`}
            type="text"
            maxLength={100}
            autoComplete="off"
            placeholder="sorraa-movies"
            value={form.movieCategory}
            onChange={event => change({ movieCategory: event.target.value })}
          />
        </div>
        <div className="field">
          <label htmlFor={`${id}-series`}>{t('settings.clients.categories.series')}</label>
          <input
            id={`${id}-series`}
            type="text"
            maxLength={100}
            autoComplete="off"
            placeholder="sorraa-series"
            value={form.seriesCategory}
            onChange={event => change({ seriesCategory: event.target.value })}
          />
        </div>
      </fieldset>
      <div className="field">
        <label htmlFor={`${id}-priority`}>{t('settings.indexers.priority')}</label>
        <input
          id={`${id}-priority`}
          type="number"
          required
          step={1}
          min={1}
          max={50}
          aria-describedby={`${id}-priority-hint`}
          value={form.priority}
          onChange={event => change({ priority: event.target.value })}
        />
        <p id={`${id}-priority-hint`} className="meta">
          {t('settings.clients.priority.hint')}
        </p>
      </div>
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ''}
      </p>
      <div className="actions">
        <button type="submit" disabled={form.name.trim() === '' || form.url.trim() === '' || save.isPending}>
          {t('settings.profiles.save')}
        </button>
        <button type="button" className="quiet" onClick={onClose}>
          {t('settings.profiles.cancel')}
        </button>
      </div>
    </form>
  )
}
