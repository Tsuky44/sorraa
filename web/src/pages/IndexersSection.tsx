import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'

import {
  type HealthIssue,
  type Indexer,
  type IndexerDraft,
  type IndexerTest,
  addIndexer,
  getSystemHealth,
  listIndexers,
  removeIndexer,
  replaceIndexer,
  testIndexer,
  testIndexerSettings,
} from '../api/client'
import { type TestOutcome, connectionTone, issueOf } from '../connections'
import { fill } from '../decision'
import { formatDateTime, t } from '../i18n'
import { type IndexerForm, callsText, draftOf, formOf, indexerTestText } from '../indexers'
import { LANGUAGES, languageName } from '../languages'
import { HEALTH_REFRESH, SYSTEM_HEALTH, describe } from '../visibility'
import { EditorDialog, EnabledSwitch, KindPicker, RowActions, RowNote, SectionHead, TonePill, useRowTests } from './ConnectionParts'
import { problemText } from './problem'

/** The query key of the indexers, shared by every screen that lists them. */
export const INDEXERS = ['indexers'] as const

type Protocol = Indexer['protocol']

const PROTOCOLS = ['newznab', 'torznab'] as const satisfies readonly Protocol[]

/** What is open over the list: the choice of a protocol, or the settings of an indexer. */
type Open = { step: 'pick' } | { step: 'edit'; indexer: Indexer | null; protocol: Protocol } | null

function outcomeOf(test: IndexerTest, name: string): TestOutcome {
  return { ok: test.ok, text: indexerTestText(test, name) }
}

/** What keeps an indexer from being asked, when something does. */
function problemOf(indexer: Indexer, issue: HealthIssue | undefined): string | undefined {
  if (!indexer.enabled) return undefined
  if (indexer.limitedUntil !== undefined) return fill(t('settings.indexers.limited'), { until: formatDateTime(indexer.limitedUntil) })
  if (issue === undefined) return undefined

  return fill(t('connection.since'), { since: formatDateTime(issue.since), what: describe('connection.issue', issue.code) })
}

export function IndexersSection() {
  const queryClient = useQueryClient()
  const indexers = useQuery({ queryKey: INDEXERS, queryFn: listIndexers })
  const health = useQuery({ queryKey: SYSTEM_HEALTH, queryFn: getSystemHealth, refetchInterval: HEALTH_REFRESH })
  const [open, setOpen] = useState<Open>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: INDEXERS })
  // A test is counted against the limits of the indexer: the list shows it.
  const tests = useRowTests(async (indexer: Indexer) => outcomeOf(await testIndexer(indexer.id), indexer.name), refresh)
  const toggle = useMutation({
    mutationFn: (indexer: Indexer) =>
      replaceIndexer({ indexerId: indexer.id, draft: { ...draftOf(formOf(indexer)), enabled: !indexer.enabled } }),
    onSuccess: refresh,
  })
  const failure = indexers.error ?? toggle.error ?? tests.error

  return (
    <section aria-labelledby="indexers-title">
      <SectionHead
        id="indexers-title"
        title={t('settings.indexers.title')}
        hint={t('settings.indexers.hint')}
        add={t('settings.indexers.add')}
        onAdd={() => setOpen({ step: 'pick' })}
      />
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {indexers.data?.length === 0 && <p className="empty">{t('settings.indexers.none')}</p>}
      {indexers.data !== undefined && indexers.data.length > 0 && (
        <div className="table-wrap">
          <table className="connections">
            <thead>
              <tr>
                <th scope="col" className="narrow">
                  {t('connection.enabled')}
                </th>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.indexers.state')}</th>
                <th scope="col">{t('settings.indexers.protocol')}</th>
                <th scope="col" className="numeric">
                  {t('settings.indexers.priority')}
                </th>
                <th scope="col" className="numeric">
                  {t('settings.indexers.calls')}
                </th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('connection.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {indexers.data.map(indexer => {
                const outcome = tests.outcomes[indexer.id]
                const issue = issueOf(health.data?.issues, 'indexer', indexer.id)
                const tone = connectionTone({ watched: true, enabled: indexer.enabled, limitedUntil: indexer.limitedUntil, issue, outcome })

                return (
                  <tr key={indexer.id} data-off={!indexer.enabled}>
                    <td className="narrow">
                      <EnabledSwitch
                        checked={indexer.enabled}
                        label={`${t('settings.indexers.enable')} : ${indexer.name}`}
                        disabled={toggle.isPending && toggle.variables?.id === indexer.id}
                        onChange={() => toggle.mutate(indexer)}
                      />
                    </td>
                    <th scope="row">
                      <span className="row-name">{indexer.name}</span>
                      <RowNote outcome={outcome} problem={problemOf(indexer, issue)} where={indexer.url} />
                    </th>
                    <td>
                      <TonePill tone={tone} />
                    </td>
                    <td>{t(`indexer.protocol.${indexer.protocol}`)}</td>
                    <td className="numeric">{indexer.priority}</td>
                    <td className="numeric">{callsText(indexer)}</td>
                    <td className="narrow">
                      <RowActions
                        name={indexer.name}
                        testing={tests.testing(indexer)}
                        onTest={() => tests.test(indexer)}
                        onEdit={() => setOpen({ step: 'edit', indexer, protocol: indexer.protocol })}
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
          title={t('settings.indexers.add')}
          hint={t('settings.indexers.pick.hint')}
          kinds={PROTOCOLS.map(protocol => ({
            value: protocol,
            label: t(`indexer.protocol.${protocol}`),
            hint: t(`indexer.protocol.${protocol}.hint`),
          }))}
          onPick={protocol => setOpen({ step: 'edit', indexer: null, protocol })}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.step === 'edit' && (
        <IndexerEditor key={open.indexer?.id ?? 'new'} indexer={open.indexer} protocol={open.protocol} onClose={() => setOpen(null)} />
      )}
    </section>
  )
}

function IndexerEditor({ indexer, protocol, onClose }: { indexer: Indexer | null; protocol: Protocol; onClose: () => void }) {
  const [form, setForm] = useState<IndexerForm>(() => (indexer === null ? { ...formOf(null), protocol } : formOf(indexer)))
  const [outcome, setOutcome] = useState<TestOutcome>()
  const id = useId()
  const queryClient = useQueryClient()
  const done = () => {
    onClose()

    return queryClient.invalidateQueries({ queryKey: INDEXERS })
  }
  const save = useMutation({
    mutationFn: (draft: IndexerDraft) => (indexer === null ? addIndexer(draft) : replaceIndexer({ indexerId: indexer.id, draft })),
    onSuccess: done,
  })
  const remove = useMutation({ mutationFn: removeIndexer, onSuccess: done })
  const test = useMutation({
    mutationFn: (draft: IndexerDraft) => testIndexerSettings({ indexerId: indexer?.id, draft }),
    onMutate: () => setOutcome(undefined),
    onSuccess: (result, draft) => {
      setOutcome(outcomeOf(result, draft.name))

      // The test was counted against the limits of the indexer.
      return indexer === null ? undefined : queryClient.invalidateQueries({ queryKey: INDEXERS })
    },
  })
  const change = (patch: Partial<IndexerForm>) => setForm({ ...form, ...patch })
  const hasKey = indexer?.hasApiKey === true

  return (
    <EditorDialog
      title={indexer === null ? t('settings.indexers.new') : fill(t('settings.indexers.edit'), { name: indexer.name })}
      kind={t(`indexer.protocol.${form.protocol}`)}
      draft={form}
      complete={form.name.trim() !== '' && form.url.trim() !== ''}
      saving={save.isPending}
      saveError={save.error}
      test={{ run: () => test.mutate(draftOf(form)), pending: test.isPending, outcome, error: test.error }}
      removal={
        indexer === null
          ? undefined
          : {
              question: fill(t('settings.indexers.remove.question'), { name: indexer.name }),
              run: () => remove.mutate(indexer.id),
              pending: remove.isPending,
              error: remove.error,
            }
      }
      onSave={() => save.mutate(draftOf(form))}
      onClose={onClose}
    >
      <div className="field-pair">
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
            {t('settings.indexers.priority.hint')}
          </p>
        </div>
        <span className="checks field-check">
          <label>
            <input type="checkbox" checked={form.enabled} onChange={event => change({ enabled: event.target.checked })} />
            {t('settings.indexers.enable')}
          </label>
        </span>
      </div>
      <fieldset>
        <legend>{t('settings.indexers.limits')}</legend>
        <p className="meta">{t('settings.indexers.limits.hint')}</p>
        <div className="field-pair">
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
    </EditorDialog>
  )
}
