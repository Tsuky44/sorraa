import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import {
  type LibraryRenameItem,
  type LibraryRenameRun,
  type MediaKind,
  type RenameRunStep,
  type RenameStatus,
  getImportSettings,
  getLatestLibraryRename,
  startLibraryRename,
  stopLibraryRename,
} from '../api/client'
import { fill } from '../decision'
import { language, plural, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { Page } from '../layout/Layout'
import { LIBRARY } from '../library'
import { formatDuration, percent } from '../search'
import { type RenameFilter, filterRenameItems, renameItemKey, renameRunRemaining, renameRunShare } from '../tidy'
import { SYSTEM_HEALTH } from '../visibility'
import { problemText } from './problem'
import { TidySection } from './TidySection'

const TABS = ['tidy', 'rename'] as const
type Tab = (typeof TABS)[number]

const RENAME_STATUSES = ['ready', 'conflict', 'missing', 'renamed', 'failed'] as const satisfies readonly RenameStatus[]
/** The rename run started last, wherever it was started (ADR 0073). */
const RENAME_RUN = ['library', 'rename-run'] as const
/** How often a running rename run is read again, in milliseconds. */
const RENAME_RUN_REFRESH = 1000
const NO_KEYS: ReadonlySet<string> = new Set()
const counted = new Intl.NumberFormat(language)

/** Library cleanup (duplicates, unused files) and bulk renaming with verification. */
export function MaintenancePage() {
  const [params, setParams] = useSearchParams()
  const askedTab = params.get('tab')
  const tab: Tab = askedTab === 'rename' ? 'rename' : 'tidy'
  const mediaParam = params.get('mediaId')
  const initialMediaId = mediaParam !== null && Number(mediaParam) > 0 ? Number(mediaParam) : undefined

  return (
    <Page title={t('maintenance.title')}>
      <nav className="tabs" aria-label={t('maintenance.tabs')}>
        {TABS.map(name => (
          <button
            key={name}
            type="button"
            className="tab"
            aria-current={tab === name ? 'page' : undefined}
            onClick={() => setParams(name === 'tidy' ? {} : { tab: name }, { replace: true })}
          >
            <Icon name={name === 'tidy' ? 'tidy' : 'rename'} size={16} />
            {t(`maintenance.tab.${name}`)}
          </button>
        ))}
      </nav>
      <div hidden={tab !== 'tidy'}>
        <TidySection />
      </div>
      <div hidden={tab !== 'rename'}>
        <RenameSection initialMediaId={initialMediaId} onClearMedia={() => setParams({ tab: 'rename' }, { replace: true })} />
      </div>
    </Page>
  )
}

function RenameSection({ initialMediaId, onClearMedia }: { initialMediaId?: number; onClearMedia: () => void }) {
  const queryClient = useQueryClient()
  const settings = useQuery({ queryKey: ['settings', 'import'], queryFn: getImportSettings })
  const [kind, setKind] = useState<'all' | MediaKind>('all')
  const [statusFilter, setStatusFilter] = useState<RenameFilter>('all')
  const [query, setQuery] = useState('')
  // The files picked by hand, for the run they were picked in; a run that
  // ended without them picks every file ready.
  const [picked, setPicked] = useState<{ runId: number; keys: ReadonlySet<string> }>()
  const [confirming, setConfirming] = useState(false)
  const [hidden, setHidden] = useState<number>()
  const searchId = useId()

  // The run started last, here, elsewhere or before the page was left:
  // read again while it runs, so that coming back shows it where it is.
  const latest = useQuery({
    queryKey: RENAME_RUN,
    queryFn: getLatestLibraryRename,
    refetchInterval: query => (query.state.data?.status === 'running' ? RENAME_RUN_REFRESH : false),
  })
  const start = useMutation({
    mutationFn: startLibraryRename,
    onSuccess: data => {
      queryClient.setQueryData(RENAME_RUN, data)
      setConfirming(false)
      setHidden(undefined)
    },
  })

  // Stopping finishes the file being renamed; the run then ends as stopped.
  const stop = useMutation({
    mutationFn: stopLibraryRename,
    onSuccess: data => queryClient.setQueryData(RENAME_RUN, data),
  })

  useEffect(() => {
    if (initialMediaId !== undefined) {
      start.mutate({ apply: false, mediaId: initialMediaId })
    }
    // Run once when arriving with ?mediaId=...
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialMediaId])

  const run = latest.data !== null && latest.data !== undefined && latest.data.id !== hidden ? latest.data : undefined
  const running = start.isPending || run?.status === 'running'
  const report = run !== undefined && run.status !== 'running' ? run.report : undefined
  // A run that renamed files changes the library and what its health says.
  const appliedEnded = run !== undefined && run.apply && run.status !== 'running' ? run.id : undefined
  useEffect(() => {
    if (appliedEnded === undefined) return
    void queryClient.invalidateQueries({ queryKey: LIBRARY })
    void queryClient.invalidateQueries({ queryKey: SYSTEM_HEALTH })
  }, [appliedEnded, queryClient])

  const readyKeys = useMemo(
    () => new Set((report?.items ?? []).filter(item => item.status === 'ready').map(item => renameItemKey(item))),
    [report],
  )
  const selected = run === undefined || report === undefined ? NO_KEYS : picked?.runId === run.id ? picked.keys : readyKeys

  const naming = report?.naming ?? settings.data?.naming
  const visible = report === undefined ? [] : filterRenameItems(report.items, statusFilter, query)
  const readyVisible = visible.filter(item => item.status === 'ready')
  const allReadySelected = readyVisible.length > 0 && readyVisible.every(item => selected.has(renameItemKey(item)))
  const selectedTargets =
    report === undefined
      ? []
      : report.items
          .filter(item => item.status === 'ready' && selected.has(renameItemKey(item)))
          .map(item => ({ rootFolderId: item.rootFolderId, from: item.from }))

  function runPreview() {
    start.mutate({
      apply: false,
      ...(initialMediaId !== undefined ? { mediaId: initialMediaId } : kind === 'all' ? {} : { kind }),
    })
  }

  function runApply() {
    if (selectedTargets.length === 0) return
    start.mutate({
      apply: true,
      ...(initialMediaId !== undefined ? { mediaId: initialMediaId } : kind === 'all' ? {} : { kind }),
      targets: selectedTargets,
    })
  }

  function pick(keys: ReadonlySet<string>) {
    if (run === undefined) return
    setPicked({ runId: run.id, keys })
    setConfirming(false)
  }

  function toggleOne(item: LibraryRenameItem) {
    const key = renameItemKey(item)
    const next = new Set(selected)
    if (next.has(key)) next.delete(key)
    else next.add(key)
    pick(next)
  }

  function toggleVisible() {
    const next = new Set(selected)
    for (const item of readyVisible) {
      if (allReadySelected) next.delete(renameItemKey(item))
      else next.add(renameItemKey(item))
    }
    pick(next)
  }

  return (
    <section aria-labelledby="rename-title">
      <div className="toolbar">
        <div>
          <h2 id="rename-title">{t('rename.title')}</h2>
          <p className="meta">{t('rename.hint')}</p>
        </div>
        <span className="spacer" />
        <Link to="/settings/import" className="button quiet">
          {t('rename.editTemplates')}
        </Link>
        <button type="button" disabled={running} onClick={runPreview}>
          <Icon name="search" size={16} />
          {running && !(run?.apply ?? start.variables?.apply ?? false) ? t('rename.previewing') : t('rename.preview')}
        </button>
      </div>

      {initialMediaId !== undefined && (
        <p className="notice">
          {fill(t('rename.scopedMedia'), { id: String(initialMediaId) })}{' '}
          <button
            type="button"
            className="quiet"
            onClick={() => {
              onClearMedia()
              if (run !== undefined && !running) setHidden(run.id)
            }}
          >
            {t('rename.scopeAll')}
          </button>
        </p>
      )}

      {naming !== undefined && (
        <dl className="examples" style={{ marginBottom: '1rem' }}>
          <dt>{t('settings.naming.movieFolder')}</dt>
          <dd className="path">{naming.movieFolder === undefined || naming.movieFolder === '' ? '—' : naming.movieFolder}</dd>
          <dt>{t('settings.naming.movieFile')}</dt>
          <dd className="path">{naming.movieFile}</dd>
          <dt>{t('settings.naming.seriesFolder')}</dt>
          <dd className="path">{naming.seriesFolder}</dd>
          <dt>{t('settings.naming.episodeFile')}</dt>
          <dd className="path">{naming.episodeFile}</dd>
        </dl>
      )}

      {initialMediaId === undefined && (
        <div className="toolbar" style={{ marginBottom: '0.75rem' }}>
          <div className="segmented" role="group" aria-label={t('library.filter.label')}>
            {(['all', 'movie', 'series'] as const).map(option => (
              <button key={option} type="button" aria-pressed={kind === option} onClick={() => setKind(option)}>
                {t(`library.filter.${option}`)}
              </button>
            ))}
          </div>
        </div>
      )}

      <p role="alert" className="error">
        {start.isError
          ? problemText(start.error)
          : stop.isError
            ? problemText(stop.error)
            : run?.status === 'failed'
              ? fill(t('rename.progress.failed'), { error: run.error ?? '' })
              : ''}
      </p>

      {run?.status === 'running' && (
        <RenameProgress run={run} stopping={run.stopping || stop.isPending} onStop={() => stop.mutate(run.id)} />
      )}

      {run?.status === 'stopped' && (
        <p role="status" className="notice">
          {report !== undefined && report.applied
            ? fill(t('rename.stopped.summary'), { renamed: String(report.renamed), failed: String(report.failed) })
            : t(run.apply ? 'rename.stopped.before' : 'rename.stopped.preview')}
        </p>
      )}

      {run === undefined && !running && <p className="empty">{t('rename.empty.unscanned')}</p>}

      {report !== undefined && (
        <>
          {report.applied && run?.status === 'done' && (
            <p role="status" className="notice">
              {fill(t('rename.applied.summary'), {
                renamed: String(report.renamed),
                failed: String(report.failed),
              })}
            </p>
          )}

          <p className="facts">
            <span className="chip">{fill(t('rename.stats.scanned'), { count: String(report.filesScanned) })}</span>
            <span className="chip">{fill(t('rename.stats.unchanged'), { count: String(report.unchanged) })}</span>
            <span className="chip">{fill(t('rename.stats.ready'), { count: String(report.ready) })}</span>
            {report.conflicts > 0 && (
              <span className="chip">{fill(t('rename.stats.conflicts'), { count: String(report.conflicts) })}</span>
            )}
            {report.missing > 0 && (
              <span className="chip">{fill(t('rename.stats.missing'), { count: String(report.missing) })}</span>
            )}
          </p>

          {report.skippedRoots.length > 0 && (
            <p className="meta">{fill(t('health.rescan.skipped'), { roots: report.skippedRoots.join(', ') })}</p>
          )}
          {report.truncated && <p className="meta">{t('rename.truncated')}</p>}

          {report.items.length === 0 ? (
            <p className="empty">{t('rename.none')}</p>
          ) : (
            <>
              <div className="toolbar" style={{ marginBottom: '0.75rem' }}>
                <div className="segmented" role="group" aria-label={t('rename.filter.status')}>
                  <button type="button" aria-pressed={statusFilter === 'all'} onClick={() => setStatusFilter('all')}>
                    {`${t('tidy.filter.all')} (${report.items.length})`}
                  </button>
                  {RENAME_STATUSES.map(st => {
                    const count = report.items.filter(item => item.status === st).length
                    if (count === 0) return null

                    return (
                      <button key={st} type="button" aria-pressed={statusFilter === st} onClick={() => setStatusFilter(st)}>
                        {`${t(`rename.status.${st}`)} (${count})`}
                      </button>
                    )
                  })}
                </div>
                <label htmlFor={searchId} className="visually-hidden">
                  {t('rename.filter.search')}
                </label>
                <input
                  id={searchId}
                  type="search"
                  placeholder={t('rename.filter.search')}
                  value={query}
                  onChange={event => setQuery(event.target.value)}
                />
                <span className="spacer" />
                {!report.applied && report.ready > 0 && (
                  confirming ? (
                    <div className="actions">
                      <span className="meta">
                        {fill(t('rename.confirm.text'), {
                          count: String(selectedTargets.length),
                          noun: plural(selectedTargets.length, 'rename.file'),
                        })}
                      </span>
                      <button type="button" disabled={running} onClick={runApply}>
                        {running ? t('rename.applying') : t('rename.confirm.button')}
                      </button>
                      <button type="button" className="quiet" disabled={running} onClick={() => setConfirming(false)}>
                        {t('media.remove.cancel')}
                      </button>
                    </div>
                  ) : (
                    <button
                      type="button"
                      disabled={selectedTargets.length === 0 || running}
                      onClick={() => setConfirming(true)}
                    >
                      <Icon name="rename" size={16} />
                      {fill(t('rename.apply.button'), { count: String(selectedTargets.length) })}
                    </button>
                  )
                )}
              </div>

              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      {!report.applied && (
                        <th scope="col" className="narrow">
                          <input
                            type="checkbox"
                            aria-label={t('rename.select.all')}
                            checked={allReadySelected}
                            disabled={readyVisible.length === 0}
                            onChange={toggleVisible}
                          />
                        </th>
                      )}
                      <th scope="col">{t('library.column.title')}</th>
                      <th scope="col">{t('rename.column.from')}</th>
                      <th scope="col">{t('rename.column.to')}</th>
                      <th scope="col">{t('media.column.status')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {visible.map(item => {
                      const key = renameItemKey(item)

                      return (
                        <tr key={key}>
                          {!report.applied && (
                            <td className="narrow">
                              <input
                                type="checkbox"
                                aria-label={item.from}
                                disabled={item.status !== 'ready'}
                                checked={item.status === 'ready' && selected.has(key)}
                                onChange={() => toggleOne(item)}
                              />
                            </td>
                          )}
                          <th scope="row">
                            <Link to={`/media/${item.mediaId}`}>{item.mediaTitle}</Link>
                            <div className="meta">{t(`library.kind.${item.mediaKind}`)}</div>
                          </th>
                          <td className="path">{item.from}</td>
                          <td className="path">{item.to}</td>
                          <td>
                            <span className="status" data-severity={renameSeverity(item.status)}>
                              {t(`rename.status.${item.status}`)}
                            </span>
                            {item.reason !== undefined && item.reason !== '' && (
                              <div className="meta">{renameReasonText(item.reason)}</div>
                            )}
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </>
      )}
    </section>
  )
}

/** How far a rename run has come: its step, a share of it, the file being renamed and the last ones done (ADR 0073). */
function RenameProgress({ run, stopping, onStop }: { run: LibraryRenameRun; stopping: boolean; onStop: () => void }) {
  const steps: readonly RenameRunStep[] = run.apply ? ['library', 'check', 'rename'] : ['library', 'check']
  const reached = steps.indexOf(run.step)
  const share = renameRunShare(run)
  const remaining = renameRunRemaining(run)

  return (
    <section className="tidy-scan rename-run" aria-label={t('rename.progress.label')}>
      <div className="tidy-scan-head">
        <strong>{t(`rename.step.${run.step}`)}</strong>
        <span className="ratio">{fill(t('rename.progress.since'), { duration: formatDuration(run.durationMs / 1000) })}</span>
        {remaining !== undefined && (
          <span className="ratio">{fill(t('rename.progress.remaining'), { duration: formatDuration(remaining) })}</span>
        )}
        <button type="button" className="quiet rename-run-stop" disabled={stopping} onClick={onStop}>
          <Icon name="close" size={16} />
          {stopping ? t('rename.stopping') : t('rename.stop')}
        </button>
      </div>
      {stopping && <p className="meta">{t('rename.stopping.hint')}</p>}
      <ol className="tidy-steps">
        {steps.map((step, at) => (
          <li key={step} data-state={at < reached ? 'done' : at === reached ? 'now' : 'later'}>
            {at < reached && <Icon name="check" size={12} />}
            {t(`rename.step.${step}`)}
          </li>
        ))}
      </ol>
      <div className="tidy-scan-overall">
        <span
          className="bar"
          data-running="true"
          role="progressbar"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.floor(share * 100)}
          aria-valuetext={percent(share)}
        >
          <span style={{ width: `${share * 100}%` }} />
        </span>
        <span className="ratio">
          {`${fill(t(`rename.progress.${run.step}`), { done: counted.format(run.done), total: counted.format(run.total) })} · ${percent(share)}`}
        </span>
      </div>
      {run.step === 'rename' && (
        <p className="facts rename-run-counts">
          <span className="chip">{fill(t('rename.progress.renamed'), { count: counted.format(run.renamed) })}</span>
          {run.failed > 0 && <span className="chip">{fill(t('rename.progress.failedCount'), { count: counted.format(run.failed) })}</span>}
        </p>
      )}
      {run.current !== undefined && (
        <div className="rename-run-current">
          <span className="meta">{t('rename.progress.current')}</span> <strong>{run.current.mediaTitle}</strong>
          <div className="path" title={run.current.from}>
            {run.current.from}
          </div>
          <div className="path" title={run.current.to}>
            {`→ ${run.current.to}`}
          </div>
        </div>
      )}
      {run.recent.length > 0 && (
        <>
          <h3 className="rename-run-title">{t('rename.progress.history')}</h3>
          <ol className="rename-history">
            {run.recent.map(item => (
              <li key={renameItemKey(item)}>
                <span className="status" data-severity={renameSeverity(item.status)}>
                  {t(`rename.status.${item.status}`)}
                </span>
                <Link to={`/media/${item.mediaId}`} className="rename-history-title" title={item.mediaTitle}>
                  {item.mediaTitle}
                </Link>
                <span className="path" title={`${item.from} → ${item.to}`}>
                  {item.to}
                </span>
                {item.reason !== undefined && item.reason !== '' && <span className="meta rename-history-reason">{renameReasonText(item.reason)}</span>}
              </li>
            ))}
          </ol>
        </>
      )}
    </section>
  )
}

function renameSeverity(status: RenameStatus): 'info' | 'warning' | 'error' | undefined {
  if (status === 'conflict' || status === 'missing') return 'warning'
  if (status === 'failed') return 'error'
  if (status === 'renamed') return 'info'

  return undefined
}

function renameReasonText(reason: string): string {
  if (reason === 'destination_exists' || reason === 'collision' || reason === 'source_missing') {
    return t(`rename.reason.${reason}`)
  }

  return reason
}
