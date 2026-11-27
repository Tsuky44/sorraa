import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import {
  type LibraryRenameItem,
  type LibraryRenameReport,
  type LibraryTidyDeleteReport,
  type LibraryTidyItem,
  type LibraryTidyReport,
  type LibraryTidyScan,
  type MediaKind,
  type RenameStatus,
  type TidyCategory,
  type TidyScanEvery,
  type TidyScanStep,
  deleteLibraryTidyItems,
  getImportSettings,
  getLatestLibraryTidyScan,
  getLibraryTidySchedule,
  renameLibrary,
  scanLibraryTidy,
  setLibraryTidySchedule,
} from '../api/client'
import { fill } from '../decision'
import { formatDateTime, language, plural, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { Page } from '../layout/Layout'
import { LIBRARY } from '../library'
import { formatDuration, formatSize, percent } from '../search'
import {
  type RenameFilter,
  type TidyFilter,
  filterRenameItems,
  filterTidyItems,
  foundCategories,
  renameItemKey,
  scanFolders,
  scanShare,
  selectedTidyBytes,
  tidyItemKey,
} from '../tidy'
import { SYSTEM_HEALTH } from '../visibility'
import { problemText } from './problem'

const TABS = ['tidy', 'rename'] as const
type Tab = (typeof TABS)[number]

const TIDY_CATEGORIES = ['duplicate', 'identical_quality', 'sample', 'extra', 'orphan', 'empty_dir'] as const satisfies readonly TidyCategory[]
const TIDY_STEPS = ['library', 'folders', 'classify'] as const satisfies readonly TidyScanStep[]
const TIDY_EVERY = ['never', 'day', 'week'] as const satisfies readonly TidyScanEvery[]
const TIDY_SCAN = ['library', 'tidy-scan'] as const
const TIDY_SCHEDULE = ['library', 'tidy-schedule'] as const
/** How often a running scan is read again, in milliseconds. */
const TIDY_SCAN_REFRESH = 1000
const counted = new Intl.NumberFormat(language)
const RENAME_STATUSES = ['ready', 'conflict', 'missing', 'renamed', 'failed'] as const satisfies readonly RenameStatus[]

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

function TidySection() {
  const queryClient = useQueryClient()
  const [report, setReport] = useState<LibraryTidyReport>()
  // The scan whose report is shown: reading the same scan again does not
  // undo what was removed since.
  const [shownScan, setShownScan] = useState<number>()
  const [deletedReport, setDeletedReport] = useState<LibraryTidyDeleteReport>()
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const [category, setCategory] = useState<TidyFilter>('all')
  const [query, setQuery] = useState('')
  const [permanent, setPermanent] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const searchId = useId()

  // The scan started last, here, elsewhere or by the schedule: read again
  // while it runs, so that coming back to the page shows it where it is.
  const latest = useQuery({
    queryKey: TIDY_SCAN,
    queryFn: getLatestLibraryTidyScan,
    refetchInterval: query => (query.state.data?.status === 'running' ? TIDY_SCAN_REFRESH : false),
  })
  const schedule = useQuery({ queryKey: TIDY_SCHEDULE, queryFn: getLibraryTidySchedule })
  const scan = useMutation({
    mutationFn: scanLibraryTidy,
    onSuccess: data => {
      queryClient.setQueryData(TIDY_SCAN, data)
      setDeletedReport(undefined)
    },
  })
  const reschedule = useMutation({
    mutationFn: setLibraryTidySchedule,
    onSuccess: data => queryClient.setQueryData(TIDY_SCHEDULE, data),
  })

  const current = latest.data ?? undefined
  const running = scan.isPending || current?.status === 'running'
  if (current?.status === 'done' && current.report !== undefined && current.id !== shownScan) {
    setShownScan(current.id)
    setReport(current.report)
    setSelected(new Set())
    setConfirming(false)
  }
  // A scan that ended moves the next one of the schedule.
  const ended = current?.status === 'running' ? undefined : current?.endedAt
  useEffect(() => {
    if (ended !== undefined) void queryClient.invalidateQueries({ queryKey: TIDY_SCHEDULE })
  }, [ended, queryClient])

  const remove = useMutation({
    mutationFn: deleteLibraryTidyItems,
    onSuccess: (result, variables) => {
      setDeletedReport(result)
      setConfirming(false)
      const failedKeys = new Set(result.failed.map(f => `${f.rootFolderId}:${f.path}`))
      const removedKeys = new Set(
        variables.items.filter(item => !failedKeys.has(`${item.rootFolderId}:${item.path}`)).map(item => tidyItemKey(item)),
      )
      setReport(current => {
        if (current === undefined) return undefined
        const remaining = current.items.filter(item => !removedKeys.has(tidyItemKey(item)))

        return {
          ...current,
          items: remaining,
          totalBytes: remaining.reduce((sum, item) => sum + item.size, 0),
          counts: recountTidy(remaining),
        }
      })
      setSelected(new Set())
      void queryClient.invalidateQueries({ queryKey: LIBRARY })
      void queryClient.invalidateQueries({ queryKey: SYSTEM_HEALTH })
      void queryClient.invalidateQueries({ queryKey: ['trash'] })
    },
  })

  const visible = report === undefined ? [] : filterTidyItems(report.items, category, query)
  const selectedItems = report === undefined ? [] : report.items.filter(item => selected.has(tidyItemKey(item)))
  const selectedBytes = report === undefined ? 0 : selectedTidyBytes(report.items, selected)
  const allVisibleSelected = visible.length > 0 && visible.every(item => selected.has(tidyItemKey(item)))

  function toggleOne(item: LibraryTidyItem) {
    const key = tidyItemKey(item)
    setSelected(current => {
      const next = new Set(current)
      if (next.has(key)) next.delete(key)
      else next.add(key)

      return next
    })
    setConfirming(false)
  }

  function toggleVisible() {
    setSelected(current => {
      const next = new Set(current)
      if (allVisibleSelected) {
        for (const item of visible) next.delete(tidyItemKey(item))
      } else {
        for (const item of visible) next.add(tidyItemKey(item))
      }

      return next
    })
    setConfirming(false)
  }

  function selectSafeDuplicatesAndSamples() {
    if (report === undefined) return
    const next = new Set(selected)
    for (const item of report.items) {
      if (item.category === 'duplicate' || item.category === 'sample' || item.category === 'empty_dir') {
        next.add(tidyItemKey(item))
      }
    }
    setSelected(next)
    setConfirming(false)
  }

  function runDelete() {
    if (selectedItems.length === 0) return
    remove.mutate({
      permanent,
      items: selectedItems.map(item => ({
        rootFolderId: item.rootFolderId,
        path: item.path,
        isDir: item.isDir,
        ...(item.mediaFileId === undefined ? {} : { mediaFileId: item.mediaFileId }),
      })),
    })
  }

  const failure = scan.error ?? remove.error ?? latest.error ?? reschedule.error

  return (
    <section aria-labelledby="tidy-title">
      <div className="toolbar">
        <div>
          <h2 id="tidy-title">{t('tidy.title')}</h2>
          <p className="meta">{t('tidy.hint')}</p>
        </div>
        <span className="spacer" />
        <div className="tidy-actions">
          <button type="button" disabled={running} onClick={() => scan.mutate()}>
            <Icon name="search" size={16} />
            {running ? t('tidy.scanning') : report === undefined ? t('tidy.scan') : t('tidy.rescan')}
          </button>
          {schedule.data !== undefined && (
            <TidyScheduleControl
              every={schedule.data.every}
              next={schedule.data.nextScanAt}
              disabled={reschedule.isPending}
              onChange={every => reschedule.mutate(every)}
            />
          )}
        </div>
      </div>

      {current?.status === 'running' && <TidyProgress scan={current} />}
      {current?.status === 'failed' && (
        <p className="error">{fill(t('tidy.progress.failed'), { error: current.error ?? '' })}</p>
      )}

      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>

      {deletedReport !== undefined && (
        <p role="status" className="notice">
          {fill(t('tidy.deleted.summary'), {
            count: String(deletedReport.deleted),
            size: formatSize(deletedReport.bytesFreed) || '0 B',
          })}
          {deletedReport.failed.length > 0 &&
            ` ${fill(t('tidy.deleted.failed'), { count: String(deletedReport.failed.length) })}`}
        </p>
      )}

      {report === undefined && !running && latest.isSuccess && <p className="empty">{t('tidy.empty.unscanned')}</p>}

      {report !== undefined && !running && (
        <>
          <p className="facts">
            {current !== undefined && current.id === shownScan && current.endedAt !== undefined && (
              <span className="chip">
                {fill(t(current.scheduled ? 'tidy.stats.ended.scheduled' : 'tidy.stats.ended'), {
                  duration: formatDuration(current.durationMs / 1000),
                  date: formatDateTime(current.endedAt),
                })}
              </span>
            )}
            <span className="chip">{fill(t('tidy.stats.roots'), { count: String(report.rootsScanned) })}</span>
            <span className="chip">{fill(t('tidy.stats.media'), { count: String(report.mediaScanned) })}</span>
            <span className="chip">
              {fill(t('tidy.stats.found'), {
                count: String(report.items.length),
                size: formatSize(report.totalBytes) || '0 B',
              })}
            </span>
          </p>

          {report.skippedRoots.length > 0 && (
            <p className="meta">{fill(t('health.rescan.skipped'), { roots: report.skippedRoots.join(', ') })}</p>
          )}
          {report.truncated && <p className="meta">{t('tidy.truncated')}</p>}

          {report.items.length === 0 ? (
            <p className="empty">{t('tidy.none')}</p>
          ) : (
            <>
              <div className="toolbar">
                <div className="segmented" role="group" aria-label={t('tidy.filter.category')}>
                  <button type="button" aria-pressed={category === 'all'} onClick={() => setCategory('all')}>
                    {`${t('tidy.filter.all')} (${report.items.length})`}
                  </button>
                  {TIDY_CATEGORIES.map(cat => {
                    const count = categoryCount(report, cat)
                    if (count === 0) return null

                    return (
                      <button key={cat} type="button" aria-pressed={category === cat} onClick={() => setCategory(cat)}>
                        {`${t(`tidy.category.${cat}`)} (${count})`}
                      </button>
                    )
                  })}
                </div>
                <label htmlFor={searchId} className="visually-hidden">
                  {t('tidy.filter.search')}
                </label>
                <input
                  id={searchId}
                  type="search"
                  placeholder={t('tidy.filter.search')}
                  value={query}
                  onChange={event => setQuery(event.target.value)}
                />
              </div>

              <div className="toolbar" style={{ marginTop: '0.75rem', marginBottom: '0.75rem' }}>
                <button type="button" className="quiet" onClick={selectSafeDuplicatesAndSamples}>
                  {t('tidy.select.safe')}
                </button>
                <button type="button" className="quiet" onClick={() => setSelected(new Set())} disabled={selected.size === 0}>
                  {t('tidy.select.none')}
                </button>
                <label className="with-icon">
                  <input type="checkbox" checked={permanent} onChange={event => setPermanent(event.target.checked)} />
                  <span>{t('tidy.permanent')}</span>
                </label>
                <span className="spacer" />
                {confirming ? (
                  <div className="actions">
                    <span className="meta">
                      {fill(t(permanent ? 'tidy.confirm.permanent' : 'tidy.confirm.trash'), {
                        count: String(selectedItems.length),
                        size: formatSize(selectedBytes) || '0 B',
                      })}
                    </span>
                    <button type="button" className="danger" disabled={remove.isPending} onClick={runDelete}>
                      {remove.isPending ? t('tidy.deleting') : t('tidy.confirm.button')}
                    </button>
                    <button type="button" className="quiet" disabled={remove.isPending} onClick={() => setConfirming(false)}>
                      {t('media.remove.cancel')}
                    </button>
                  </div>
                ) : (
                  <button
                    type="button"
                    className="danger"
                    disabled={selectedItems.length === 0 || remove.isPending}
                    onClick={() => setConfirming(true)}
                  >
                    <Icon name="trash" size={16} />
                    {fill(t('tidy.delete.button'), {
                      count: String(selectedItems.length),
                      size: formatSize(selectedBytes) || '0 B',
                    })}
                  </button>
                )}
              </div>

              {visible.length === 0 ? (
                <p className="empty">{t('tidy.filter.none')}</p>
              ) : (
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th scope="col" className="narrow">
                          <input
                            type="checkbox"
                            aria-label={t('tidy.select.all')}
                            checked={allVisibleSelected}
                            onChange={toggleVisible}
                          />
                        </th>
                        <th scope="col">{t('tidy.column.category')}</th>
                        <th scope="col">{t('tidy.column.item')}</th>
                        <th scope="col">{t('tidy.column.kept')}</th>
                        <th scope="col" className="narrow">
                          {t('tidy.column.size')}
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {visible.map(item => {
                        const key = tidyItemKey(item)

                        return (
                          <tr key={key}>
                            <td className="narrow">
                              <input
                                type="checkbox"
                                aria-label={item.path}
                                checked={selected.has(key)}
                                onChange={() => toggleOne(item)}
                              />
                            </td>
                            <td>
                              <span
                                className="status"
                                data-severity={
                                  item.category === 'duplicate' || item.category === 'identical_quality' ? 'warning' : 'info'
                                }
                              >
                                {t(`tidy.category.${item.category}`)}
                              </span>
                              {item.candidateQuality !== undefined && item.candidateQuality !== 'unknown' && (
                                <span className="meta"> {item.candidateQuality}</span>
                              )}
                            </td>
                            <th scope="row">
                              {item.mediaId !== undefined && item.mediaTitle !== undefined && (
                                <div>
                                  <Link to={`/media/${item.mediaId}`}>{item.mediaTitle}</Link>
                                </div>
                              )}
                              <div className="path">{item.path}</div>
                              <div className="meta path">{item.rootPath}</div>
                            </th>
                            <td>
                              {item.keptPath !== undefined ? (
                                <>
                                  <div className="path">{item.keptPath}</div>
                                  <div className="meta">
                                    {[
                                      item.keptQuality !== undefined && item.keptQuality !== 'unknown' ? item.keptQuality : undefined,
                                      item.keptSize !== undefined ? formatSize(item.keptSize) : undefined,
                                    ]
                                      .filter(Boolean)
                                      .join(' · ')}
                                  </div>
                                </>
                              ) : item.nonVideoFiles !== undefined && item.nonVideoFiles > 0 ? (
                                <span className="meta">
                                  {fill(t('tidy.dir.nonvideo'), { count: String(item.nonVideoFiles) })}
                                </span>
                              ) : (
                                <span className="meta">—</span>
                              )}
                            </td>
                            <td className="narrow nowrap">{formatSize(item.size)}</td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </>
          )}
        </>
      )}
    </section>
  )
}

/** How far a running tidy scan has come: its step, the folders read in each root folder, and what it found so far. */
function TidyProgress({ scan }: { scan: LibraryTidyScan }) {
  const share = scanShare(scan)
  const folders = scanFolders(scan)
  const found = foundCategories(scan.found, TIDY_CATEGORIES)
  const reached = TIDY_STEPS.indexOf(scan.step)

  return (
    <section className="tidy-scan" aria-label={t('tidy.progress.label')} aria-live="polite">
      <div className="tidy-scan-head">
        <strong>{t(`tidy.step.${scan.step}`)}</strong>
        <span className="ratio">{fill(t('tidy.progress.since'), { duration: formatDuration(scan.durationMs / 1000) })}</span>
      </div>
      <ol className="tidy-steps">
        {TIDY_STEPS.map((step, at) => (
          <li key={step} data-state={at < reached ? 'done' : at === reached ? 'now' : 'later'}>
            {at < reached && <Icon name="check" size={12} />}
            {step === 'library' && at < reached
              ? fill(t('tidy.step.library.done'), { count: counted.format(scan.mediaRead) })
              : t(`tidy.step.${step}`)}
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
          {scan.step === 'library'
            ? fill(t('tidy.progress.media'), { count: counted.format(scan.mediaRead) })
            : `${fill(t('tidy.progress.folders'), { done: counted.format(folders.done), total: counted.format(folders.total) })} · ${percent(share)}`}
        </span>
      </div>
      {scan.roots.length > 0 && (
        <ul className="tidy-scan-roots">
          {scan.roots.map(root => {
            const complete = !root.skipped && root.foldersDone === root.folders
            const share = root.skipped ? 0 : root.folders === 0 ? 1 : root.foldersDone / root.folders

            return (
              <li key={root.rootFolderId}>
                <span className="path" title={root.path}>
                  <bdi>{root.path}</bdi>
                </span>
                <span className="bar" data-complete={complete}>
                  <span style={{ width: `${share * 100}%` }} />
                </span>
                <span className="ratio">
                  {root.skipped ? t('tidy.progress.skipped') : `${counted.format(root.foldersDone)} / ${counted.format(root.folders)}`}
                  {complete && <Icon name="check" size={12} />}
                </span>
                <span className="ratio tidy-scan-files">
                  {fill(t('tidy.progress.files'), { count: counted.format(root.files) })}
                </span>
              </li>
            )
          })}
        </ul>
      )}
      {scan.current !== undefined && (
        <p className="meta tidy-scan-current">
          {t('tidy.progress.current')} <span className="path">{scan.current}</span>
        </p>
      )}
      <p className="tidy-scan-found">
        <span className="meta">{t('tidy.progress.found')}</span>
        {found.length === 0 ? (
          <span className="meta">{t('tidy.progress.nothing')}</span>
        ) : (
          <>
            {found.map(({ category, count }) => (
              <span key={category} className="chip">
                {`${t(`tidy.category.${category}`)} ${count}`}
              </span>
            ))}
            <span className="ratio">· {formatSize(scan.foundBytes) || '0 B'}</span>
          </>
        )}
      </p>
    </section>
  )
}

/** How often the library is scanned on its own, and when next. */
function TidyScheduleControl({
  every,
  next,
  disabled,
  onChange,
}: {
  every: TidyScanEvery
  next?: string
  disabled: boolean
  onChange: (every: TidyScanEvery) => void
}) {
  const id = useId()
  const [shownAt] = useState(() => Date.now())
  const soon = next !== undefined && new Date(next).getTime() <= shownAt

  return (
    <div className="tidy-schedule">
      <label htmlFor={id} className="meta">
        {t('tidy.schedule.label')}
      </label>
      <select id={id} value={every} disabled={disabled} onChange={event => onChange(event.target.value as TidyScanEvery)}>
        {TIDY_EVERY.map(option => (
          <option key={option} value={option}>
            {t(`tidy.schedule.${option}`)}
          </option>
        ))}
      </select>
      {next !== undefined && (
        <span className="meta">
          {soon ? t('tidy.schedule.soon') : fill(t('tidy.schedule.next'), { date: formatDateTime(next) })}
        </span>
      )}
    </div>
  )
}

function RenameSection({ initialMediaId, onClearMedia }: { initialMediaId?: number; onClearMedia: () => void }) {
  const queryClient = useQueryClient()
  const settings = useQuery({ queryKey: ['settings', 'import'], queryFn: getImportSettings })
  const [kind, setKind] = useState<'all' | MediaKind>('all')
  const [statusFilter, setStatusFilter] = useState<RenameFilter>('all')
  const [query, setQuery] = useState('')
  const [report, setReport] = useState<LibraryRenameReport>()
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const [confirming, setConfirming] = useState(false)
  const searchId = useId()

  const preview = useMutation({
    mutationFn: renameLibrary,
    onSuccess: data => {
      setReport(data)
      setConfirming(false)
      if (!data.applied) {
        const readyKeys = new Set(data.items.filter(item => item.status === 'ready').map(item => renameItemKey(item)))
        setSelected(readyKeys)
      } else {
        void queryClient.invalidateQueries({ queryKey: LIBRARY })
        void queryClient.invalidateQueries({ queryKey: SYSTEM_HEALTH })
      }
    },
  })

  useEffect(() => {
    if (initialMediaId !== undefined) {
      preview.mutate({ apply: false, mediaId: initialMediaId })
    }
    // Run once when arriving with ?mediaId=...
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialMediaId])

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
    preview.mutate({
      apply: false,
      ...(initialMediaId !== undefined ? { mediaId: initialMediaId } : kind === 'all' ? {} : { kind }),
    })
  }

  function runApply() {
    if (selectedTargets.length === 0) return
    preview.mutate({
      apply: true,
      ...(initialMediaId !== undefined ? { mediaId: initialMediaId } : kind === 'all' ? {} : { kind }),
      targets: selectedTargets,
    })
  }

  function toggleOne(item: LibraryRenameItem) {
    const key = renameItemKey(item)
    setSelected(current => {
      const next = new Set(current)
      if (next.has(key)) next.delete(key)
      else next.add(key)

      return next
    })
    setConfirming(false)
  }

  function toggleVisible() {
    setSelected(current => {
      const next = new Set(current)
      if (allReadySelected) {
        for (const item of readyVisible) next.delete(renameItemKey(item))
      } else {
        for (const item of readyVisible) next.add(renameItemKey(item))
      }

      return next
    })
    setConfirming(false)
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
        <button type="button" disabled={preview.isPending} onClick={runPreview}>
          <Icon name="search" size={16} />
          {preview.isPending && !(preview.variables?.apply ?? false) ? t('rename.previewing') : t('rename.preview')}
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
              setReport(undefined)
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
        {preview.isError ? problemText(preview.error) : ''}
      </p>

      {report === undefined && !preview.isPending && <p className="empty">{t('rename.empty.unscanned')}</p>}

      {report !== undefined && (
        <>
          {report.applied && (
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
                      <button type="button" disabled={preview.isPending} onClick={runApply}>
                        {preview.isPending ? t('rename.applying') : t('rename.confirm.button')}
                      </button>
                      <button type="button" className="quiet" disabled={preview.isPending} onClick={() => setConfirming(false)}>
                        {t('media.remove.cancel')}
                      </button>
                    </div>
                  ) : (
                    <button
                      type="button"
                      disabled={selectedTargets.length === 0 || preview.isPending}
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

function categoryCount(report: LibraryTidyReport, cat: TidyCategory): number {
  switch (cat) {
    case 'duplicate':
      return report.counts.duplicate
    case 'identical_quality':
      return report.counts.identicalQuality
    case 'sample':
      return report.counts.sample
    case 'extra':
      return report.counts.extra
    case 'orphan':
      return report.counts.orphan
    case 'empty_dir':
      return report.counts.emptyDir
  }
}

function recountTidy(items: readonly LibraryTidyItem[]): LibraryTidyReport['counts'] {
  const counts: LibraryTidyReport['counts'] = {
    duplicate: 0,
    identicalQuality: 0,
    sample: 0,
    extra: 0,
    orphan: 0,
    emptyDir: 0,
  }
  for (const item of items) {
    if (item.category === 'duplicate') counts.duplicate++
    else if (item.category === 'identical_quality') counts.identicalQuality++
    else if (item.category === 'sample') counts.sample++
    else if (item.category === 'extra') counts.extra++
    else if (item.category === 'orphan') counts.orphan++
    else if (item.category === 'empty_dir') counts.emptyDir++
  }

  return counts
}
