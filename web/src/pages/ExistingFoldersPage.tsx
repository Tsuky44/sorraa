import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useEffect, useId, useRef, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'

import {
  type ExistingFolder,
  type FolderImportResult,
  type FolderPreview,
  type ImportMonitoring,
  type MediaKind,
  importFolder,
  listExistingFolders,
  listRootFolders,
  searchTitles,
} from '../api/client'
import { fill } from '../decision'
import {
  type FolderChoice,
  type FolderFilter,
  candidatesOf,
  chosenTitle,
  countFolders,
  folderBucket,
  matchesFolderFilter,
  previewOf,
  sureOf,
} from '../folders'
import { lookup, plural, t } from '../i18n'
import { Page } from '../layout/Layout'
import { LIBRARY } from '../library'
import { problemText } from './problem'
import { ROOT_FOLDERS } from './SettingsPage'

const KINDS = ['movie', 'series'] as const satisfies readonly MediaKind[]
const MONITORINGS = ['none', 'existing', 'all'] as const satisfies readonly ImportMonitoring[]
const FILTERS = ['all', 'review', 'ready', 'held', 'done'] as const satisfies readonly FolderFilter[]
const SCAN_BATCH_SIZE = 50

/** What became of the import of one folder. */
type Outcome = { state: 'pending' } | { state: 'done'; result: FolderImportResult } | { state: 'failed'; error: unknown }

export function ExistingFoldersPage() {
  const rootFolderId = Number(useParams().rootFolderId)
  const [params, setParams] = useSearchParams()
  const roots = useQuery({ queryKey: ROOT_FOLDERS, queryFn: listRootFolders })
  const root = roots.data?.find(folder => folder.id === rootFolderId)
  const asked = params.get('kind')
  // The kind the root folder is the default of, unless the user says otherwise.
  const kind: MediaKind = asked === 'movie' || asked === 'series' ? asked : (root?.defaultFor[0] ?? 'movie')

  const [choices, setChoices] = useState<Record<string, FolderChoice>>({})
  const [outcomes, setOutcomes] = useState<Record<string, Outcome>>({})
  const [monitoring, setMonitoring] = useState<ImportMonitoring>('none')
  const [filter, setFilter] = useState<FolderFilter>('all')
  const [folderFilter, setFolderFilter] = useState('')
  const [scanPaused, setScanPaused] = useState(false)
  const [running, setRunning] = useState(false)
  const [batchProgress, setBatchProgress] = useState<{ done: number; total: number } | undefined>()
  const stopBatchRef = useRef(false)
  const kindId = useId()
  const monitoringId = useId()
  const filterId = useId()
  const queryClient = useQueryClient()

  const listing = useInfiniteQuery({
    queryKey: ['existing-folders', rootFolderId, kind],
    queryFn: ({ pageParam }) => listExistingFolders({ rootFolderId, kind, cursor: pageParam, limit: SCAN_BATCH_SIZE }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
    enabled: root !== undefined,
    retry: false,
    // A folder imported stays on screen with its outcome: nothing is read again behind the user.
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  })

  const { hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = listing
  useEffect(() => {
    if (scanPaused || !hasNextPage || isFetchingNextPage || isFetchNextPageError) return
    void fetchNextPage()
  }, [scanPaused, hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage])

  const folders = listing.data?.pages.flatMap(page => page.items) ?? []
  const serverTotal = listing.data?.pages[0]?.total
  const totalCount = serverTotal !== undefined ? Math.max(folders.length, serverTotal) : folders.length

  const doneNames = new Set(
    Object.entries(outcomes)
      .filter(([, outcome]) => outcome.state === 'done')
      .map(([name]) => name),
  )
  const counts = countFolders(folders, choices, doneNames)
  const visible = folders.filter(folder =>
    matchesFolderFilter(folder, choices[folder.name], doneNames.has(folder.name), filter, folderFilter),
  )

  function choose(name: string, change: FolderChoice) {
    setChoices(current => ({ ...current, [name]: { ...current[name], ...change } }))
  }

  async function bringIn(folder: ExistingFolder) {
    const choice = choices[folder.name]
    const tmdbId = chosenTitle(folder, choice)
    if (tmdbId === undefined) return

    setOutcomes(current => ({ ...current, [folder.name]: { state: 'pending' } }))
    try {
      const result = await importFolder({
        rootFolderId,
        folder: folder.name,
        kind,
        tmdbId,
        monitoring: choice?.monitoring ?? monitoring,
      })
      setOutcomes(current => ({ ...current, [folder.name]: { state: 'done', result } }))
    } catch (error) {
      setOutcomes(current => ({ ...current, [folder.name]: { state: 'failed', error } }))
    }
  }

  // A folder that would bring nothing is left out: its videos are copies of what the library has, or none is read.
  const sure = folders.filter(folder => folderBucket(folder, choices[folder.name], outcomes[folder.name]?.state === 'done') === 'ready')

  // One folder after the other: each import reads the metadata source and writes safely.
  async function bringInAll() {
    const queue = sure
    if (queue.length === 0) return
    stopBatchRef.current = false
    setRunning(true)
    setBatchProgress({ done: 0, total: queue.length })
    let done = 0
    for (const folder of queue) {
      if (stopBatchRef.current) break
      await bringIn(folder)
      done++
      setBatchProgress({ done, total: queue.length })
    }
    setRunning(false)
    setBatchProgress(undefined)
    await queryClient.invalidateQueries({ queryKey: LIBRARY })
  }

  async function bringInOne(folder: ExistingFolder) {
    await bringIn(folder)
    await queryClient.invalidateQueries({ queryKey: LIBRARY })
  }

  async function rescanAll() {
    setChoices({})
    setOutcomes({})
    setFilter('all')
    setFolderFilter('')
    setScanPaused(false)
    await queryClient.resetQueries({ queryKey: ['existing-folders', rootFolderId, kind] })
  }

  const movieMode = kind === 'movie'
  const scanProgressText =
    serverTotal !== undefined
      ? fill(t(movieMode ? 'existing.scan.progress.movie' : 'existing.scan.progress'), {
          loaded: String(folders.length),
          total: String(totalCount),
        })
      : fill(t(movieMode ? 'existing.scan.progress.unknown.movie' : 'existing.scan.progress.unknown'), { loaded: String(folders.length) })

  return (
    <Page title={t('existing.title')} back={{ to: '/settings/folders', label: t('settings.folders.title') }}>
      {roots.isError && (
        <p role="alert" className="error">
          {problemText(roots.error)}
        </p>
      )}
      {roots.data !== undefined && root === undefined && <p className="empty">{t('problem.root_folder_not_found')}</p>}
      {root !== undefined && (
        <section aria-labelledby="existing-folder">
          <h2 id="existing-folder" className="path">
            {root.path}
          </h2>
          <p className="meta">{t(movieMode ? 'existing.hint.movie' : 'existing.hint')}</p>
          <div className="search">
            <label htmlFor={kindId}>{t('existing.kind')}</label>
            <select
              id={kindId}
              value={kind}
              disabled={running}
              onChange={event => {
                setChoices({})
                setOutcomes({})
                setFilter('all')
                setFolderFilter('')
                setScanPaused(false)
                setParams({ kind: event.target.value }, { replace: true })
              }}
            >
              {KINDS.map(option => (
                <option key={option} value={option}>
                  {t(`library.filter.${option}`)}
                </option>
              ))}
            </select>
            <label htmlFor={monitoringId}>{t('existing.monitoring.all.label')}</label>
            <select id={monitoringId} value={monitoring} onChange={event => setMonitoring(event.target.value as ImportMonitoring)}>
              {MONITORINGS.map(option => (
                <option key={option} value={option}>
                  {t(`existing.monitoring.${option}`)}
                </option>
              ))}
            </select>
            <button type="button" disabled={running || sure.length === 0} onClick={() => void bringInAll()}>
              {running && batchProgress !== undefined
                ? fill(t('existing.importing.progress'), {
                    done: String(batchProgress.done),
                    total: String(batchProgress.total),
                  })
                : `${t('existing.import.all')} (${sure.length})`}
            </button>
            {running && (
              <button type="button" className="quiet" onClick={() => { stopBatchRef.current = true }}>
                {t('existing.import.stop')}
              </button>
            )}
          </div>
          <p className="meta">{t(`existing.monitoring.${monitoring}.hint`)}</p>

          {(listing.hasNextPage || listing.isFetchingNextPage || (listing.isSuccess && folders.length > 0)) && (
            <div className="scan-status" aria-live="polite">
              <div className="scan-status-head">
                <span className="meta">
                  {listing.hasNextPage || listing.isFetchingNextPage
                    ? scanProgressText
                    : fill(t(movieMode ? 'existing.scan.done.movie' : 'existing.scan.done'), {
                        total: String(folders.length),
                        ready: String(counts.ready + counts.done),
                        review: String(counts.review),
                      })}
                </span>
                <span className="actions">
                  {listing.isFetchNextPageError ? (
                    <button type="button" className="quiet" onClick={() => void listing.fetchNextPage()}>
                      {t('existing.scan.retry')}
                    </button>
                  ) : listing.hasNextPage ? (
                    <button type="button" className="quiet" onClick={() => setScanPaused(paused => !paused)}>
                      {scanPaused ? t('existing.scan.resume') : t('existing.scan.pause')}
                    </button>
                  ) : (
                    <button type="button" className="quiet" disabled={running || listing.isFetching} onClick={() => void rescanAll()}>
                      {t('existing.scan.refresh')}
                    </button>
                  )}
                </span>
              </div>
              {(listing.hasNextPage || listing.isFetchingNextPage) && totalCount > 0 && (
                <span className="bar" aria-hidden="true">
                  <span style={{ width: `${Math.min(100, (folders.length / totalCount) * 100)}%` }} />
                </span>
              )}
            </div>
          )}

          <p role="alert" className="error">
            {listing.isError ? problemText(listing.error) : ''}
          </p>
          <div aria-live="polite">
            {listing.isPending && <p className="empty">{t(movieMode ? 'existing.loading.movie' : 'existing.loading')}</p>}
            {listing.isSuccess && !listing.hasNextPage && folders.length === 0 && <p className="empty">{t('existing.none')}</p>}
          </div>

          {folders.length > 0 && (
            <>
              <div className="search filter">
                <div className="segmented" role="group" aria-label={t('existing.filter.all')}>
                  {FILTERS.map(option => (
                    <button
                      key={option}
                      type="button"
                      aria-pressed={filter === option}
                      onClick={() => setFilter(option)}
                    >
                      {t(`existing.filter.${option}`)} ({counts[option]})
                    </button>
                  ))}
                </div>
                <label htmlFor={filterId} className="visually-hidden">
                  {t(movieMode ? 'existing.filter.placeholder.movie' : 'existing.filter.placeholder')}
                </label>
                <input
                  id={filterId}
                  type="search"
                  value={folderFilter}
                  spellCheck={false}
                  autoComplete="off"
                  placeholder={t(movieMode ? 'existing.filter.placeholder.movie' : 'existing.filter.placeholder')}
                  onChange={event => setFolderFilter(event.target.value)}
                />
              </div>
              {visible.length === 0 ? (
                <p className="empty">{t(movieMode ? 'existing.filter.empty.movie' : 'existing.filter.empty')}</p>
              ) : (
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th scope="col">{t(movieMode ? 'existing.column.file' : 'existing.column.folder')}</th>
                        <th scope="col">{t('existing.column.title')}</th>
                        <th scope="col">{t('existing.column.monitoring')}</th>
                        <th scope="col">{t('existing.column.import')}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {visible.map(folder => (
                        <FolderRow
                          key={folder.name}
                          folder={folder}
                          kind={kind}
                          choice={choices[folder.name]}
                          monitoring={monitoring}
                          outcome={outcomes[folder.name]}
                          busy={running}
                          onChoose={change => choose(folder.name, change)}
                          onImport={() => void bringInOne(folder)}
                        />
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </>
          )}

          {scanPaused && listing.hasNextPage && (
            <p className="more">
              <button type="button" className="quiet" disabled={listing.isFetchingNextPage} onClick={() => void listing.fetchNextPage()}>
                {listing.isFetchingNextPage ? t('library.more.loading') : t('library.more')}
              </button>
            </p>
          )}
        </section>
      )}
    </Page>
  )
}

function FolderRow({
  folder,
  kind,
  choice,
  monitoring,
  outcome,
  busy,
  onChoose,
  onImport,
}: {
  folder: ExistingFolder
  kind: MediaKind
  choice: FolderChoice | undefined
  monitoring: ImportMonitoring
  outcome: Outcome | undefined
  busy: boolean
  onChoose: (change: FolderChoice) => void
  onImport: () => void
}) {
  const [query, setQuery] = useState('')
  const [searching, setSearching] = useState(false)
  const [searchError, setSearchError] = useState<unknown>(null)
  const candidates = candidatesOf(folder, choice)
  const tmdbId = chosenTitle(folder, choice)
  const selected = candidates.find(candidate => candidate.title.tmdbId === tmdbId)
  const preview = previewOf(folder, choice)
  const nothing = preview !== undefined && preview.brings === 0
  const done = outcome?.state === 'done'
  const locked = busy || done || outcome?.state === 'pending'

  async function search(event: FormEvent) {
    event.preventDefault()
    setSearching(true)
    setSearchError(null)
    try {
      onChoose({ searched: await searchTitles({ kind, query: query.trim() }), tmdbId: undefined })
    } catch (error) {
      setSearchError(error)
    }
    setSearching(false)
  }

  return (
    <tr>
      <th scope="row" className="path">
        {folder.name}
      </th>
      <td>
        <select
          value={tmdbId ?? ''}
          disabled={locked}
          aria-label={`${t('existing.column.title')} : ${folder.name}`}
          onChange={event => onChoose({ tmdbId: event.target.value === '' ? null : Number(event.target.value) })}
        >
          <option value="">{t('existing.candidate.none')}</option>
          {candidates.map(candidate => (
            <option key={candidate.title.tmdbId} value={candidate.title.tmdbId}>
              {candidate.title.title} ({candidate.title.year ?? t('library.year.unknown')})
              {candidate.mediaId !== undefined ? ` · ${t('existing.candidate.inLibrary')}` : ''}
            </option>
          ))}
        </select>{' '}
        {!done && tmdbId !== undefined && !sureOf(folder, choice) && <span className="meta">{t('existing.check')}</span>}
        {!done && selected?.mediaId !== undefined && (
          <Link to={`/media/${selected.mediaId}`} className="meta">
            {' '}
            ·{' '}
            {preview?.mediaFolder === undefined
              ? t('existing.candidate.inLibrary')
              : fill(t('existing.candidate.inLibraryAt'), { folder: preview.mediaFolder })}
          </Link>
        )}
        {!done && preview !== undefined && <FolderPreviewText preview={preview} />}
        {!done && (
          <form className="search" onSubmit={event => void search(event)}>
            <input
              type="search"
              maxLength={200}
              value={query}
              disabled={locked}
              placeholder={folder.title}
              aria-label={`${t('existing.search.label')} : ${folder.name}`}
              onChange={event => setQuery(event.target.value)}
            />
            <button type="submit" className="quiet" disabled={locked || searching || query.trim() === ''}>
              {t('existing.search.submit')}
            </button>
          </form>
        )}
        <p role="alert" className="error">
          {searchError === null ? '' : problemText(searchError)}
        </p>
      </td>
      <td>
        <select
          value={choice?.monitoring ?? monitoring}
          disabled={locked}
          aria-label={`${t('existing.column.monitoring')} : ${folder.name}`}
          onChange={event => onChoose({ monitoring: event.target.value as ImportMonitoring })}
        >
          {MONITORINGS.map(option => (
            <option key={option} value={option}>
              {t(`existing.monitoring.${option}`)}
            </option>
          ))}
        </select>
      </td>
      <td>
        {outcome?.state === 'done' ? (
          <>
            <Link to={`/media/${outcome.result.media.id}`}>{outcome.result.media.title}</Link>
            <p className="meta">
              {outcome.result.registered.length} {plural(outcome.result.registered.length, 'existing.files')}
              {outcome.result.skipped.length > 0 &&
                ` · ${outcome.result.skipped.length} ${plural(outcome.result.skipped.length, 'existing.skipped')}`}
            </p>
            {outcome.result.skipped.length > 0 && (
              <details className="meta">
                <summary>{t('existing.skipped.details')}</summary>
                <ul>
                  {outcome.result.skipped.map(file => (
                    <li key={`${file.path}-${file.reason}`} className="path">
                      {file.path} · {lookup(`existing.skip.${file.reason}`) ?? file.reason}
                    </li>
                  ))}
                </ul>
              </details>
            )}
          </>
        ) : (
          <button
            type="button"
            disabled={locked || tmdbId === undefined || nothing}
            title={nothing ? t('existing.preview.disabled') : undefined}
            aria-label={`${t('existing.import')} : ${folder.name}`}
            onClick={onImport}
          >
            {outcome?.state === 'pending' ? t('existing.importing') : t('existing.import')}
          </button>
        )}
        <p role="alert" className="error">
          {outcome?.state === 'failed' ? problemText(outcome.error) : ''}
        </p>
      </td>
    </tr>
  )
}

/** What importing a folder would bring a title the library has (ADR 0079). */
function FolderPreviewText({ preview }: { preview: FolderPreview }) {
  if (preview.brings === 0 && preview.held === 0) {
    if (preview.skipped === 0) return <p className="meta">{t('existing.preview.none')}</p>

    return (
      <div className="meta folder-preview" data-nothing>
        <p>
          {fill(plural(preview.skipped, 'existing.preview.unread'), { count: String(preview.skipped) })}{' '}
          {t('existing.preview.unread.hint')}
        </p>
        <SkippedFiles preview={preview} />
        <p>
          {t('existing.preview.unread.tidy')} <Link to="/maintenance?tab=tidy">{t('existing.preview.tidy')}</Link>
        </p>
      </div>
    )
  }
  if (preview.brings === 0) {
    return (
      <p className="meta folder-preview" data-nothing>
        {fill(plural(preview.held, 'existing.preview.nothing'), { count: String(preview.held) })}{' '}
        <Link to="/maintenance?tab=tidy">{t('existing.preview.tidy')}</Link>
      </p>
    )
  }
  let text = fill(plural(preview.brings, 'existing.preview.brings'), { count: String(preview.brings) })
  if (preview.held > 0) text += ` ; ${fill(plural(preview.held, 'existing.preview.held'), { count: String(preview.held) })}`
  if (preview.skipped > 0) text += ` ; ${fill(plural(preview.skipped, 'existing.preview.skipped'), { count: String(preview.skipped) })}`
  if (preview.skipped === 0) return <p className="meta folder-preview">{text}.</p>

  return (
    <div className="meta folder-preview">
      <p>{text}.</p>
      <details>
        <summary>{t('existing.preview.skipped.details')}</summary>
        <SkippedFiles preview={preview} />
      </details>
    </div>
  )
}

/** The first videos a preview leaves out, each with why. */
function SkippedFiles({ preview }: { preview: FolderPreview }) {
  const more = preview.skipped - preview.skippedFiles.length

  return (
    <ul>
      {preview.skippedFiles.map(file => (
        <li key={file.path} className="path">
          {file.path} · {lookup(`existing.skip.${file.reason}`) ?? file.reason}
        </li>
      ))}
      {more > 0 && <li>{fill(plural(more, 'existing.preview.more'), { count: String(more) })}</li>}
    </ul>
  )
}
