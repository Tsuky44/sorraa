import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'

import {
  type DownloadClient,
  type DownloadClientDraft,
  type DownloadClientTest,
  type HealthIssue,
  addDownloadClient,
  getSystemHealth,
  listDownloadClients,
  removeDownloadClient,
  replaceDownloadClient,
  testDownloadClient,
  testDownloadClientSettings,
} from '../api/client'
import { type TestOutcome, connectionTone, issueOf } from '../connections'
import { fill } from '../decision'
import { type DownloadClientForm, clientDraftOf, clientFormOf, clientTestText } from '../downloadClients'
import { formatDateTime, t } from '../i18n'
import { HEALTH_REFRESH, SYSTEM_HEALTH, describe } from '../visibility'
import { EditorDialog, EnabledSwitch, KindPicker, RowActions, RowNote, SectionHead, TonePill, useRowTests } from './ConnectionParts'
import { problemText } from './problem'

/** The query key of the download clients, shared by every screen that lists them. */
export const DOWNLOAD_CLIENTS = ['download-clients'] as const

type Kind = DownloadClient['kind']

const KINDS = ['qbittorrent'] as const satisfies readonly Kind[]

/** What is open over the list: the choice of a software, or the settings of a client. */
type Open = { step: 'pick' } | { step: 'edit'; client: DownloadClient | null; kind: Kind } | null

function outcomeOf(test: DownloadClientTest): TestOutcome {
  return { ok: test.ok, text: clientTestText(test) }
}

/** What keeps a client from being handed releases, when the health check found something. */
function problemOf(client: DownloadClient, issue: HealthIssue | undefined): string | undefined {
  if (!client.enabled || issue === undefined) return undefined

  return fill(t('connection.since'), { since: formatDateTime(issue.since), what: describe('connection.issue', issue.code) })
}

export function DownloadClientsSection() {
  const queryClient = useQueryClient()
  const clients = useQuery({ queryKey: DOWNLOAD_CLIENTS, queryFn: listDownloadClients })
  const health = useQuery({ queryKey: SYSTEM_HEALTH, queryFn: getSystemHealth, refetchInterval: HEALTH_REFRESH })
  const [open, setOpen] = useState<Open>(null)
  const tests = useRowTests(async (client: DownloadClient) => outcomeOf(await testDownloadClient(client.id)))
  const toggle = useMutation({
    mutationFn: (client: DownloadClient) =>
      replaceDownloadClient({ downloadClientId: client.id, draft: { ...clientDraftOf(clientFormOf(client)), enabled: !client.enabled } }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: DOWNLOAD_CLIENTS }),
  })
  const failure = clients.error ?? toggle.error ?? tests.error

  return (
    <section aria-labelledby="download-clients-title">
      <SectionHead
        id="download-clients-title"
        title={t('settings.clients.title')}
        hint={t('settings.clients.hint')}
        add={t('settings.clients.add')}
        onAdd={() => setOpen({ step: 'pick' })}
      />
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {clients.data?.length === 0 && <p className="empty">{t('settings.clients.none')}</p>}
      {clients.data !== undefined && clients.data.length > 0 && (
        <div className="table-wrap">
          <table className="connections">
            <thead>
              <tr>
                <th scope="col" className="narrow">
                  {t('connection.enabled')}
                </th>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.indexers.state')}</th>
                <th scope="col">{t('settings.clients.kind')}</th>
                <th scope="col">{t('settings.clients.categories')}</th>
                <th scope="col" className="numeric">
                  {t('settings.indexers.priority')}
                </th>
                <th scope="col" className="numeric">
                  {t('settings.clients.limit')}
                </th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('connection.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {clients.data.map(client => {
                const outcome = tests.outcomes[client.id]
                const issue = issueOf(health.data?.issues, 'download_client', client.id)
                const tone = connectionTone({ watched: true, enabled: client.enabled, issue, outcome })

                return (
                  <tr key={client.id} data-off={!client.enabled}>
                    <td className="narrow">
                      <EnabledSwitch
                        checked={client.enabled}
                        label={`${t('settings.clients.enable')} : ${client.name}`}
                        disabled={toggle.isPending && toggle.variables?.id === client.id}
                        onChange={() => toggle.mutate(client)}
                      />
                    </td>
                    <th scope="row">
                      <span className="row-name">{client.name}</span>
                      <RowNote outcome={outcome} problem={problemOf(client, issue)} where={client.url} />
                    </th>
                    <td>
                      <TonePill tone={tone} />
                    </td>
                    <td>{t(`client.kind.${client.kind}`)}</td>
                    <td className="nowrap">
                      {client.movieCategory}
                      <br />
                      {client.seriesCategory}
                    </td>
                    <td className="numeric">{client.priority}</td>
                    <td className="numeric">{client.maxActiveDownloads === 0 ? t('settings.clients.limit.none') : client.maxActiveDownloads}</td>
                    <td className="narrow">
                      <RowActions
                        name={client.name}
                        testing={tests.testing(client)}
                        onTest={() => tests.test(client)}
                        onEdit={() => setOpen({ step: 'edit', client, kind: client.kind })}
                      />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      {open?.step === 'pick' && (
        <KindPicker
          title={t('settings.clients.add')}
          hint={t('settings.clients.pick.hint')}
          kinds={KINDS.map(kind => ({ value: kind, label: t(`client.kind.${kind}`), hint: t(`client.kind.${kind}.hint`) }))}
          note={t('settings.clients.pick.only')}
          onPick={kind => setOpen({ step: 'edit', client: null, kind })}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.step === 'edit' && (
        <ClientEditor key={open.client?.id ?? 'new'} client={open.client} kind={open.kind} onClose={() => setOpen(null)} />
      )}
    </section>
  )
}

function ClientEditor({ client, kind, onClose }: { client: DownloadClient | null; kind: Kind; onClose: () => void }) {
  const [form, setForm] = useState<DownloadClientForm>(() => (client === null ? { ...clientFormOf(null), kind } : clientFormOf(client)))
  const [outcome, setOutcome] = useState<TestOutcome>()
  const id = useId()
  const queryClient = useQueryClient()
  const done = () => {
    onClose()

    return queryClient.invalidateQueries({ queryKey: DOWNLOAD_CLIENTS })
  }
  const save = useMutation({
    mutationFn: (draft: DownloadClientDraft) =>
      client === null ? addDownloadClient(draft) : replaceDownloadClient({ downloadClientId: client.id, draft }),
    onSuccess: done,
  })
  const remove = useMutation({ mutationFn: removeDownloadClient, onSuccess: done })
  const test = useMutation({
    mutationFn: (draft: DownloadClientDraft) => testDownloadClientSettings({ downloadClientId: client?.id, draft }),
    onMutate: () => setOutcome(undefined),
    onSuccess: result => setOutcome(outcomeOf(result)),
  })
  const change = (patch: Partial<DownloadClientForm>) => setForm({ ...form, ...patch })
  const hasPassword = client?.hasPassword === true

  return (
    <EditorDialog
      title={client === null ? t('settings.clients.new') : fill(t('settings.clients.edit'), { name: client.name })}
      kind={t(`client.kind.${form.kind}`)}
      draft={form}
      complete={form.name.trim() !== '' && form.url.trim() !== ''}
      saving={save.isPending}
      saveError={save.error}
      test={{ run: () => test.mutate(clientDraftOf(form)), pending: test.isPending, outcome, error: test.error }}
      removal={
        client === null
          ? undefined
          : {
              question: fill(t('settings.clients.remove.question'), { name: client.name }),
              run: () => remove.mutate(client.id),
              pending: remove.isPending,
              error: remove.error,
            }
      }
      onSave={() => save.mutate(clientDraftOf(form))}
      onClose={onClose}
    >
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
      <div className="field-pair">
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
        </div>
      </div>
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
      <div className="field-pair">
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
        <span className="checks field-check">
          <label>
            <input type="checkbox" checked={form.enabled} onChange={event => change({ enabled: event.target.checked })} />
            {t('settings.clients.enable')}
          </label>
        </span>
      </div>
      <div className="field">
        <label htmlFor={`${id}-limit`}>{t('settings.clients.limit')}</label>
        <input
          id={`${id}-limit`}
          type="number"
          required
          step={1}
          min={0}
          max={10000}
          aria-describedby={`${id}-limit-hint`}
          value={form.maxActiveDownloads}
          onChange={event => change({ maxActiveDownloads: event.target.value })}
        />
        <p id={`${id}-limit-hint`} className="meta">
          {t('settings.clients.limit.hint')}
        </p>
      </div>
      <fieldset>
        <legend>{t('settings.clients.categories')}</legend>
        <p className="meta">{t('settings.clients.categories.hint')}</p>
        <div className="field-pair">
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
        </div>
      </fieldset>
    </EditorDialog>
  )
}
