import { useId, useState } from 'react'

import type { Grab, MediaFileDetail, Unit } from '../api/client'
import type { NameOf } from '../choice'
import { fill } from '../decision'
import { type Recap, type TermsOf, audioLanguages, languageCode, pendingGrab, recapOf } from '../files'
import { formatDate, plural, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { MonitorToggle } from '../layout/Monitored'
import { type ShownSeason, availability, formatSize, shownEpisodeNumber } from '../library'
import { ArrivalButton, FileFacts, QualityChip, ScoreCell } from './FileFacts'
import { SearchButton, Status, WhyButton } from './UnitParts'

/** What the rows of a season can ask the page for, for one of its units. */
export interface UnitActions {
  onMonitorUnit: (unit: Unit, monitored: boolean) => void
  onSearch: (unit: Unit) => void
  onWhy: (unit: Unit) => void
  onHistory: (unit: Unit) => void
}

/** The files of the media and what to read them with. */
export interface FileContext {
  /** The files by the unit they hold; undefined while they load. */
  files: Map<number, MediaFileDetail[]> | undefined
  terms: TermsOf
  grabs: readonly Grab[] | undefined
  nameOf: NameOf
  /** The name of a version, said when a unit has files in several. */
  versionName: (versionId: number) => string
}

/**
 * The seasons of a series, the latest first, each with what its files hold
 * (ADR 0046), as the series is numbered: by its episode group when it
 * follows one (ADR 0069).
 */
export function Seasons({ seasons, context, actions }: { seasons: ShownSeason[]; context: FileContext; actions: UnitActions }) {
  // The latest season first, the specials last: what is being watched now
  // sits on top.
  const ordered = [...seasons].sort((a, b) => order(b.number) - order(a.number))

  return (
    <section aria-labelledby="seasons-title">
      <h2 id="seasons-title" className="visually-hidden">
        {t('media.seasons')}
      </h2>
      {ordered.length === 0 && <p className="empty">{t('media.seasons.none')}</p>}
      <div className="season-list">
        {ordered.map((season, index) => (
          <SeasonBlock
            key={season.unit?.id ?? `shown-${season.number}`}
            season={season}
            open={index === 0}
            context={context}
            actions={actions}
          />
        ))}
      </div>
    </section>
  )
}

/** Where a season sorts: the specials after every other. */
function order(season: number): number {
  return season === 0 ? -1 : season
}

/** The title of a season the episode group cuts out of the aired ones. */
function seasonTitle(number: number): string {
  return number === 0 ? t('media.season.specials') : fill(t('media.season.numbered'), { number: String(number) })
}

function SeasonBlock({ season, open, context, actions }: { season: ShownSeason; open: boolean; context: FileContext; actions: UnitActions }) {
  // The season of the aired order this one is, which carries its controls;
  // none for a season the episode group cuts out of the aired ones.
  const { unit } = season
  const title = unit?.title ?? seasonTitle(season.number)
  const { held, aired } = availability(season.episodes)
  const count = season.episodes.length
  const seasonFiles = season.episodes.flatMap(episode => context.files?.get(episode.id) ?? [])
  // The episodes without a file that a grab is on its way for.
  const pending = season.episodes.filter(
    episode => (context.files?.get(episode.id) ?? []).length === 0 && pendingGrab(context.grabs, episode.id) !== undefined,
  )
  // The rows unfolded, by unit.
  const [unfolded, setUnfolded] = useState<ReadonlySet<number>>(() => new Set())
  const toggle = (unitId: number) =>
    setUnfolded(current => {
      const next = new Set(current)
      if (next.has(unitId)) next.delete(unitId)
      else next.add(unitId)

      return next
    })

  return (
    <details className="season" open={open}>
      <summary>
        {unit !== undefined && (
          <MonitorToggle monitored={unit.monitored} name={unit.title} onToggle={monitored => actions.onMonitorUnit(unit, monitored)} />
        )}
        <span className="title">{title}</span>
        {context.files !== undefined && <RecapChips recap={recapOf(seasonFiles, context.terms)} pending={pending.length} nameOf={context.nameOf} />}
        <span className="season-progress">
          {aired > 0 && (
            <span className="bar" data-complete={held === aired} aria-hidden="true">
              <span style={{ width: `${(held / aired) * 100}%` }} />
            </span>
          )}
          <span className="ratio">
            {held}/{count} {plural(held, 'library.available')}
          </span>
        </span>
        {unit !== undefined && (
          <span className="actions">
            <SearchButton name={unit.title} onSearch={() => actions.onSearch(unit)} />
            <WhyButton name={unit.title} onWhy={() => actions.onWhy(unit)} />
          </span>
        )}
      </summary>
      {count === 0 ? (
        <p className="empty">{t('media.episodes.none')}</p>
      ) : (
        <div className="table-wrap">
          <table className="episode-files">
            <thead>
              <tr>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('files.detail')}</span>
                </th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('monitored.yes')}</span>
                </th>
                <th scope="col" className="narrow">
                  {t('media.column.number')}
                </th>
                <th scope="col">{t('media.column.title')}</th>
                <th scope="col" className="wide-only">
                  {t('media.column.date')}
                </th>
                <th scope="col">{t('files.column.file')}</th>
                <th scope="col" className="wide-only numeric">
                  {t('files.column.size')}
                </th>
                <th scope="col">{t('files.column.score')}</th>
                <th scope="col">{t('files.column.added')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{`${t('search.interactive')}, ${t('why.open')}`}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {season.episodes.map(episode => (
                <EpisodeRows
                  key={episode.id}
                  seasonTitle={title}
                  episode={episode}
                  unfolded={unfolded.has(episode.id)}
                  onToggle={() => toggle(episode.id)}
                  context={context}
                  actions={actions}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </details>
  )
}

/** The size, the qualities, the scores, the languages and the latest arrival of the files of a season. */
function RecapChips({ recap, pending, nameOf }: { recap: Recap; pending: number; nameOf: NameOf }) {
  const shown = recap.qualities.slice(0, 3)
  const others = recap.qualities.length - shown.length

  return (
    <span className="season-recap">
      {recap.files === 0 && <span className="recap-chip">{t('files.recap.none')}</span>}
      {recap.files > 0 && (
        <>
          <span className="recap-chip">
            <b>{formatSize(recap.size)}</b>
          </span>
          {shown.map(quality => (
            <span key={quality.quality} className="recap-chip">
              <b>{quality.count}×</b> {nameOf(quality.quality)}
            </span>
          ))}
          {others > 0 && <span className="recap-chip">+{others}</span>}
          {recap.scores !== undefined && (
            <span className="recap-chip">
              {recap.scores.least === recap.scores.most
                ? fill(t('files.recap.score'), { score: String(recap.scores.least) })
                : fill(t('files.recap.scores'), { least: String(recap.scores.least), most: String(recap.scores.most) })}
              {recap.scoreCutoff !== undefined && <span className="meta"> {fill(t('files.recap.cutoff'), { cutoff: String(recap.scoreCutoff) })}</span>}
            </span>
          )}
          {recap.belowCutoff > 0 && (
            <span className="recap-chip" data-tone="warning" title={t('files.below.hint')}>
              {fill(t('files.recap.below'), { count: String(recap.belowCutoff) })}
            </span>
          )}
          <span className="recap-chip">
            {recap.languages.length === 0
              ? t('files.recap.languages.none')
              : recap.withLanguages < recap.files
                ? fill(t('files.recap.languages.some'), { languages: recap.languages.map(languageCode).join(' · '), count: String(recap.withLanguages) })
                : recap.languages.map(languageCode).join(' · ')}
          </span>
          {recap.latest !== undefined && (
            <span className="recap-chip wide-only">{fill(t('files.recap.latest'), { date: formatDate(recap.latest) })}</span>
          )}
        </>
      )}
      {pending > 0 && <span className="recap-chip">{`${pending} ${plural(pending, 'files.recap.pending')}`}</span>}
    </span>
  )
}

/** An episode, and when unfolded everything known of its files. */
function EpisodeRows({
  seasonTitle,
  episode,
  unfolded,
  onToggle,
  context,
  actions,
}: {
  seasonTitle: string
  episode: Unit
  unfolded: boolean
  onToggle: () => void
  context: FileContext
  actions: UnitActions
}) {
  const detailId = useId()
  const files = context.files?.get(episode.id) ?? []
  const file = files[0]
  const grab = file === undefined ? pendingGrab(context.grabs, episode.id) : undefined
  const name = `${seasonTitle}, ${shownEpisodeNumber(episode)}. ${episode.title}`
  const history = { label: t('files.history.episode'), onOpen: () => actions.onHistory(episode) }

  return (
    <>
      <tr data-unfolded={unfolded || undefined}>
        <td className="narrow">
          {file !== undefined && (
            <button
              type="button"
              className="icon-button"
              aria-expanded={unfolded}
              aria-controls={unfolded ? detailId : undefined}
              aria-label={`${t('files.detail')} : ${name}`}
              title={t('files.detail')}
              onClick={onToggle}
            >
              <Icon name={unfolded ? 'chevronDown' : 'chevronRight'} size={14} />
            </button>
          )}
        </td>
        <td className="narrow">
          <MonitorToggle monitored={episode.monitored} name={name} onToggle={monitored => actions.onMonitorUnit(episode, monitored)} />
        </td>
        <td className="narrow episode-number">{shownEpisodeNumber(episode)}</td>
        <th scope="row">{episode.title}</th>
        <td className="wide-only nowrap">{episode.releaseDate === undefined ? t('media.date.unknown') : formatDate(episode.releaseDate)}</td>
        <td className="nowrap">
          {file === undefined ? (
            <>
              <Status unit={episode} />
              {grab !== undefined && <span className="meta file-grab">{t(`grab.status.${grab.status}`)}</span>}
            </>
          ) : (
            <>
              <QualityChip file={file} nameOf={context.nameOf} />
              <span className="file-languages">{audioLanguages(file).map(languageCode).join(' · ')}</span>
            </>
          )}
        </td>
        <td className="wide-only numeric nowrap">{file === undefined ? <span className="meta">—</span> : formatSize(file.size)}</td>
        <td>{file === undefined ? <span className="meta">—</span> : <ScoreCell file={file} terms={context.terms(file.versionId)} />}</td>
        <td>
          {file !== undefined ? (
            <ArrivalButton file={file} history={{ label: name, onOpen: history.onOpen }} />
          ) : grab !== undefined ? (
            <button type="button" className="file-date" aria-label={`${t('files.history.open')} : ${name}`} onClick={history.onOpen}>
              {fill(t('files.date.grabbed'), { date: formatDate(grab.grabbedAt) })}
            </button>
          ) : (
            <span className="meta">—</span>
          )}
        </td>
        <td className="narrow nowrap">
          <SearchButton name={name} onSearch={() => actions.onSearch(episode)} />
          <WhyButton name={name} onWhy={() => actions.onWhy(episode)} />
        </td>
      </tr>
      {unfolded && files.length > 0 && (
        <tr className="file-detail-row" id={detailId}>
          <td colSpan={10}>
            {files.map(held => (
              <div key={held.versionId} className="file-version">
                {files.length > 1 && <p className="file-version-name">{context.versionName(held.versionId)}</p>}
                <FileFacts file={held} terms={context.terms(held.versionId)} nameOf={context.nameOf} history={history} />
              </div>
            ))}
          </td>
        </tr>
      )}
    </>
  )
}
