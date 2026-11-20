import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import {
  type Indexer,
  type IndexerDraft,
  type IndexerTest,
  addIndexer,
  listIndexers,
  removeIndexer,
  replaceIndexer,
  testIndexer,
} from '../api/client'
import { fill } from '../decision'
import { formatDateTime, t } from '../i18n'
import { type IndexerForm, callsText, draftOf, formOf } from '../indexers'
import { LANGUAGES, languageName } from '../languages'
import { problemText } from './problem'

/** The query key of the indexers, shared by every screen that lists them. */
export const INDEXERS = ['indexers'] as const

const PROTOCOLS = ['newznab', 'torznab'] as const satisfies readonly Indexer['protocol'][]

/** What the editor is open on: a new indexer, an existing one, or nothing. */
type Editing = { indexer: Indexer | null } | null

/** The outcome of the last test, as a sentence. */
function testText(name: string, test: IndexerTest): string {
  if (!test.ok) {
    const reason = t(`indexer.failure.${test.failure ?? 'unreachable'}`)

    return `${name} : ${reason}${test.detail === undefined ? '' : ` (${test.detail})`}`
  }
  const searches = [test.movieSearch === true && t('library.filter.movie'), test.tvSearch === true && t('library.filter.series')]
    .filter(search => search !== false)
    .join(', ')

  return `${name} : ${fill(t('settings.indexers.test.ok'), { server: test.server ?? name, searches: searches || '—' })}`
}

function stateText(indexer: Indexer): string {
  if (!indexer.enabled) return t('settings.indexers.disabled')
  if (indexer.limitedUntil !== undefined) {
    return fill(t('settings.indexers.limited'), { until: formatDateTime(indexer.limitedUntil) })
  }

  return t('settings.indexers.enabled')
}

export function IndexersSection() {
  const queryClient = useQueryClient()
  const indexers = useQuery({ queryKey: INDEXERS, queryFn: listIndexers })
  const [editing, setEditing] = useState<Editing>(null)
  const [tested, setTested] = useState('')
  const onSuccess = () => queryClient.invalidateQueries({ queryKey: INDEXERS })
  const remove = useMutation({ mutationFn: removeIndexer, onSuccess })
  const test = useMutation({
    mutationFn: (indexer: Indexer) => testIndexer(indexer.id),
    onMutate: () => setTested(''),
    onSuccess: (outcome, indexer) => {
      setTested(testText(indexer.name, outcome))

      // The test was counted against the limits of the indexer.
      return onSuccess()
    },
  })
  const failure = indexers.error ?? remove.error ?? test.error

  return (
    <section aria-labelledby="indexers-title">
      <h2 id="indexers-title">{t('settings.indexers.title')}</h2>
      <p className="meta">{t('settings.indexers.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {indexers.data?.length === 0 && <p className="empty">{t('settings.indexers.none')}</p>}
      {indexers.data !== undefined && indexers.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.indexers.protocol')}</th>
                <th scope="col">{t('settings.indexers.priority')}</th>
                <th scope="col">{t('settings.indexers.calls')}</th>
                <th scope="col">{t('settings.indexers.state')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.profiles.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {indexers.data.map(indexer => (
                <tr key={indexer.id}>
                  <th scope="row">
                    {indexer.name}
                    <br />
                    <span className="meta path">{indexer.url}</span>
                  </th>
                  <td>{t(`indexer.protocol.${indexer.protocol}`)}</td>
                  <td>{indexer.priority}</td>
                  <td>{callsText(indexer)}</td>
                  <td>{stateText(indexer)}</td>
                  <td className="narrow">
                    <span className="actions">
                      <button
                        type="button"
                        className="quiet"
                        disabled={test.isPending}
                        aria-label={`${t('settings.indexers.test')} : ${indexer.name}`}
                        onClick={() => test.mutate(indexer)}
                      >
                        {t('settings.indexers.test')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.profiles.edit')} : ${indexer.name}`}
                        onClick={() => setEditing({ indexer })}
                      >
                        {t('settings.profiles.edit')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        disabled={remove.isPending}
                        aria-label={`${t('settings.folders.remove')} : ${indexer.name}`}
                        onClick={() => remove.mutate(indexer.id)}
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
          <button type="button" onClick={() => setEditing({ indexer: null })}>
            {t('settings.indexers.add')}
          </button>
        </p>
      ) : (
        <IndexerEditor key={editing.indexer?.id ?? 'new'} indexer={editing.indexer} onClose={() => setEditing(null)} />
      )}
    </section>
  )
}

function IndexerEditor({ indexer, onClose }: { indexer: Indexer | null; onClose: () => void }) {
  const [form, setForm] = useState<IndexerForm>(() => formOf(indexer))
  const id = useId()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (draft: IndexerDraft) =>
      indexer === null ? addIndexer(draft) : replaceIndexer({ indexerId: indexer.id, draft }),
    onSuccess: () => {
      onClose()

      return queryClient.invalidateQueries({ queryKey: INDEXERS })
    },
  })
  const change = (patch: Partial<IndexerForm>) => setForm({ ...form, ...patch })
  const hasKey = indexer?.hasApiKey === true

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate(draftOf(form))
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.indexers.editing')}>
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
        <label htmlFor={`${id}-protocol`}>{t('settings.indexers.protocol')}</label>
        <select
          id={`${id}-protocol`}
          value={form.protocol}
          onChange={event => change({ protocol: event.target.value as IndexerForm['protocol'] })}
        >
          {PROTOCOLS.map(protocol => (
            <option key={protocol} value={protocol}>
              {t(`indexer.protocol.${protocol}`)}
            </option>
          ))}
        </select>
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
          placeholder="https://"
          aria-describedby={`${id}-url-hint`}
          value={form.url}
          onChange={event => change({ url: event.target.value })}
        />
        <p id={`${id}-url-hint`} className="meta">
          {t('settings.indexers.url.hint')}
        </p>
      </div>
      <div className="field">
        <label htmlFor={`${id}-key`}>{t('settings.indexers.key')}</label>
        <input
          id={`${id}-key`}
          type="password"
          maxLength={500}
          spellCheck={false}
          autoComplete="off"
          disabled={form.removeKey}
          placeholder={hasKey ? t('settings.indexers.key.kept') : ''}
          aria-describedby={`${id}-key-hint`}
          value={form.apiKey}
          onChange={event => change({ apiKey: event.target.value })}
        />
        <p id={`${id}-key-hint`} className="meta">
          {t('settings.indexers.key.hint')}
        </p>
        {hasKey && (
          <span className="checks">
            <label>
              <input
                type="checkbox"
                checked={form.removeKey}
                onChange={event => change({ removeKey: event.target.checked, apiKey: '' })}
              />
              {t('settings.indexers.key.remove')}
            </label>
          </span>
        )}
      </div>
      <span className="checks">
        <label>
          <input type="checkbox" checked={form.enabled} onChange={event => change({ enabled: event.target.checked })} />
          {t('settings.indexers.enable')}
        </label>
      </span>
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
          {t('settings.indexers.priority.hint')}
        </p>
      </div>
      <fieldset>
        <legend>{t('settings.indexers.limits')}</legend>
        <p className="meta">{t('settings.indexers.limits.hint')}</p>
        <div className="field">
          <label htmlFor={`${id}-daily`}>{t('settings.indexers.limits.daily')}</label>
          <input
            id={`${id}-daily`}
            type="number"
            step={1}
            min={0}
            max={100000}
            value={form.dailyLimit}
            onChange={event => change({ dailyLimit: event.target.value })}
          />
        </div>
        <div className="field">
          <label htmlFor={`${id}-interval`}>{t('settings.indexers.limits.interval')}</label>
          <input
            id={`${id}-interval`}
            type="number"
            step={1}
            min={0}
            max={3600}
            value={form.minIntervalSeconds}
            onChange={event => change({ minIntervalSeconds: event.target.value })}
          />
        </div>
      </fieldset>
      <fieldset>
        <legend>{t('settings.indexers.multi')}</legend>
        <p className="meta">{t('settings.indexers.multi.hint')}</p>
        <span className="checks languages">
          {LANGUAGES.map(code => (
            <label key={code}>
              <input
                type="checkbox"
                checked={form.multiLanguages.includes(code)}
                onChange={event =>
                  change({
                    multiLanguages: event.target.checked
                      ? [...form.multiLanguages, code]
                      : form.multiLanguages.filter(other => other !== code),
                  })
                }
              />
              {languageName(code)}
            </label>
          ))}
        </span>
      </fieldset>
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
