import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import {
  type CleanupPlan,
  type CleanupRule,
  type CleanupRuleDraft,
  type CleanupRun,
  addCleanupRule,
  listCleanupRules,
  listCleanupRuns,
  listDownloadClients,
  previewCleanupRule,
  removeCleanupRule,
  replaceCleanupRule,
  runCleanupRule,
} from '../api/client'
import { type CleanupForm, cleanupDraftOf, cleanupFormOf, cleanupFormValid, cleanupToggled, everyText, hoursText } from '../cleanup'
import { fill } from '../decision'
import { formatDateTime, lookup, t } from '../i18n'
import { formatSize } from '../search'
import { DOWNLOAD_CLIENTS } from './DownloadClientsSection'
import { problemText } from './problem'

/** The query key of the cleanup rules. */
export const CLEANUP_RULES = ['cleanup-rules'] as const

/** What the editor is open on: a new rule, an existing one, or nothing. */
type Editing = { rule: CleanupRule | null } | null

/** What the section shows under the table, about one rule. */
type Detail =
  | { kind: 'preview'; rule: CleanupRule; plan: CleanupPlan }
  | { kind: 'confirm'; rule: CleanupRule }
  | { kind: 'remove'; rule: CleanupRule }
  | { kind: 'runs'; rule: CleanupRule }
  | null

/** A size, or "0 B" when there is none to write. */
function size(bytes: number): string {
  return formatSize(bytes) || '0 B'
}

function summaryText(rule: CleanupRule): string {
  return fill(t('settings.cleanup.summary'), {
    below: String(rule.freeBelowGB),
    target: String(rule.freeTargetGB),
    age: hoursText(rule.minAgeHours),
    inactive: hoursText(rule.minInactiveHours),
    every: everyText(rule.intervalMinutes),
  })
}

export function CleanupSection() {
  const queryClient = useQueryClient()
  const rules = useQuery({
    queryKey: CLEANUP_RULES,
    queryFn: listCleanupRules,
  })
  const clients = useQuery({
    queryKey: DOWNLOAD_CLIENTS,
    queryFn: listDownloadClients,
  })
  const [editing, setEditing] = useState<Editing>(null)
  const [detail, setDetail] = useState<Detail>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: CLEANUP_RULES })
  const clientName = (id: number) => clients.data?.find(client => client.id === id)?.name ?? String(id)

  const toggle = useMutation({
    mutationFn: (rule: CleanupRule) =>
      replaceCleanupRule({
        cleanupRuleId: rule.id,
        draft: cleanupToggled(rule),
      }),
    onSuccess: refresh,
  })
  const preview = useMutation({
    mutationFn: (rule: CleanupRule) => previewCleanupRule(rule.id).then(plan => ({ rule, plan })),
    onMutate: () => setDetail(null),
    onSuccess: ({ rule, plan }) => setDetail({ kind: 'preview', rule, plan }),
  })
  const run = useMutation({
    mutationFn: (rule: CleanupRule) => runCleanupRule(rule.id).then(() => rule),
    onSuccess: rule => {
      setDetail({ kind: 'runs', rule })
      void queryClient.invalidateQueries({
        queryKey: ['cleanup-runs', rule.id],
      })

      return refresh()
    },
  })
  const remove = useMutation({
    mutationFn: (rule: CleanupRule) => removeCleanupRule(rule.id),
    onSuccess: () => {
      setDetail(null)

      return refresh()
    },
  })
  const failure = rules.error ?? clients.error ?? toggle.error ?? preview.error ?? run.error ?? remove.error

  return (
    <section aria-labelledby="cleanup-title">
      <h2 id="cleanup-title">{t('settings.cleanup.title')}</h2>
      <p className="meta">{t('settings.cleanup.hint')}</p>
      <p className="meta">{t('settings.cleanup.crossseed')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {rules.data?.length === 0 && <p className="empty">{t('settings.cleanup.none')}</p>}
      {rules.data !== undefined && rules.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.indexers.state')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.profiles.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {rules.data.map(rule => (
                <tr key={rule.id}>
                  <th scope="row">
                    {rule.name}
                    <br />
                    <span className="meta">{clientName(rule.downloadClientId)}</span>
                    <br />
                    <span className="meta">{summaryText(rule)}</span>
                  </th>
                  <td>
                    {t(rule.enabled ? 'settings.indexers.enabled' : 'settings.indexers.disabled')}
                    {' · '}
                    <strong>{t(rule.dryRun ? 'settings.cleanup.mode.dry' : 'settings.cleanup.mode.real')}</strong>
                    <br />
                    <span className="meta">
                      {rule.lastRunAt === undefined
                        ? t('settings.cleanup.neverRun')
                        : fill(t('settings.cleanup.lastRun'), {
                            at: formatDateTime(rule.lastRunAt),
                          })}
                    </span>
                  </td>
                  <td className="narrow">
                    <span className="actions">
                      <button
                        type="button"
                        className="quiet"
                        disabled={preview.isPending}
                        aria-label={`${t('settings.cleanup.preview')} : ${rule.name}`}
                        onClick={() => preview.mutate(rule)}
                      >
                        {t('settings.cleanup.preview')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        disabled={run.isPending}
                        aria-label={`${t('settings.cleanup.run')} : ${rule.name}`}
                        onClick={() => (rule.dryRun ? run.mutate(rule) : setDetail({ kind: 'confirm', rule }))}
                      >
                        {t('settings.cleanup.run')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.cleanup.history')} : ${rule.name}`}
                        onClick={() => setDetail({ kind: 'runs', rule })}
                      >
                        {t('settings.cleanup.history')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        disabled={toggle.isPending}
                        aria-label={`${t(rule.enabled ? 'settings.cleanup.disable' : 'settings.cleanup.enable')} : ${rule.name}`}
                        onClick={() => toggle.mutate(rule)}
                      >
                        {t(rule.enabled ? 'settings.cleanup.disable' : 'settings.cleanup.enable')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.profiles.edit')} : ${rule.name}`}
                        onClick={() => setEditing({ rule })}
                      >
                        {t('settings.profiles.edit')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.folders.remove')} : ${rule.name}`}
                        onClick={() => setDetail({ kind: 'remove', rule })}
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
      <p role="status">{preview.isPending || run.isPending ? t('settings.cleanup.working') : ''}</p>
      {detail?.kind === 'preview' && <PlanView rule={detail.rule} plan={detail.plan} />}
      {detail?.kind === 'confirm' && (
        <section className="summary" aria-labelledby="cleanup-run-title">
          <h3 id="cleanup-run-title">{fill(t('settings.cleanup.run.title'), { name: detail.rule.name })}</h3>
          <p className="meta">{t('settings.cleanup.run.hint')}</p>
          <div className="toolbar">
            <button type="button" className="danger" disabled={run.isPending} onClick={() => run.mutate(detail.rule)}>
              {run.isPending ? t('settings.cleanup.working') : t('settings.cleanup.run.confirm')}
            </button>
            <button type="button" className="quiet" disabled={run.isPending} onClick={() => setDetail(null)}>
              {t('settings.profiles.cancel')}
            </button>
          </div>
        </section>
      )}
      {detail?.kind === 'remove' && (
        <section className="summary" aria-labelledby="cleanup-remove-title">
          <h3 id="cleanup-remove-title">
            {fill(t('settings.cleanup.remove.title'), {
              name: detail.rule.name,
            })}
          </h3>
          <p className="meta">{t('settings.cleanup.remove.hint')}</p>
          <div className="toolbar">
            <button type="button" className="danger" disabled={remove.isPending} onClick={() => remove.mutate(detail.rule)}>
              {remove.isPending ? t('media.remove.pending') : t('settings.cleanup.remove.confirm')}
            </button>
            <button type="button" className="quiet" disabled={remove.isPending} onClick={() => setDetail(null)}>
              {t('settings.profiles.cancel')}
            </button>
          </div>
        </section>
      )}
      {detail?.kind === 'runs' && <RunsView rule={detail.rule} />}
      {editing === null ? (
        <p>
          <button type="button" disabled={clients.data?.length === 0} onClick={() => setEditing({ rule: null })}>
            {t('settings.cleanup.add')}
          </button>
          {clients.data?.length === 0 && <span className="meta"> {t('settings.cleanup.noclient')}</span>}
        </p>
      ) : (
        <CleanupEditor
          key={editing.rule?.id ?? 'new'}
          rule={editing.rule}
          clientIds={
            clients.data?.map(client => ({
              id: client.id,
              name: client.name,
            })) ?? []
          }
          onClose={() => setEditing(null)}
        />
      )}
    </section>
  )
}

/** What a rule decided, group by group, and why the rest stays. */
function PlanView({ rule, plan }: { rule: CleanupRule; plan: CleanupPlan }) {
  return (
    <section className="summary" aria-labelledby="cleanup-plan-title">
      <h3 id="cleanup-plan-title">{fill(t('settings.cleanup.preview.title'), { name: rule.name })}</h3>
      <p className="meta">
        {fill(t('settings.cleanup.plan.free'), {
          free: size(plan.freeBytes),
          below: size(plan.belowBytes),
          target: size(plan.targetBytes),
        })}
      </p>
      {!plan.triggered && <p>{t('settings.cleanup.plan.enough')}</p>}
      {plan.triggered && plan.items.length === 0 && <p>{t('settings.cleanup.plan.nothing')}</p>}
      {plan.items.length > 0 && (
        <>
          <p>
            {fill(t('settings.cleanup.plan.items'), {
              count: String(plan.items.length),
              size: size(plan.freedBytes),
            })}
          </p>
          <ul>
            {plan.items.map(item => (
              <li key={item.hashes[0]}>
                {item.name} <span className="meta">{size(item.size)}</span>
                {item.crossSeeds > 0 && (
                  <span className="meta">
                    {' '}
                    ·{' '}
                    {fill(t('settings.cleanup.plan.crossSeeds'), {
                      count: String(item.crossSeeds),
                    })}
                  </span>
                )}
              </li>
            ))}
          </ul>
          <p className="meta">{t(plan.reached ? 'settings.cleanup.plan.reached' : 'settings.cleanup.plan.short')}</p>
        </>
      )}
      {plan.skipped.length > 0 && (
        <>
          <p className="meta">{t('settings.cleanup.plan.skipped')}</p>
          <ul>
            {plan.skipped.map(skip => (
              <li key={skip.reason} className="meta">
                {lookup(`settings.cleanup.skip.${skip.reason}`) ?? skip.reason} : {skip.count}
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  )
}

/** One run, as a line. */
function runText(run: CleanupRun): string {
  const mode = t(run.dryRun ? 'settings.cleanup.run.dry' : 'settings.cleanup.run.real')
  const result =
    run.error !== undefined
      ? fill(t('settings.cleanup.run.error'), { error: run.error })
      : run.triggered
        ? fill(t('settings.cleanup.run.result'), {
            count: String(run.items.length),
            size: size(run.freedBytes),
          })
        : t('settings.cleanup.run.untriggered')

  return `${formatDateTime(run.ranAt)} · ${mode} · ${result}`
}

/** The latest runs of a rule, with what each one removed. */
function RunsView({ rule }: { rule: CleanupRule }) {
  const runs = useQuery({
    queryKey: ['cleanup-runs', rule.id],
    queryFn: () => listCleanupRuns(rule.id),
  })

  return (
    <section className="summary" aria-labelledby="cleanup-runs-title">
      <h3 id="cleanup-runs-title">{fill(t('settings.cleanup.runs.title'), { name: rule.name })}</h3>
      <p role="alert" className="error">
        {runs.error === null ? '' : problemText(runs.error)}
      </p>
      {runs.data?.length === 0 && <p className="empty">{t('settings.cleanup.runs.none')}</p>}
      {runs.data !== undefined && runs.data.length > 0 && (
        <ul>
          {runs.data.map(run => (
            <li key={run.id}>
              {runText(run)}
              {run.items.length > 0 && (
                <ul>
                  {run.items.map(item => (
                    <li key={item.hashes[0]} className="meta">
                      {item.name} · {size(item.size)}
                      {item.crossSeeds > 0 && ` · ${fill(t('settings.cleanup.plan.crossSeeds'), { count: String(item.crossSeeds) })}`}
                    </li>
                  ))}
                </ul>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function CleanupEditor({
  rule,
  clientIds,
  onClose,
}: {
  rule: CleanupRule | null
  clientIds: readonly { id: number; name: string }[]
  onClose: () => void
}) {
  const [form, setForm] = useState<CleanupForm>(() => cleanupFormOf(rule, clientIds[0]?.id))
  const id = useId()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (draft: CleanupRuleDraft) =>
      rule === null ? addCleanupRule(draft) : replaceCleanupRule({ cleanupRuleId: rule.id, draft }),
    onSuccess: () => {
      onClose()

      return queryClient.invalidateQueries({ queryKey: CLEANUP_RULES })
    },
  })
  const change = (patch: Partial<CleanupForm>) => setForm({ ...form, ...patch })

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate(cleanupDraftOf(form))
  }

  const number = (
    key: 'everyHours' | 'freeBelowGB' | 'freeTargetGB' | 'minAgeDays' | 'minInactiveDays',
    label: Parameters<typeof t>[0],
    step: string,
  ) => (
    <div className="field">
      <label htmlFor={`${id}-${key}`}>{t(label)}</label>
      <input
        id={`${id}-${key}`}
        type="number"
        required
        min="0"
        step={step}
        inputMode="decimal"
        value={form[key]}
        onChange={event => change({ [key]: event.target.value })}
      />
    </div>
  )

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.cleanup.editing')}>
      <div className="field">
        <label htmlFor={`${id}-name`}>{t('settings.profiles.name')}</label>
        <input
          id={`${id}-name`}
          type="text"
          required
          maxLength={100}
          autoComplete="off"
          placeholder="Seedbox"
          value={form.name}
          onChange={event => change({ name: event.target.value })}
        />
      </div>
      <div className="field">
        <label htmlFor={`${id}-client`}>{t('settings.cleanup.client')}</label>
        <select id={`${id}-client`} value={form.downloadClientId} onChange={event => change({ downloadClientId: event.target.value })}>
          {clientIds.map(client => (
            <option key={client.id} value={String(client.id)}>
              {client.name}
            </option>
          ))}
        </select>
      </div>
      {number('freeBelowGB', 'settings.cleanup.below', '1')}
      {number('freeTargetGB', 'settings.cleanup.target', '1')}
      {number('minAgeDays', 'settings.cleanup.age', 'any')}
      {number('minInactiveDays', 'settings.cleanup.inactive', 'any')}
      {number('everyHours', 'settings.cleanup.every', 'any')}
      <div className="field">
        <label htmlFor={`${id}-tag`}>{t('settings.cleanup.crossSeedTag')}</label>
        <input
          id={`${id}-tag`}
          type="text"
          maxLength={100}
          spellCheck={false}
          autoComplete="off"
          aria-describedby={`${id}-tag-hint`}
          value={form.crossSeedTag}
          onChange={event => change({ crossSeedTag: event.target.value })}
        />
        <p id={`${id}-tag-hint`} className="meta">
          {t('settings.cleanup.crossSeedTag.hint')}
        </p>
      </div>
      <div className="field">
        <label htmlFor={`${id}-categories`}>{t('settings.cleanup.categories')}</label>
        <input
          id={`${id}-categories`}
          type="text"
          spellCheck={false}
          autoComplete="off"
          aria-describedby={`${id}-categories-hint`}
          value={form.categories}
          onChange={event => change({ categories: event.target.value })}
        />
        <p id={`${id}-categories-hint`} className="meta">
          {t('settings.cleanup.categories.hint')}
        </p>
      </div>
      <div className="field">
        <label htmlFor={`${id}-keep`}>{t('settings.cleanup.keepTags')}</label>
        <input
          id={`${id}-keep`}
          type="text"
          spellCheck={false}
          autoComplete="off"
          aria-describedby={`${id}-keep-hint`}
          value={form.keepTags}
          onChange={event => change({ keepTags: event.target.value })}
        />
        <p id={`${id}-keep-hint`} className="meta">
          {t('settings.cleanup.keepTags.hint')}
        </p>
      </div>
      <span className="checks">
        <label>
          <input type="checkbox" checked={form.enabled} onChange={event => change({ enabled: event.target.checked })} />
          {t('settings.cleanup.enabled')}
        </label>
        <label>
          <input type="checkbox" checked={form.dryRun} onChange={event => change({ dryRun: event.target.checked })} />
          {t('settings.cleanup.dryRun')}
        </label>
      </span>
      <p className="meta">{t('settings.cleanup.dryRun.hint')}</p>
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ''}
      </p>
      <div className="actions">
        <button type="submit" disabled={!cleanupFormValid(form) || save.isPending}>
          {t('settings.profiles.save')}
        </button>
        <button type="button" className="quiet" onClick={onClose}>
          {t('settings.profiles.cancel')}
        </button>
      </div>
    </form>
  )
}
