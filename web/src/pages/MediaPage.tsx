import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'

import {
  type Media,
  type MetadataChange,
  type RootFolder,
  type Unit,
  type Version,
  getMedia,
  listQualityProfiles,
  listRootFolders,
  refreshMedia,
  removeMedia,
  searchMedia,
  setMediaMonitored,
  setUnitMonitored,
  setVersionQualityProfile,
  setVersionRootFolder,
} from '../api/client'
import { formatDate, plural, t } from '../i18n'
import { languageName } from '../languages'
import { Icon } from '../layout/Icon'
import { Page } from '../layout/Layout'
import { MonitorToggle } from '../layout/Monitored'
import { Poster } from '../layout/Poster'
import { type Season, countChanges, seasonsOf } from '../library'
import { formatSize, unitCode } from '../search'
import { HistorySection } from './HistorySection'
import { ImportProgressSection } from './ImportProgressSection'
import { InteractiveSearch } from './InteractiveSearch'
import { LIBRARY } from './LibraryPage'
import { problemText } from './problem'
import { QUALITY_PROFILES } from './QualityProfilesSection'
import { ReleaseSearchPanel } from './ReleaseSearchPanel'
import { ROOT_FOLDERS } from './SettingsPage'
import { WhyDialog, type WhyTarget } from './WhyDialog'

/** Asks for a version to use a quality profile of its own, or the default one. */
type SetProfile = (version: Version, qualityProfileId: number | undefined) => void

/** Asks for a version to be kept in a root folder. */
type SetFolder = (version: Version, rootFolderId: number) => void

/** Asks for a unit of the media on screen to be monitored or not. */
type MonitorUnit = (unit: Unit, monitored: boolean) => void

/** Opens the interactive search of a unit of the media on screen. */
type SearchUnit = (unit: Unit) => void

/** Opens the reason a unit of the media on screen is as it is. */
type WhyUnit = (unit: Unit) => void

export function MediaPage() {
  const mediaId = Number(useParams().mediaId)
  const queryClient = useQueryClient()
  const detail = [...LIBRARY, 'detail', mediaId]
  const media = useQuery({ queryKey: detail, queryFn: () => getMedia(mediaId), retry: false })
  // Either change answers the whole media: it replaces the one on screen.
  const onSuccess = (changed: Media) => {
    queryClient.setQueryData(detail, changed)

    return queryClient.invalidateQueries({ queryKey: [...LIBRARY, 'list'] })
  }
  const monitorMedia = useMutation({ mutationFn: setMediaMonitored, onSuccess })
  const monitorUnit = useMutation({ mutationFn: setUnitMonitored, onSuccess })
  const refresh = useMutation({ mutationFn: refreshMedia, onSuccess: refreshed => onSuccess(refreshed.media) })
  const setProfile = useMutation({ mutationFn: setVersionQualityProfile, onSuccess })
  const setFolder = useMutation({ mutationFn: setVersionRootFolder, onSuccess })
  const automatic = useMutation({ mutationFn: searchMedia })
  const navigate = useNavigate()
  const remove = useMutation({
    mutationFn: removeMedia,
    onSuccess: async () => {
      queryClient.removeQueries({ queryKey: detail })
      await queryClient.invalidateQueries({ queryKey: [...LIBRARY, 'list'] })
      await navigate('/')
    },
  })
  // Whether the removal is being confirmed, and whether it takes the files along.
  const [removing, setRemoving] = useState(false)
  const [deleteFiles, setDeleteFiles] = useState(false)
  // The unit whose interactive search is open, if any.
  const [searched, setSearched] = useState<Unit>()
  // The unit whose reason is open, if any.
  const [why, setWhy] = useState<WhyTarget>()
  const failure = monitorMedia.error ?? monitorUnit.error ?? refresh.error ?? setProfile.error ?? setFolder.error ?? remove.error ?? automatic.error

  const back = (
    <Link to="/" className="back">
      <Icon name="back" />
      {t('media.back')}
    </Link>
  )
  const toolbar = (
    <div className="toolbar">
      {back}
      <button type="button" className="quiet with-icon" disabled={refresh.isPending} onClick={() => refresh.mutate(mediaId)}>
        <Icon name="refresh" />
        {refresh.isPending ? t('refresh.pending') : t('refresh.submit')}
      </button>
      <button
        type="button"
        className="quiet with-icon"
        disabled={automatic.isPending}
        title={t('search.automatic.hint')}
        onClick={() => automatic.mutate(mediaId)}
      >
        <Icon name="search" />
        {t('search.automatic')}
      </button>
      <button type="button" className="quiet with-icon" aria-expanded={removing} onClick={() => setRemoving(!removing)}>
        <Icon name="trash" />
        {t('media.remove')}
      </button>
    </div>
  )

  if (media.isPending) {
    return (
      <Page title={t('media.loading')} toolbar={back}>
        <p>{t('media.loading')}</p>
      </Page>
    )
  }
  if (media.isError) {
    return (
      <Page title={t('library.title')} toolbar={back}>
        <p role="alert" className="error">
          {problemText(media.error)}
        </p>
      </Page>
    )
  }

  const onMonitorUnit: MonitorUnit = (unit, monitored) => monitorUnit.mutate({ mediaId, unitId: unit.id, monitored })

  return (
    <Page title={media.data.title} toolbar={toolbar}>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <p role="status" className="notice">
        {refresh.isSuccess ? changesText(refresh.data.changes) : ''}
        {automatic.isSuccess ? t('search.automatic.queued') : ''}
      </p>
      {removing && (
        <section className="summary" aria-labelledby="remove-title">
          <h2 id="remove-title">{t('media.remove.title')}</h2>
          <p className="meta">{t('media.remove.hint')}</p>
          <label>
            <input type="checkbox" checked={deleteFiles} onChange={event => setDeleteFiles(event.target.checked)} />{' '}
            {t('media.remove.files')}
          </label>
          <div className="toolbar">
            <button type="button" disabled={remove.isPending} onClick={() => remove.mutate({ mediaId, deleteFiles })}>
              {remove.isPending ? t('media.remove.pending') : t('media.remove.confirm')}
            </button>
            <button type="button" className="quiet" disabled={remove.isPending} onClick={() => setRemoving(false)}>
              {t('media.remove.cancel')}
            </button>
          </div>
        </section>
      )}
      <Summary
        media={media.data}
        onMonitor={monitored => monitorMedia.mutate({ mediaId, monitored })}
        onMonitorUnit={onMonitorUnit}
        onSearch={setSearched}
        onWhy={unit => setWhy({ mediaId, unitId: unit.id, label: whyLabel(media.data.title, unit) })}
        onProfile={(version, qualityProfileId) => setProfile.mutate({ mediaId, versionId: version.id, qualityProfileId })}
        onFolder={(version, rootFolderId) => setFolder.mutate({ mediaId, versionId: version.id, rootFolderId })}
      />
      {media.data.kind === 'series' && (
        <Seasons
          seasons={seasonsOf(media.data.units)}
          onMonitorUnit={onMonitorUnit}
          onSearch={setSearched}
          onWhy={unit => setWhy({ mediaId, unitId: unit.id, label: whyLabel(media.data.title, unit) })}
        />
      )}
      {why !== undefined && (
        <WhyDialog
          key={why.unitId}
          target={why}
          onInteractive={() => setSearched(media.data.units.find(unit => unit.id === why.unitId))}
          onClose={() => setWhy(undefined)}
        />
      )}
      {searched !== undefined && (
        <InteractiveSearch key={searched.id} media={media.data} unit={searched} onClose={() => setSearched(undefined)} />
      )}
      <ReleaseSearchPanel key={media.data.id} media={media.data} />
      <ImportProgressSection mediaId={media.data.id} />
      <HistorySection mediaId={media.data.id} />
    </Page>
  )
}

function Summary({
  media,
  onMonitor,
  onMonitorUnit,
  onSearch,
  onWhy,
  onProfile,
  onFolder,
}: {
  media: Media
  onMonitor: (monitored: boolean) => void
  onMonitorUnit: MonitorUnit
  onSearch: SearchUnit
  onWhy: WhyUnit
  onProfile: SetProfile
  onFolder: SetFolder
}) {
  const film = media.units.find(unit => unit.kind === 'movie')
  const folders = useQuery({ queryKey: ROOT_FOLDERS, queryFn: listRootFolders })
  const facts = [t(`library.kind.${media.kind}`), String(media.year ?? t('library.year.unknown'))]
  if (media.originalTitle !== '' && media.originalTitle !== media.title) facts.push(media.originalTitle)

  return (
    <section className="summary with-poster">
      <Poster path={media.posterPath} title={media.title} />
      <div>
        <p className="facts">
          <MonitorToggle monitored={media.monitored} name={media.title} onToggle={onMonitor} /> {facts.join(' · ')}
        </p>
        <p>{media.overview === '' ? t('media.overview.none') : media.overview}</p>
        <dl>
          {film !== undefined && (
            <>
              <dt>{t('media.release')}</dt>
              <dd>{film.releaseDate === undefined ? t('media.date.unknown') : formatDate(film.releaseDate)}</dd>
              <dt>{t('media.column.status')}</dt>
              <dd className="with-toggle">
                <MonitorToggle
                  monitored={film.monitored}
                  name={t('library.kind.movie')}
                  onToggle={monitored => onMonitorUnit(film, monitored)}
                />
                <Status unit={film} />
                <SearchButton name={media.title} onSearch={() => onSearch(film)} labelled />
                <WhyButton name={media.title} onWhy={() => onWhy(film)} />
              </dd>
              {media.files
                ?.filter(file => file.unitId === film.id)
                .map(file => (
                  <FileLine key={`${file.unitId}-${file.versionId}`} path={file.path} size={file.size} />
                ))}
            </>
          )}
          <dt>{t('media.versions')}</dt>
          <dd>
            {media.versions.map(version => (
              <VersionLine key={version.id} version={version} folders={folders.data ?? []} onProfile={onProfile} onFolder={onFolder} />
            ))}
          </dd>
          {media.originalLanguage !== undefined && (
            <>
              <dt>{t('media.language')}</dt>
              <dd>{languageName(media.originalLanguage)}</dd>
            </>
          )}
          <dt>{t('library.column.added')}</dt>
          <dd>{formatDate(media.addedAt)}</dd>
          <dt>{t('media.refreshed')}</dt>
          <dd>{formatDate(media.refreshedAt)}</dd>
        </dl>
      </div>
    </section>
  )
}

/** One version of the media: its name, where it is kept and its quality profile. */
function VersionLine({
  version,
  folders,
  onProfile,
  onFolder,
}: {
  version: Version
  folders: readonly RootFolder[]
  onProfile: SetProfile
  onFolder: SetFolder
}) {
  const profiles = useQuery({ queryKey: QUALITY_PROFILES, queryFn: listQualityProfiles })
  const profileId = useId()
  const folderId = useId()
  // Without a profile of its own, the version follows the default of its kind.
  const followed =
    version.qualityProfileId === undefined
      ? (profiles.data?.find(profile => profile.id === version.effectiveQualityProfileId)?.name ?? t('media.profile.none'))
      : undefined

  return (
    <span className="version">
      <span>{version.name}</span>
      <label htmlFor={folderId} className="visually-hidden">
        {`${t('media.folder')} : ${version.name}`}
      </label>
      <select
        id={folderId}
        value={version.rootFolderId ?? ''}
        onChange={event => {
          if (event.target.value !== '') onFolder(version, Number(event.target.value))
        }}
      >
        {version.rootFolderId === undefined && <option value="">{t('media.folder.none')}</option>}
        {folders.map(folder => (
          <option key={folder.id} value={folder.id}>
            {folder.path}
          </option>
        ))}
      </select>
      <label htmlFor={profileId} className="visually-hidden">
        {`${t('media.profile')} : ${version.name}`}
      </label>
      <select
        id={profileId}
        value={version.qualityProfileId ?? ''}
        onChange={event => onProfile(version, event.target.value === '' ? undefined : Number(event.target.value))}
      >
        <option value="">
          {followed === undefined ? t('media.profile.default') : `${t('media.profile.default')} (${followed})`}
        </option>
        {profiles.data?.map(profile => (
          <option key={profile.id} value={profile.id}>
            {profile.name}
          </option>
        ))}
      </select>
    </span>
  )
}

/** The file a version holds, as a line of the summary. */
function FileLine({ path, size }: { path: string; size: number }) {
  return (
    <>
      <dt>{t('media.file')}</dt>
      <dd className="path">
        {path} <span className="meta">{formatSize(size)}</span>
      </dd>
    </>
  )
}

/** What a refresh found, in one sentence. */
function changesText(changes: readonly MetadataChange[]): string {
  const counts = countChanges(changes)
  const found = [
    ...(counts.details ? [t('refresh.details')] : []),
    ...(counts.added > 0 ? [`${counts.added} ${plural(counts.added, 'refresh.added')}`] : []),
    ...(counts.dates > 0 ? [`${counts.dates} ${plural(counts.dates, 'refresh.dates')}`] : []),
    ...(counts.renamed > 0 ? [`${counts.renamed} ${plural(counts.renamed, 'refresh.renamed')}`] : []),
  ]

  return found.length === 0 ? t('refresh.none') : `${t('refresh.found')} ${found.join(', ')}.`
}

function Status({ unit }: { unit: Unit }) {
  if (unit.status === undefined) return null

  return (
    <span className="status" data-status={unit.status}>
      {t(`status.${unit.status}`)}
    </span>
  )
}

/** Opens the interactive search of what name names: an icon in a table, a button with its label elsewhere. */
function SearchButton({ name, onSearch, labelled = false }: { name: string; onSearch: () => void; labelled?: boolean }) {
  return (
    <button
      type="button"
      className={labelled ? 'quiet with-icon' : 'icon-button'}
      aria-label={`${t('search.interactive')} : ${name}`}
      title={t('search.interactive')}
      onClick={onSearch}
    >
      <Icon name="search" />
      {labelled && t('search.interactive')}
    </button>
  )
}

/** Opens the reason a unit is as it is. */
function WhyButton({ name, onWhy }: { name: string; onWhy: () => void }) {
  return (
    <button type="button" className="quiet" aria-label={`${t('why.open')} : ${name}`} onClick={onWhy}>
      {t('why.open')}
    </button>
  )
}

/** What the reason of a unit is titled with: the media, and the season or episode. */
function whyLabel(title: string, unit: Unit): string {
  if (unit.kind === 'movie') return title

  return `${title} · ${unitCode(unit)}${unit.kind === 'episode' ? ` · ${unit.title}` : ''}`
}

function Seasons({
  seasons,
  onMonitorUnit,
  onSearch,
  onWhy,
}: {
  seasons: Season[]
  onMonitorUnit: MonitorUnit
  onSearch: SearchUnit
  onWhy: WhyUnit
}) {
  // The latest season first, the specials last: what is being watched now
  // sits on top.
  const ordered = [...seasons].sort((a, b) => order(b.unit) - order(a.unit))

  return (
    <section aria-labelledby="seasons-title">
      <h2 id="seasons-title">{t('media.seasons')}</h2>
      {ordered.length === 0 && <p className="empty">{t('media.seasons.none')}</p>}
      {ordered.map((season, index) => (
        <details key={season.unit.id} className="season" open={index === 0}>
          <summary>
            <MonitorToggle
              monitored={season.unit.monitored}
              name={season.unit.title}
              onToggle={monitored => onMonitorUnit(season.unit, monitored)}
            />
            <span className="title">{season.unit.title}</span>
            <span className="meta">
              {season.episodes.length} {plural(season.episodes.length, 'library.episodes')}
              {' · '}
              {availableCount(season.episodes)} {plural(availableCount(season.episodes), 'library.available')}
            </span>
            <SearchButton name={season.unit.title} onSearch={() => onSearch(season.unit)} />
            <WhyButton name={season.unit.title} onWhy={() => onWhy(season.unit)} />
          </summary>
          {season.episodes.length === 0 ? (
            <p className="empty">{t('media.episodes.none')}</p>
          ) : (
            <table>
              <thead>
                <tr>
                  <th scope="col" className="narrow">
                    <span className="visually-hidden">{t('monitored.yes')}</span>
                  </th>
                  <th scope="col" className="narrow">
                    {t('media.column.number')}
                  </th>
                  <th scope="col">{t('media.column.title')}</th>
                  <th scope="col">{t('media.column.date')}</th>
                  <th scope="col">{t('media.column.status')}</th>
                  <th scope="col" className="narrow">
                    <span className="visually-hidden">{`${t('search.interactive')}, ${t('why.open')}`}</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {season.episodes.map(episode => (
                  <tr key={episode.id}>
                    <td className="narrow">
                      <MonitorToggle
                        monitored={episode.monitored}
                        name={`${season.unit.title}, ${episode.episodeNumber}. ${episode.title}`}
                        onToggle={monitored => onMonitorUnit(episode, monitored)}
                      />
                    </td>
                    <td className="narrow">{episode.episodeNumber}</td>
                    <th scope="row">{episode.title}</th>
                    <td>{episode.releaseDate === undefined ? t('media.date.unknown') : formatDate(episode.releaseDate)}</td>
                    <td>
                      <Status unit={episode} />
                    </td>
                    <td className="narrow">
                      <SearchButton
                        name={`${season.unit.title}, ${episode.episodeNumber}. ${episode.title}`}
                        onSearch={() => onSearch(episode)}
                      />
                      <WhyButton name={`${season.unit.title}, ${episode.episodeNumber}. ${episode.title}`} onWhy={() => onWhy(episode)} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </details>
      ))}
    </section>
  )
}

/** How many episodes have a file in the library, upgradable ones included. */
function availableCount(episodes: readonly Unit[]): number {
  return episodes.filter(episode => episode.status === 'downloaded' || episode.status === 'upgradable').length
}

function order(season: Unit): number {
  return season.seasonNumber === 0 ? -1 : (season.seasonNumber ?? 0)
}
