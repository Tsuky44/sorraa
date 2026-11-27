import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'
import { Link } from 'react-router'

import {
  type LibraryTidyDeleteReport,
  type LibraryTidyItem,
  type LibraryTidyScan,
  type TidyCategory,
  type TidyScanEvery,
  type TidyScanStep,
  clearLibraryTidyIgnores,
  deleteLibraryTidyItems,
  getLatestLibraryTidyScan,
  getLibraryTidySchedule,
  ignoreLibraryTidyItems,
  listLibraryTidyIgnores,
  scanLibraryTidy,
  setLibraryTidySchedule,
  unignoreLibraryTidyItem,
} from '../api/client'
import type { NameOf } from '../choice'
import { fill, rejectionValues } from '../decision'
import { type MessageKey, formatDateTime, language, plural, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { useModal } from '../layout/modal'
import { LIBRARY, formatSize } from '../library'
import { formatDuration, percent } from '../search'
import {
  type TidyFilter,
  type TidyGroup,
  type TidySeason,
  canInvert,
  deletionOf,
  filterTidyItems,
  foundCategories,
  freedBytes,
  groupTidyItems,
  ignoreOf,
  replacesLibraryFile,
  scanFolders,
  scanShare,
  selectedTidyBytes,
  tidyItemKey,
} from '../tidy'
import { SYSTEM_HEALTH } from '../visibility'
import { type Selection, SelectBar, SelectBox, useQualityNames, useSelection } from './ChoiceView'
import { problemText } from './problem'

const TIDY_CATEGORIES = ['duplicate', 'identical_quality', 'sample', 'extra', 'orphan', 'empty_dir'] as const satisfies readonly TidyCategory[]
const TIDY_STEPS = ['library', 'folders', 'classify'] as const satisfies readonly TidyScanStep[]
const TIDY_EVERY = ['never', 'day', 'week'] as const satisfies readonly TidyScanEvery[]
const TIDY_SCAN = ['library', 'tidy-scan'] as const
const TIDY_SCHEDULE = ['library', 'tidy-schedule'] as const
const TIDY_IGNORES = ['library', 'tidy-ignores'] as const
/** How often a running scan is read again, in milliseconds. */
const TIDY_SCAN_REFRESH = 1000
/** Past this many findings shown, the titles with more than a few start folded. */
const FOLD_PAST = 40
const FOLD_GROUPS_OVER = 3
/** How many replacements the confirmation names one by one. */
const REPLACEMENTS_NAMED = 5
const counted = new Intl.NumberFormat(language)
const size = (bytes: number) => formatSize(bytes)

/** Duplicates and useless files: a scan, what it found, two files face to face, and what to do with them (ADR 0052). */
export function TidySection() {
  const queryClient = useQueryClient()
  const nameOf = useQualityNames()
  const [category, setCategory] = useState<TidyFilter>('all')
  const [query, setQuery] = useState('')
  const [inverted, setInverted] = useState<ReadonlySet<string>>(() => new Set())
  const [folded, setFolded] = useState<ReadonlyMap<string, boolean>>(() => new Map())
  const [confirming, setConfirming] = useState(false)
  const [showIgnored, setShowIgnored] = useState(false)
  const [notice, setNotice] = useState<string>()
  const [deleted, setDeleted] = useState<LibraryTidyDeleteReport>()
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
      setDeleted(undefined)
      setNotice(undefined)
    },
  })
  const reschedule = useMutation({
    mutationFn: setLibraryTidySchedule,
    onSuccess: data => queryClient.setQueryData(TIDY_SCHEDULE, data),
  })

  const current = latest.data ?? undefined
  const running = scan.isPending || current?.status === 'running'
  const report = current?.status === 'done' ? current.report : undefined
  // A scan that ended moves the next one of the schedule.
  const ended = current?.status === 'running' ? undefined : current?.endedAt
  useEffect(() => {
    if (ended !== undefined) void queryClient.invalidateQueries({ queryKey: TIDY_SCHEDULE })
  }, [ended, queryClient])

  const items = report?.items ?? []
  const visible = filterTidyItems(items, category, query)
  const groups = groupTidyItems(visible, inverted)
  const selection = useSelection<string>(visible.map(item => tidyItemKey(item)))
  const selectedItems = visible.filter(item => selection.selected.has(tidyItemKey(item)))
  const selectedBytes = selectedTidyBytes(selectedItems, selection.selected, inverted)
  const freeable = items.reduce((sum, item) => sum + freedBytes(item, inverted.has(tidyItemKey(item))), 0)
  const foldByDefault = visible.length > FOLD_PAST

  // The server leaves out of the report what was removed or ignored: read it again.
  const reread = () => void queryClient.invalidateQueries({ queryKey: TIDY_SCAN })
  const remove = useMutation({
    mutationFn: deleteLibraryTidyItems,
    onSuccess: result => {
      setDeleted(result)
      setNotice(undefined)
      setConfirming(false)
      selection.clear()
      reread()
      void queryClient.invalidateQueries({ queryKey: LIBRARY })
      void queryClient.invalidateQueries({ queryKey: SYSTEM_HEALTH })
      void queryClient.invalidateQueries({ queryKey: ['trash'] })
    },
  })
  const ignore = useMutation({
    mutationFn: ignoreLibraryTidyItems,
    onSuccess: (_added, asked) => {
      setDeleted(undefined)
      setNotice(fill(plural(asked.length, 'tidy.ignoring.summary'), { count: counted.format(asked.length) }))
      selection.clear()
      reread()
      void queryClient.invalidateQueries({ queryKey: TIDY_IGNORES })
    },
  })

  function invert(toInvert: readonly LibraryTidyItem[]) {
    const keys = toInvert.filter(canInvert).map(item => tidyItemKey(item))
    setInverted(current => {
      const next = new Set(current)
      const every = keys.every(key => next.has(key))
      for (const key of keys) {
        if (every) next.delete(key)
        else next.add(key)
      }

      return next
    })
  }

  function isFolded(key: string, count: number): boolean {
    return folded.get(key) ?? (foldByDefault && count > FOLD_GROUPS_OVER)
  }

  function foldAll(fold: boolean) {
    setFolded(new Map(groups.map(group => [group.key, fold])))
  }

  function selectSafe() {
    const safe = visible.filter(item => {
      const key = tidyItemKey(item)
      if (item.category === 'sample' || item.category === 'empty_dir') return true

      return (
        item.category === 'duplicate' &&
        !inverted.has(key) &&
        item.foundBetter !== true &&
        (item.keptBecause === 'library_file' || item.keptBecause === 'identical_copy')
      )
    })
    const keys = safe.map(item => tidyItemKey(item)).filter(key => !selection.selected.has(key))
    if (keys.length > 0) selection.toggleMany(keys)
  }

  const failure = scan.error ?? remove.error ?? ignore.error ?? latest.error ?? reschedule.error
  const invertible = selectedItems.filter(canInvert)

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
      {current?.status === 'failed' && <p className="error">{fill(t('tidy.progress.failed'), { error: current.error ?? '' })}</p>}

      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <div role="status" className="notice">
        {deleted !== undefined && <DeletedNotice report={deleted} />}
        {notice}
      </div>

      {report === undefined && !running && latest.isSuccess && <p className="empty">{t('tidy.empty.unscanned')}</p>}

      {report !== undefined && !running && (
        <>
          <p className="facts">
            {current?.endedAt !== undefined && (
              <span className="chip">
                {fill(t(current.scheduled ? 'tidy.stats.ended.scheduled' : 'tidy.stats.ended'), {
                  duration: formatDuration(current.durationMs / 1000),
                  date: formatDateTime(current.endedAt),
                })}
              </span>
            )}
            <span className="chip">{fill(t('tidy.stats.roots'), { count: counted.format(report.rootsScanned) })}</span>
            <span className="chip">{fill(t('tidy.stats.media'), { count: counted.format(report.mediaScanned) })}</span>
            <span className="chip">
              <strong>{fill(plural(items.length, 'tidy.stats.found'), { count: counted.format(items.length), size: size(freeable) })}</strong>
            </span>
            {report.ignored > 0 && (
              <span className="chip">{fill(plural(report.ignored, 'tidy.stats.ignored'), { count: counted.format(report.ignored) })}</span>
            )}
          </p>

          {report.skippedRoots.length > 0 && (
            <p className="meta">{fill(t('health.rescan.skipped'), { roots: report.skippedRoots.join(', ') })}</p>
          )}
          {report.truncated && <p className="meta">{t('tidy.truncated')}</p>}

          <div className="toolbar tidy-filters">
            <div className="segmented" role="group" aria-label={t('tidy.filter.category')}>
              <button type="button" aria-pressed={category === 'all'} onClick={() => setCategory('all')}>
                {t('tidy.filter.all')}
                <span className="count">{counted.format(items.length)}</span>
              </button>
              {TIDY_CATEGORIES.map(cat => {
                const count = items.filter(item => item.category === cat).length
                if (count === 0) return null

                return (
                  <button key={cat} type="button" aria-pressed={category === cat} onClick={() => setCategory(cat)}>
                    {t(`tidy.category.${cat}`)}
                    <span className="count">{counted.format(count)}</span>
                  </button>
                )
              })}
            </div>
            <label htmlFor={searchId} className="visually-hidden">
              {t('tidy.filter.search')}
            </label>
            <input id={searchId} type="search" placeholder={t('tidy.filter.search')} value={query} onChange={event => setQuery(event.target.value)} />
            <span className="spacer" />
            <button type="button" className="ghost" title={t('tidy.select.safe.hint')} onClick={selectSafe} disabled={visible.length === 0}>
              {t('tidy.select.safe')}
            </button>
            <button type="button" className="ghost" onClick={() => foldAll(!groups.every(group => isFolded(group.key, group.items.length)))}>
              {groups.every(group => isFolded(group.key, group.items.length)) ? t('tidy.expand.all') : t('tidy.collapse.all')}
            </button>
            <button type="button" className="quiet" onClick={() => setShowIgnored(true)}>
              {fill(t('tidy.ignored.open'), { count: counted.format(report.ignored) })}
            </button>
          </div>

          <SelectBar selection={selection}>
            <span className="tidy-selected-freed">{fill(t('tidy.select.freed'), { size: size(selectedBytes) })}</span>
            <button type="button" className="danger" disabled={remove.isPending} onClick={() => setConfirming(true)}>
              <Icon name="trash" size={16} />
              {t('tidy.action.delete')}
            </button>
            <button type="button" className="quiet" disabled={invertible.length === 0} title={t('tidy.action.invert.hint')} onClick={() => invert(invertible)}>
              {`⇄ ${t('tidy.action.invert')}`}
            </button>
            <button
              type="button"
              className="quiet"
              disabled={ignore.isPending}
              title={t('tidy.action.ignore.hint')}
              onClick={() => ignore.mutate(selectedItems.map(item => ignoreOf(item)))}
            >
              {t('tidy.action.ignore')}
            </button>
          </SelectBar>

          {items.length === 0 ? (
            <p className="empty">{t('tidy.none')}</p>
          ) : visible.length === 0 ? (
            <p className="empty">{t('tidy.filter.none')}</p>
          ) : (
            <>
              <div className="tidy-list">
                <div className="tidy-list-head" aria-hidden="true">
                  <span />
                  <span>{t('tidy.column.item')}</span>
                  <span className="tidy-freed">{t('tidy.column.freed')}</span>
                  <span />
                </div>
                {groups.map(group => (
                  <TidyGroupView
                    key={group.key}
                    group={group}
                    selection={selection}
                    inverted={inverted}
                    nameOf={nameOf}
                    folded={isFolded(group.key, group.items.length)}
                    isFolded={isFolded}
                    onFold={(key, fold) => setFolded(current => new Map(current).set(key, fold))}
                    onInvert={item => invert([item])}
                    onIgnore={item => ignore.mutate([ignoreOf(item)])}
                    ignoring={ignore.isPending}
                  />
                ))}
              </div>
              <p className="meta tidy-freed-hint">{t('tidy.freed.hint')}</p>
            </>
          )}
        </>
      )}

      {confirming && (
        <TidyDeleteDialog
          items={selectedItems}
          inverted={inverted}
          nameOf={nameOf}
          pending={remove.isPending}
          onCancel={() => setConfirming(false)}
          onConfirm={permanent =>
            remove.mutate({ permanent, items: selectedItems.map(item => deletionOf(item, inverted.has(tidyItemKey(item)))) })
          }
        />
      )}
      {showIgnored && <TidyIgnoredDialog onClose={() => setShowIgnored(false)} />}
    </section>
  )
}

/** What a deletion did: how much it freed, the replacements, and what failed. */
function DeletedNotice({ report }: { report: LibraryTidyDeleteReport }) {
  return (
    <>
      {fill(plural(report.deleted, 'tidy.deleted.summary'), { count: counted.format(report.deleted), size: size(report.bytesFreed) })}
      {report.replaced > 0 && ` ${fill(plural(report.replaced, 'tidy.deleted.replaced'), { count: counted.format(report.replaced) })}`}
      {report.failed.length > 0 && (
        <>
          {` ${fill(plural(report.failed.length, 'tidy.deleted.failed'), { count: counted.format(report.failed.length) })}`}
          <ul className="tidy-failures">
            {report.failed.map(failure => (
              <li key={`${failure.rootFolderId}:${failure.path}`}>
                <span className="path">{failure.path}</span> <span className="meta">{failure.error}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  )
}

/** How many findings of each category a list holds: "73 doublons · 11 bonus". */
function countsText(items: readonly LibraryTidyItem[]): string {
  return TIDY_CATEGORIES.map(category => {
    const count = items.filter(item => item.category === category).length

    return count === 0 ? '' : fill(plural(count, `tidy.count.${category}`), { count: counted.format(count) })
  })
    .filter(text => text !== '')
    .join(' · ')
}

function freedOf(items: readonly LibraryTidyItem[], inverted: ReadonlySet<string>): number {
  return items.reduce((sum, item) => sum + freedBytes(item, inverted.has(tidyItemKey(item))), 0)
}

/** The box of a group header: ticks all its findings, half ticked when only some are. */
function GroupBox({ selection, keys, name }: { selection: Selection<string>; keys: string[]; name: string }) {
  const ticked = keys.filter(key => selection.selected.has(key)).length

  return (
    <input
      type="checkbox"
      aria-label={fill(t('select.row'), { name })}
      checked={keys.length > 0 && ticked === keys.length}
      ref={box => {
        if (box !== null) box.indeterminate = ticked > 0 && ticked < keys.length
      }}
      onChange={() => selection.toggleMany(keys)}
    />
  )
}

function FoldButton({ folded, name, onFold }: { folded: boolean; name: string; onFold: (fold: boolean) => void }) {
  return (
    <button
      type="button"
      className="ghost tidy-fold"
      aria-expanded={!folded}
      aria-label={fill(t(folded ? 'tidy.toggle.expand' : 'tidy.toggle.collapse'), { name })}
      onClick={() => onFold(!folded)}
    >
      <Icon name='forward' size={14} />
    </button>
  )
}

interface GroupProps {
  group: TidyGroup
  selection: Selection<string>
  inverted: ReadonlySet<string>
  nameOf: NameOf
  folded: boolean
  isFolded: (key: string, count: number) => boolean
  onFold: (key: string, fold: boolean) => void
  onInvert: (item: LibraryTidyItem) => void
  onIgnore: (item: LibraryTidyItem) => void
  ignoring: boolean
}

/** A title, or a folder no title claims: its header, its seasons, its findings. */
function TidyGroupView({ group, selection, inverted, nameOf, folded, isFolded, onFold, onInvert, onIgnore, ignoring }: GroupProps) {
  const kind = group.mediaKind === undefined ? t('tidy.kind.folder') : t(`tidy.kind.${group.mediaKind}`)
  const seasons = group.seasons.some(season => season.number !== undefined)

  return (
    <section className="tidy-group" aria-label={group.title}>
      <div className="tidy-group-head">
        <GroupBox selection={selection} keys={group.items.map(item => tidyItemKey(item))} name={group.title} />
        <h3>
          <FoldButton folded={folded} name={group.title} onFold={fold => onFold(group.key, fold)} />
          {group.mediaId === undefined ? <bdi>{group.title}</bdi> : <Link to={`/media/${group.mediaId}`}>{group.title}</Link>}
          <span className="meta">{` ${kind} · ${countsText(group.items)}`}</span>
        </h3>
        <span className="tidy-freed">
          <strong>{size(freedOf(group.items, inverted))}</strong>
        </span>
        <span />
      </div>
      {!folded &&
        group.seasons.map(season => (
          <TidySeasonView
            key={season.key}
            season={season}
            heading={seasons}
            selection={selection}
            inverted={inverted}
            nameOf={nameOf}
            folded={seasons && isFolded(season.key, 0)}
            onFold={fold => onFold(season.key, fold)}
            onInvert={onInvert}
            onIgnore={onIgnore}
            ignoring={ignoring}
          />
        ))}
    </section>
  )
}

function seasonName(season: TidySeason): string {
  if (season.number === undefined) return t('tidy.season.none')
  if (season.number === 0) return t('tidy.season.specials')

  return fill(t('tidy.season'), { number: String(season.number) })
}

function TidySeasonView({
  season,
  heading,
  selection,
  inverted,
  nameOf,
  folded,
  onFold,
  onInvert,
  onIgnore,
  ignoring,
}: {
  season: TidySeason
  heading: boolean
  selection: Selection<string>
  inverted: ReadonlySet<string>
  nameOf: NameOf
  folded: boolean
  onFold: (fold: boolean) => void
  onInvert: (item: LibraryTidyItem) => void
  onIgnore: (item: LibraryTidyItem) => void
  ignoring: boolean
}) {
  const name = seasonName(season)

  return (
    <>
      {heading && (
        <div className="tidy-season-head">
          <GroupBox selection={selection} keys={season.items.map(item => tidyItemKey(item))} name={name} />
          <h4>
            <FoldButton folded={folded} name={name} onFold={onFold} />
            {name}
            <span className="meta">{` · ${countsText(season.items)}`}</span>
          </h4>
          <span className="tidy-freed">{size(freedOf(season.items, inverted))}</span>
          <span />
        </div>
      )}
      {!folded && (
        <ul className="tidy-rows">
          {season.items.map(item => {
            const key = tidyItemKey(item)

            return (
              <TidyRow
                key={key}
                item={item}
                selection={selection}
                inverted={inverted.has(key)}
                nameOf={nameOf}
                onInvert={() => onInvert(item)}
                onIgnore={() => onIgnore(item)}
                ignoring={ignoring}
              />
            )
          })}
        </ul>
      )}
    </>
  )
}

/** S07E07 · Le Dragon et le Loup, Film, or the category of what belongs to no unit. */
function unitLabel(item: LibraryTidyItem): string {
  const two = (n: number) => String(n).padStart(2, '0')
  if (item.episodeNumber !== undefined && item.seasonNumber !== undefined) {
    const code = `S${two(item.seasonNumber)}E${two(item.episodeNumber)}`

    return item.unitTitle === undefined ? code : `${code} · ${item.unitTitle}`
  }
  if (item.mediaKind === 'movie' && (item.category === 'duplicate' || item.category === 'identical_quality')) return t('tidy.unit.movie')

  return t(`tidy.category.${item.category}`)
}

/** One side of a pair, or the one file or folder of a finding. */
interface FileSide {
  path: string
  size: number
  quality?: string
  resolution?: number
  languages?: string[]
  score?: number
  library: boolean
  dir?: boolean
  nonVideoFiles?: number
}

function foundSide(item: LibraryTidyItem): FileSide {
  const side: FileSide = { path: item.path, size: item.size, library: item.mediaFileId !== undefined, dir: item.isDir }
  if (item.candidateQuality !== undefined) side.quality = item.candidateQuality
  if (item.candidateResolution !== undefined) side.resolution = item.candidateResolution
  if (item.candidateLanguages !== undefined) side.languages = item.candidateLanguages
  if (item.candidateFormatScore !== undefined) side.score = item.candidateFormatScore
  if (item.nonVideoFiles !== undefined) side.nonVideoFiles = item.nonVideoFiles

  return side
}

function keptSide(item: LibraryTidyItem): FileSide {
  const side: FileSide = { path: item.keptPath ?? '', size: item.keptSize ?? 0, library: item.keptMediaFileId !== undefined }
  if (item.keptQuality !== undefined) side.quality = item.keptQuality
  if (item.keptResolution !== undefined) side.resolution = item.keptResolution
  if (item.keptLanguages !== undefined) side.languages = item.keptLanguages
  if (item.keptFormatScore !== undefined) side.score = item.keptFormatScore

  return side
}

function qualityText(side: FileSide, nameOf: NameOf): string | undefined {
  if (side.quality !== undefined && side.quality !== 'unknown') return nameOf(side.quality)
  if (side.resolution !== undefined) return fill(t('tidy.fact.noSource'), { resolution: String(side.resolution) })
  if (side.quality === 'unknown') return t('tidy.fact.unknown')

  return undefined
}

function languagesText(languages: readonly string[] | undefined): string {
  if (languages === undefined || languages.length === 0) return t('tidy.fact.noLanguage')

  return languages.map(language => (language === 'multi' ? 'Multi' : language.toUpperCase())).join(' + ')
}

function FileCard({ side, keep, nameOf }: { side: FileSide; keep: boolean; nameOf: NameOf }) {
  const slash = side.path.lastIndexOf('/')
  const name = side.dir === true ? `${side.path.slice(slash + 1)}/` : side.path.slice(slash + 1)
  const folder = slash < 0 ? '' : `${side.path.slice(0, slash)}/`
  const quality = qualityText(side, nameOf)

  return (
    <div className="tidy-file" data-side={keep ? 'keep' : 'delete'}>
      <div className="tidy-verb">
        {keep ? <Icon name="check" size={12} /> : <Icon name="close" size={12} />}
        {keep ? t('tidy.side.keep') : side.dir === true ? t('tidy.side.deleteDir') : t('tidy.side.delete')}
        {side.library && <span className="tidy-tag" data-tone="library">{t('tidy.library')}</span>}
      </div>
      <div className="path tidy-name">
        <bdi>{name}</bdi>
      </div>
      {folder !== '' && (
        <div className="path meta tidy-dir">
          <bdi>{folder}</bdi>
        </div>
      )}
      <div className="tidy-file-facts">
        {side.dir === true ? (
          <>
            <span>{t('tidy.fact.noVideo')}</span>
            {side.nonVideoFiles !== undefined && side.nonVideoFiles > 0 && (
              <span>{fill(plural(side.nonVideoFiles, 'tidy.fact.nonVideo'), { count: counted.format(side.nonVideoFiles) })}</span>
            )}
            <strong>{size(side.size)}</strong>
          </>
        ) : (
          <>
            {quality !== undefined && <strong>{quality}</strong>}
            <strong>{size(side.size)}</strong>
            {(quality !== undefined || side.languages !== undefined) && <span>{languagesText(side.languages)}</span>}
            {side.score !== undefined && <span>{fill(t('tidy.fact.score'), { score: counted.format(side.score) })}</span>}
          </>
        )}
      </div>
    </div>
  )
}

/** Why a finding keeps what it keeps, or what it is when it pairs nothing. */
function whyText(item: LibraryTidyItem, inverted: boolean, nameOf: NameOf): { text: string; warn: boolean } {
  if (inverted && canInvert(item)) {
    if (replacesLibraryFile(item, true)) return { text: fill(t('tidy.why.inverted.replace'), { unit: unitName(item) }), warn: true }
    if (item.category === 'identical_quality') return { text: t('tidy.why.inverted.version'), warn: false }

    return { text: t('tidy.why.inverted'), warn: false }
  }
  if (item.keptPath === undefined) {
    switch (item.category) {
      case 'sample':
        return { text: t('tidy.why.sample'), warn: false }
      case 'extra':
        return { text: t('tidy.why.extra'), warn: false }
      case 'empty_dir':
        return { text: t('tidy.why.empty_dir'), warn: false }
      default:
        return { text: t('tidy.why.orphan'), warn: false }
    }
  }
  if (item.category === 'identical_quality') return { text: t('tidy.why.identical_quality'), warn: false }
  switch (item.keptBecause) {
    case 'identical_copy':
      return { text: t(item.keptMediaFileId === undefined ? 'tidy.why.identical.other' : 'tidy.why.identical'), warn: false }
    case 'larger':
      return { text: t('tidy.why.larger'), warn: false }
    default: {
      const profile = item.profileName ?? ''
      if (item.foundBetter === true) return { text: fill(t('tidy.why.library.better'), { profile }), warn: true }
      const reasons = (item.foundRejections ?? []).map(rejection =>
        fill(t(`reject.${rejection.reason}`), rejectionValues(rejection, nameOf, formatDateTime, reason => t(`pause.${reason}` as MessageKey))),
      )

      return reasons.length === 0
        ? { text: t('tidy.why.library'), warn: false }
        : { text: fill(t('tidy.why.library.rejected'), { profile, reasons: reasons.join(' ') }), warn: false }
    }
  }
}

/** The film or episode a replacement takes the place of: "Game of Thrones S07E06". */
function unitName(item: LibraryTidyItem): string {
  const two = (n: number) => String(n).padStart(2, '0')
  const title = item.mediaTitle ?? ''
  if (item.seasonNumber !== undefined && item.episodeNumber !== undefined) return `${title} S${two(item.seasonNumber)}E${two(item.episodeNumber)}`

  return title
}

function TidyRow({
  item,
  selection,
  inverted,
  nameOf,
  onInvert,
  onIgnore,
  ignoring,
}: {
  item: LibraryTidyItem
  selection: Selection<string>
  inverted: boolean
  nameOf: NameOf
  onInvert: () => void
  onIgnore: () => void
  ignoring: boolean
}) {
  const key = tidyItemKey(item)
  const pair = canInvert(item)
  const swapped = pair && inverted
  const found = foundSide(item)
  const why = whyText(item, swapped, nameOf)
  const freedFrom = !pair ? undefined : swapped ? (item.keptMediaFileId === undefined ? 'tidy.freed.other' : 'tidy.freed.library') : 'tidy.freed.found'
  const label = unitLabel(item)
  const category = t(`tidy.category.${item.category}`)

  return (
    <li className="tidy-row" data-selected={selection.selected.has(key)}>
      <SelectBox selection={selection} id={key} name={item.path} />
      <div className="tidy-row-main">
        <div className="tidy-row-head">
          <strong>{label}</strong>
          {label !== category && (
            <span className="tidy-tag" data-tone={item.category === 'duplicate' || item.category === 'identical_quality' ? 'warning' : 'muted'}>
              {category}
            </span>
          )}
          {swapped && <span className="tidy-tag" data-tone="inverted">{`⇄ ${t('tidy.flag.inverted')}`}</span>}
          {swapped && replacesLibraryFile(item, true) && <span className="tidy-tag" data-tone="warning">{t('tidy.flag.replaces')}</span>}
          {!swapped && item.foundBetter === true && <span className="tidy-tag" data-tone="warning">{t('tidy.flag.better')}</span>}
          {item.keptBecause === 'identical_copy' && <span className="tidy-tag" data-tone="success">{t('tidy.flag.identical')}</span>}
        </div>
        {pair ? (
          <div className="tidy-pair">
            <FileCard side={swapped ? keptSide(item) : found} keep={false} nameOf={nameOf} />
            <span className="tidy-swap" aria-hidden="true">
              ⇄
            </span>
            <FileCard side={swapped ? found : keptSide(item)} keep nameOf={nameOf} />
          </div>
        ) : (
          <FileCard side={found} keep={false} nameOf={nameOf} />
        )}
        <p className="tidy-why" data-warn={why.warn}>
          <Icon name='info' size={14} />
          <span>
            {why.text}
            {item.category === 'orphan' && item.keptPath === undefined && (
              <>
                {' '}
                <Link to={`/root-folders/${item.rootFolderId}/import`}>{t('tidy.why.orphan.import')}</Link>
              </>
            )}
          </span>
        </p>
      </div>
      <div className="tidy-freed">
        <strong>{size(freedBytes(item, swapped))}</strong>
        {freedFrom !== undefined && <span className="meta">{t(freedFrom)}</span>}
      </div>
      <div className="tidy-row-actions">
        {pair && (
          <button type="button" className="quiet" title={t('tidy.action.invert.hint')} onClick={onInvert}>
            {swapped ? t('tidy.action.uninvert') : `⇄ ${t('tidy.action.invert')}`}
          </button>
        )}
        <button type="button" className="ghost" title={t('tidy.action.ignore.hint')} disabled={ignoring} onClick={onIgnore}>
          {t('tidy.action.ignore')}
        </button>
      </div>
    </li>
  )
}

/** Deleting the selected findings, with what goes, what it frees, and each library file replaced. */
function TidyDeleteDialog({
  items,
  inverted,
  nameOf,
  pending,
  onCancel,
  onConfirm,
}: {
  items: readonly LibraryTidyItem[]
  inverted: ReadonlySet<string>
  nameOf: NameOf
  pending: boolean
  onCancel: () => void
  onConfirm: (permanent: boolean) => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const [permanent, setPermanent] = useState(false)
  useModal(dialog)

  const turned = (item: LibraryTidyItem) => inverted.has(tidyItemKey(item))
  const replaced = items.filter(item => replacesLibraryFile(item, turned(item)))
  const dirs = items.filter(item => item.isDir)
  const library = items.filter(item => !replacesLibraryFile(item, turned(item)) && deletionOf(item, turned(item)).mediaFileId !== undefined)
  const found = items.filter(item => !item.isDir && !replaced.includes(item) && !library.includes(item))
  const total = items.reduce((sum, item) => sum + freedBytes(item, turned(item)), 0)
  const freedBy = (list: readonly LibraryTidyItem[]) => size(list.reduce((sum, item) => sum + freedBytes(item, turned(item)), 0))
  const values = { count: counted.format(items.length), size: size(total) }
  const lines: [Parameters<typeof plural>[1], readonly LibraryTidyItem[]][] = [
    ['tidy.confirm.found', found],
    ['tidy.confirm.dirs', dirs],
    ['tidy.confirm.library', library],
    ['tidy.confirm.replaced', replaced],
  ]

  return (
    <dialog ref={dialog} className="confirm-dialog tidy-confirm" aria-labelledby={titleId} onClose={onCancel}>
      <form
        method="dialog"
        onSubmit={event => {
          event.preventDefault()
          onConfirm(permanent)
        }}
      >
        <h2 id={titleId}>{fill(plural(items.length, 'tidy.confirm.title'), values)}</h2>
        <ul className="tidy-confirm-lines">
          {lines.map(([base, list]) =>
            list.length === 0 ? null : (
              <li key={base}>{fill(plural(list.length, base), { count: counted.format(list.length), size: freedBy(list) })}</li>
            ),
          )}
        </ul>
        {replaced.length > 0 && (
          <div className="tidy-replace-box">
            <strong>{t('tidy.confirm.replace.title')}</strong>
            <ul>
              {replaced.slice(0, REPLACEMENTS_NAMED).map(item => (
                <li key={tidyItemKey(item)}>
                  {fill(t('tidy.confirm.replace.item'), {
                    title: item.mediaTitle ?? '',
                    unit: unitName(item).slice((item.mediaTitle ?? '').length).trim(),
                    from: qualityText(keptSide(item), nameOf) ?? '',
                    fromSize: size(item.keptSize ?? 0),
                    to: qualityText(foundSide(item), nameOf) ?? '',
                    toSize: size(item.size),
                  })}
                </li>
              ))}
            </ul>
            {replaced.length > REPLACEMENTS_NAMED && (
              <p className="meta">{fill(t('tidy.confirm.replace.more'), { count: counted.format(replaced.length - REPLACEMENTS_NAMED) })}</p>
            )}
          </div>
        )}
        <label className="option">
          <input type="radio" name="tidy-delete" checked={!permanent} onChange={() => setPermanent(false)} />
          <span>
            {t('tidy.confirm.trash')}
            <br />
            <span className="meta">{t('tidy.confirm.trash.hint')}</span>
          </span>
        </label>
        <label className="option">
          <input type="radio" name="tidy-delete" checked={permanent} onChange={() => setPermanent(true)} />
          <span>
            {t('tidy.confirm.permanent')}
            <br />
            <span className="meta">{t('tidy.confirm.permanent.hint')}</span>
          </span>
        </label>
        <div className="actions">
          <button type="button" className="quiet" onClick={() => dialog.current?.close()}>
            {t('tidy.confirm.cancel')}
          </button>
          <button type="submit" className="danger" disabled={pending || items.length === 0}>
            {pending ? t('tidy.deleting') : fill(plural(items.length, 'tidy.confirm.button'), values)}
          </button>
        </div>
      </form>
    </dialog>
  )
}

/** The findings the scans leave out, to bring back one by one or all at once. */
function TidyIgnoredDialog({ onClose }: { onClose: () => void }) {
  const queryClient = useQueryClient()
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const [clearing, setClearing] = useState(false)
  const [back, setBack] = useState(false)
  useModal(dialog)

  const ignored = useInfiniteQuery({
    queryKey: TIDY_IGNORES,
    queryFn: ({ pageParam }) => listLibraryTidyIgnores(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: page => page.nextCursor,
  })
  const changed = () => {
    setBack(true)
    void queryClient.invalidateQueries({ queryKey: TIDY_IGNORES })
  }
  const unignore = useMutation({ mutationFn: unignoreLibraryTidyItem, onSuccess: changed })
  const clear = useMutation({
    mutationFn: clearLibraryTidyIgnores,
    onSuccess: () => {
      setClearing(false)
      changed()
    },
  })
  const list = ignored.data?.pages.flatMap(page => page.items) ?? []
  const total = ignored.data?.pages[0]?.total ?? 0
  const failure = ignored.error ?? unignore.error ?? clear.error

  return (
    <dialog ref={dialog} className="confirm-dialog tidy-ignored" aria-labelledby={titleId} onClose={onClose}>
      <h2 id={titleId}>{fill(plural(total, 'tidy.ignored.title'), { count: counted.format(total) })}</h2>
      <p className="meta">{t('tidy.ignored.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <p role="status" className="notice">
        {back ? t('tidy.ignored.back') : ''}
      </p>
      {ignored.isSuccess && list.length === 0 ? (
        <p className="empty">{t('tidy.ignored.none')}</p>
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('tidy.ignored.column.item')}</th>
                <th scope="col">{t('tidy.ignored.column.category')}</th>
                <th scope="col">{t('tidy.ignored.column.at')}</th>
                <th scope="col">
                  <span className="visually-hidden">{t('tidy.ignored.unignore')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {list.map(entry => (
                <tr key={entry.id}>
                  <th scope="row">
                    <div className="path">
                      <bdi>{entry.path}</bdi>
                    </div>
                    <div className="meta">
                      <bdi>{entry.rootPath}</bdi>
                      {entry.mediaTitle !== undefined && ` · ${entry.mediaTitle}`}
                      {entry.keptPath !== undefined && ` · ${fill(t('tidy.ignored.of'), { path: entry.keptPath })}`}
                    </div>
                  </th>
                  <td>{t(`tidy.category.${entry.category}`)}</td>
                  <td className="nowrap">{formatDateTime(entry.ignoredAt)}</td>
                  <td className="narrow">
                    <button type="button" className="quiet" disabled={unignore.isPending} onClick={() => unignore.mutate(entry.id)}>
                      {t('tidy.ignored.unignore')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {ignored.hasNextPage && (
        <button type="button" className="quiet" disabled={ignored.isFetchingNextPage} onClick={() => void ignored.fetchNextPage()}>
          {t('tidy.ignored.more')}
        </button>
      )}
      <div className="actions">
        {total > 0 &&
          (clearing ? (
            <>
              <span className="meta">{t('tidy.ignored.clear.confirm')}</span>
              <button type="button" className="danger" disabled={clear.isPending} onClick={() => clear.mutate()}>
                {t('tidy.ignored.clear.yes')}
              </button>
              <button type="button" className="quiet" onClick={() => setClearing(false)}>
                {t('tidy.confirm.cancel')}
              </button>
            </>
          ) : (
            <button type="button" className="danger" onClick={() => setClearing(true)}>
              {t('tidy.ignored.clear')}
            </button>
          ))}
        <span className="spacer" />
        <button type="button" className="quiet" onClick={() => dialog.current?.close()}>
          {t('tidy.ignored.close')}
        </button>
      </div>
    </dialog>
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
                <span className="ratio tidy-scan-files">{fill(t('tidy.progress.files'), { count: counted.format(root.files) })}</span>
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
            <span className="ratio">· {size(scan.foundBytes)}</span>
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
        <span className="meta">{soon ? t('tidy.schedule.soon') : fill(t('tidy.schedule.next'), { date: formatDateTime(next) })}</span>
      )}
    </div>
  )
}
