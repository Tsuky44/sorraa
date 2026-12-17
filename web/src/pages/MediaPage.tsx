import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useId, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'

import {
  type Media,
  type MetadataChange,
  type RootFolder,
  type Unit,
  type Version,
  getMedia,
  listGrabs,
  listMediaFiles,
  listQualityProfiles,
  listRootFolders,
  refreshMedia,
  removeMedia,
  searchMedia,
  setEpisodeOrder,
  setMediaMonitored,
  setUnitMonitored,
  setVersionQualityProfile,
  setVersionRootFolder,
} from '../api/client'
import { fill } from '../decision'
import { filesByUnit, termsOf } from '../files'
import { formatDate, plural, t } from '../i18n'
import { languageName } from '../languages'
import { Icon } from '../layout/Icon'
import { Page } from '../layout/Layout'
import { MonitorToggle } from '../layout/Monitored'
import { Poster } from '../layout/Poster'
import { LIBRARY, availability, countChanges, shownSeasonsOf } from '../library'
import { formatSize, unitCode } from '../search'
import { useQualityNames } from './ChoiceView'
import { EpisodeJoins } from './EpisodeJoins'
import { type FileContext, Seasons } from './EpisodeSeasons'
import { FileCard } from './FileFacts'
import { HistorySection } from './HistorySection'
import { ImportProgressSection } from './ImportProgressSection'
import { InteractiveSearch } from './InteractiveSearch'
import { problemText } from './problem'
import { QUALITY_PROFILES } from './QualityProfilesSection'
import { ReleaseSearchPanel } from './ReleaseSearchPanel'
import { ROOT_FOLDERS } from './SettingsPage'
import { type HistoryTarget, UnitHistoryDialog } from './UnitHistoryDialog'
import { SearchButton, Status, WhyButton } from './UnitParts'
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

/** Opens the history of a unit of the media on screen. */
type HistoryUnit = (unit: Unit) => void

/** The parts of the page of a media below its summary; a film has no episodes. */
const TABS = ['episodes', 'releases', 'history'] as const
type Tab = (typeof TABS)[number]

export function MediaPage() {
  const mediaId = Number(useParams().mediaId)
  const queryClient = useQueryClient()
  const detail = [...LIBRARY, 'detail', mediaId]
  const media = useQuery({ queryKey: detail, queryFn: () => getMedia(mediaId), retry: false })
  // What the files hold (ADR 0046), and the grabs on their way.
  const fileDetails = useQuery({ queryKey: [...LIBRARY, 'files', mediaId], queryFn: () => listMediaFiles(mediaId), retry: false })
  const grabs = useQuery({ queryKey: ['grabs', 'media', mediaId], queryFn: () => listGrabs({ mediaId }) })
  const nameOf = useQualityNames()
  // Either change answers the whole media: it replaces the one on screen.
  const onSuccess = (changed: Media) => {
    queryClient.setQueryData(detail, changed)

    return Promise.all([
      queryClient.invalidateQueries({ queryKey: [...LIBRARY, 'list'] }),
      queryClient.invalidateQueries({ queryKey: [...LIBRARY, 'files', mediaId] }),
    ])
  }
  const monitorMedia = useMutation({ mutationFn: setMediaMonitored, onSuccess })
  const monitorUnit = useMutation({ mutationFn: setUnitMonitored, onSuccess })
  const refresh = useMutation({ mutationFn: refreshMedia, onSuccess: refreshed => onSuccess(refreshed.media) })
  const setProfile = useMutation({ mutationFn: setVersionQualityProfile, onSuccess })
  const setFolder = useMutation({ mutationFn: setVersionRootFolder, onSuccess })
  const automatic = useMutation({ mutationFn: searchMedia })
  // Whether the order of the episodes was changed here: its files are then
  // to be renamed, which is proposed, never done behind the user's back.
  const [reordered, setReordered] = useState(false)
  const reorder = useMutation({
    mutationFn: setEpisodeOrder,
    onSuccess: changed => {
      setReordered(true)

      return onSuccess(changed)
    },
  })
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
  // The unit whose history is open, if any.
  const [history, setHistory] = useState<HistoryTarget>()
  const [params, setParams] = useSearchParams()
  const failure =
    monitorMedia.error ?? monitorUnit.error ?? refresh.error ?? setProfile.error ?? setFolder.error ?? remove.error ?? automatic.error ?? reorder.error

  const back = { to: '/', label: t('library.title') }
  const toolbar = (
    <div className="toolbar">
      <button type="button" className="quiet" disabled={refresh.isPending} onClick={() => refresh.mutate(mediaId)}>
        <Icon name="refresh" size={16} />
        {refresh.isPending ? t('refresh.pending') : t('refresh.submit')}
      </button>
      <Link to={`/maintenance?tab=rename&mediaId=${mediaId}`} className="button quiet">
        <Icon name="rename" size={16} />
        {t('media.rename')}
      </Link>
      <button type="button" className="quiet" aria-expanded={removing} onClick={() => setRemoving(!removing)}>
        <Icon name="trash" size={16} />
        {t('media.remove')}
      </button>
      <button type="button" disabled={automatic.isPending} title={t('search.automatic.hint')} onClick={() => automatic.mutate(mediaId)}>
        <Icon name="search" size={16} />
        {t('search.automatic')}
      </button>
    </div>
  )

  if (media.isPending) {
    return (
      <Page title={t('media.loading')} back={back}>
        <p className="meta">{t('media.loading')}</p>
      </Page>
    )
  }
  if (media.isError) {
    return (
      <Page title={t('library.title')} back={back}>
        <p role="alert" className="error">
          {problemText(media.error)}
        </p>
      </Page>
    )
  }

  const onMonitorUnit: MonitorUnit = (unit, monitored) => monitorUnit.mutate({ mediaId, unitId: unit.id, monitored })
  const onWhy: WhyUnit = unit => setWhy({ mediaId, unitId: unit.id, label: whyLabel(media.data.title, unit) })
  const onHistory: HistoryUnit = unit =>
    setHistory({ mediaId, unitId: unit.id, episode: unit.kind === 'episode', label: whyLabel(media.data.title, unit) })
  const versions = media.data.versions
  const fileContext: FileContext = {
    files: fileDetails.data === undefined ? undefined : filesByUnit(fileDetails.data.items),
    terms: termsOf(fileDetails.data),
    grabs: grabs.data,
    nameOf,
    versionName: versionId => versions.find(version => version.id === versionId)?.name ?? '',
  }
  const tabs = TABS.filter(name => name !== 'episodes' || media.data.kind === 'series')
  const asked = params.get('tab')
  const tab: Tab = tabs.find(name => name === asked) ?? tabs[0] ?? 'releases'

  return (
    <Page title={media.data.title} back={back} toolbar={toolbar}>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <p role="status" className="notice">
        {refresh.isSuccess ? changesText(refresh.data.changes) : ''}
        {automatic.isSuccess ? t('search.automatic.queued') : ''}
        {reordered && (media.data.files?.length ?? 0) > 0 && (
          <>
            {t('media.order.changed')}{' '}
            <Link to={`/maintenance?tab=rename&mediaId=${mediaId}`}>{t('media.order.rename')}</Link>
          </>
        )}
      </p>
      {removing && (
        <section className="summary" aria-labelledby="remove-title">
          <h2 id="remove-title">{t('media.remove.title')}</h2>
          <p className="meta">{t('media.remove.hint')}</p>
          <p>
            <label>
              <input type="checkbox" checked={deleteFiles} onChange={event => setDeleteFiles(event.target.checked)} />
              {t('media.remove.files')}
            </label>
          </p>
          <div className="toolbar">
            <button type="button" className="danger" disabled={remove.isPending} onClick={() => remove.mutate({ mediaId, deleteFiles })}>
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
        onWhy={onWhy}
        onHistory={onHistory}
        fileContext={fileContext}
        onProfile={(version, qualityProfileId) => setProfile.mutate({ mediaId, versionId: version.id, qualityProfileId })}
        onFolder={(version, rootFolderId) => setFolder.mutate({ mediaId, versionId: version.id, rootFolderId })}
      />
      <ImportProgressSection mediaId={media.data.id} />
      <nav className="tabs" aria-label={t('media.tabs')}>
        {tabs.map(name => (
          <button
            key={name}
            type="button"
            className="tab"
            aria-current={tab === name ? 'page' : undefined}
            onClick={() => setParams(name === tabs[0] ? {} : { tab: name }, { replace: true })}
          >
            {t(`media.tab.${name}`)}
          </button>
        ))}
      </nav>
      {/* Every part stays mounted: a search or a scroll survives a look at another. */}
      {media.data.kind === 'series' && (
        <div className="tab-panel" hidden={tab !== 'episodes'}>
          <EpisodeOrder media={media.data} pending={reorder.isPending} onChange={groupId => reorder.mutate({ mediaId, groupId })} />
          <EpisodeJoins mediaId={mediaId} onChanged={onSuccess} />
          <Seasons
            seasons={shownSeasonsOf(media.data.units)}
            context={fileContext}
            actions={{ onMonitorUnit, onSearch: setSearched, onWhy, onHistory }}
          />
        </div>
      )}
      <div className="tab-panel" hidden={tab !== 'releases'}>
        <ReleaseSearchPanel key={media.data.id} media={media.data} />
      </div>
      <div className="tab-panel" hidden={tab !== 'history'}>
        <HistorySection mediaId={media.data.id} />
      </div>
      {why !== undefined && (
        <WhyDialog
          key={why.unitId}
          target={why}
          onInteractive={() => setSearched(media.data.units.find(unit => unit.id === why.unitId))}
          onClose={() => setWhy(undefined)}
        />
      )}
      {history !== undefined && (
        <UnitHistoryDialog
          key={history.unitId}
          target={history}
          onAll={() => setParams({ tab: 'history' }, { replace: true })}
          onClose={() => setHistory(undefined)}
        />
      )}
      {searched !== undefined && (
        <InteractiveSearch key={searched.id} media={media.data} unit={searched} onClose={() => setSearched(undefined)} />
      )}
    </Page>
  )
}

function Summary({
  media,
  onMonitor,
  onMonitorUnit,
  onSearch,
  onWhy,
  onHistory,
  fileContext,
  onProfile,
  onFolder,
}: {
  media: Media
  onMonitor: (monitored: boolean) => void
  onMonitorUnit: MonitorUnit
  onSearch: SearchUnit
  onWhy: WhyUnit
  onHistory: HistoryUnit
  fileContext: FileContext
  onProfile: SetProfile
  onFolder: SetFolder
}) {
  const film = media.units.find(unit => unit.kind === 'movie')
  // The film in detail once its files are read; their bare line until then.
  const filmFiles = film === undefined ? [] : (fileContext.files?.get(film.id) ?? [])
  const folders = useQuery({ queryKey: ROOT_FOLDERS, queryFn: listRootFolders })
  const facts = [t(`library.kind.${media.kind}`), String(media.year ?? t('library.year.unknown'))]
  if (media.originalTitle !== '' && media.originalTitle !== media.title) facts.push(media.originalTitle)
  if (media.originalLanguage !== undefined) facts.push(languageName(media.originalLanguage))
  const { held, aired } = availability(media.units)

  return (
    <section className="summary with-poster" aria-label={media.title}>
      <Poster path={media.posterPath} title={media.title} />
      <div>
        <p className="facts">
          <MonitorToggle monitored={media.monitored} name={media.title} onToggle={onMonitor} />
          {facts.map(fact => (
            <span key={fact} className="chip">
              {fact}
            </span>
          ))}
          {media.kind === 'series' && aired > 0 && (
            <span className="chip">{fill(t('library.held'), { held: String(held), aired: String(aired) })}</span>
          )}
        </p>
        <p className="overview-text">{media.overview === '' ? t('media.overview.none') : media.overview}</p>
        <dl>
          {film !== undefined && (
            <>
              <dt>{t('media.column.status')}</dt>
              <dd className="with-toggle">
                <MonitorToggle
                  monitored={film.monitored}
                  name={t('library.kind.movie')}
                  onToggle={monitored => onMonitorUnit(film, monitored)}
                />
                <Status unit={film} />
                <SearchButton name={media.title} onSearch={() => onSearch(film)} labelled />
                <WhyButton name={media.title} onWhy={() => onWhy(film)} labelled />
              </dd>
              <dt>{t('media.release')}</dt>
              <dd>{film.releaseDate === undefined ? t('media.date.unknown') : formatDate(film.releaseDate)}</dd>
              {filmFiles.map(file => (
                <FileDetailLine key={file.versionId}>
                  <FileCard
                    file={file}
                    terms={fileContext.terms(file.versionId)}
                    nameOf={fileContext.nameOf}
                    history={{ label: t('files.history.movie'), onOpen: () => onHistory(film) }}
                  />
                </FileDetailLine>
              ))}
              {fileContext.files === undefined &&
                media.files
                  ?.filter(file => file.unitId === film.id)
                  .map(file => <FileLine key={`${file.unitId}-${file.versionId}`} path={file.path} size={file.size} />)}
            </>
          )}
          <dt>{t('media.versions')}</dt>
          <dd>
            {media.versions.map(version => (
              <VersionLine key={version.id} version={version} folders={folders.data ?? []} onProfile={onProfile} onFolder={onFolder} />
            ))}
          </dd>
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

/** The file a version holds, in detail, as a line of the summary. */
function FileDetailLine({ children }: { children: ReactNode }) {
  return (
    <>
      <dt>{t('media.file')}</dt>
      <dd className="file-line">{children}</dd>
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

/** What the reason of a unit is titled with: the media, and the season or episode. */
function whyLabel(title: string, unit: Unit): string {
  if (unit.kind === 'movie') return title

  return `${title} · ${unitCode(unit)}${unit.kind === 'episode' ? ` · ${unit.title}` : ''}`
}

/** Chooses the order the episodes of a series are numbered, named and shelved in. */
function EpisodeOrder({ media, pending, onChange }: { media: Media; pending: boolean; onChange: (groupId: string) => void }) {
  const id = useId()
  const groups = media.episodeGroups ?? []
  if (groups.length === 0) return null

  return (
    <p className="episode-order">
      <label htmlFor={id}>{t('media.order')}</label>{' '}
      <select id={id} value={media.episodeGroupId ?? ''} disabled={pending} onChange={event => onChange(event.target.value)}>
        <option value="">{t('media.order.aired')}</option>
        {groups.map(group => (
          <option key={group.id} value={group.id}>
            {group.name}
          </option>
        ))}
      </select>
      <span className="meta"> {t('media.order.hint')}</span>
    </p>
  )
}
