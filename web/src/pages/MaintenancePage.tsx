import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import { type LibraryRenameItem, type LibraryRenameReport, type MediaKind, type RenameStatus, getImportSettings, renameLibrary } from '../api/client'
import { fill } from '../decision'
import { plural, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { Page } from '../layout/Layout'
import { LIBRARY } from '../library'
import { type RenameFilter, filterRenameItems, renameItemKey } from '../tidy'
import { SYSTEM_HEALTH } from '../visibility'
import { problemText } from './problem'
import { TidySection } from './TidySection'

const TABS = ['tidy', 'rename'] as const
type Tab = (typeof TABS)[number]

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
