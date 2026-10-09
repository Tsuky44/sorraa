import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'

import {
  type ExistingFolder,
  type FolderImportResult,
  type ImportMonitoring,
  type MediaKind,
  importFolder,
  listExistingFolders,
  listRootFolders,
  searchTitles,
} from '../api/client'
import { type FolderChoice, candidatesOf, chosenTitle, sureOf } from '../folders'
import { plural, t } from '../i18n'
import { Page } from '../layout/Layout'
import { LIBRARY } from './LibraryPage'
import { problemText } from './problem'
import { ROOT_FOLDERS } from './SettingsPage'

const KINDS = ['movie', 'series'] as const satisfies readonly MediaKind[]
const MONITORINGS = ['none', 'existing', 'all'] as const satisfies readonly ImportMonitoring[]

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
  const [running, setRunning] = useState(false)
  const kindId = useId()
  const monitoringId = useId()
  const queryClient = useQueryClient()

  const listing = useInfiniteQuery({
    queryKey: ['existing-folders', rootFolderId, kind],
    queryFn: ({ pageParam }) => listExistingFolders({ rootFolderId, kind, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
    enabled: root !== undefined,
    retry: false,
    // A folder imported stays on screen with its outcome: nothing is read again behind the user.
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  })
  const folders = listing.data?.pages.flatMap(page => page.items) ?? []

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

  const sure = folders.filter(folder => outcomes[folder.name]?.state !== 'done' && sureOf(folder, choices[folder.name]))

  // One folder after the other: each import reads the metadata source.
  async function bringInAll() {
    setRunning(true)
    for (const folder of sure) await bringIn(folder)
    setRunning(false)
    await queryClient.invalidateQueries({ queryKey: LIBRARY })
  }

  async function bringInOne(folder: ExistingFolder) {
    await bringIn(folder)
    await queryClient.invalidateQueries({ queryKey: LIBRARY })
  }

  return (
    <Page title={t('existing.title')}>
      <p className="back">
        <Link to="/settings">{t('existing.back')}</Link>
      </p>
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
          <p className="meta">{t('existing.hint')}</p>
          <div className="search">
            <label htmlFor={kindId}>{t('existing.kind')}</label>
            <select
              id={kindId}
              value={kind}
              disabled={running}
              onChange={event => {
                setChoices({})
                setOutcomes({})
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
              {running ? t('existing.importing') : `${t('existing.import.all')} (${sure.length})`}
            </button>
          </div>
          <p className="meta">{t(`existing.monitoring.${monitoring}.hint`)}</p>
          <p role="alert" className="error">
            {listing.isError ? problemText(listing.error) : ''}
          </p>
          <div aria-live="polite">
            {listing.isPending && <p className="empty">{t('existing.loading')}</p>}
            {listing.isSuccess && folders.length === 0 && <p className="empty">{t('existing.none')}</p>}
          </div>
          {folders.length > 0 && (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th scope="col">{t('existing.column.folder')}</th>
                    <th scope="col">{t('existing.column.title')}</th>
                    <th scope="col">{t('existing.column.monitoring')}</th>
                    <th scope="col">{t('existing.column.import')}</th>
                  </tr>
                </thead>
                <tbody>
                  {folders.map(folder => (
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
          {listing.hasNextPage && (
            <button type="button" disabled={listing.isFetchingNextPage} onClick={() => void listing.fetchNextPage()}>
              {listing.isFetchingNextPage ? t('library.more.loading') : t('library.more')}
            </button>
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
          </>
        ) : (
          <button
            type="button"
            disabled={locked || tmdbId === undefined}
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
