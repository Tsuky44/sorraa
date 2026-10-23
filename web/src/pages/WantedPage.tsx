import { useInfiniteQuery, useMutation, useQuery } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import {
  type WantedUnit,
  listCutoffUnmet,
  listMissing,
  listQualities,
  listQualityProfiles,
  searchMedia,
} from '../api/client'
import { formatDate, formatDateTime, t } from '../i18n'
import { Page } from '../layout/Layout'
import {
  NO_FILTERS,
  type WantedFilters,
  describe,
  filtersOf,
  isFiltered,
  paramsOf,
  queryOf,
  wantedLabel,
} from '../visibility'
import { problemText } from './problem'
import { QUALITY_PROFILES } from './QualityProfilesSection'
import { WhyDialog, type WhyTarget } from './WhyDialog'

/** The two lists of what the library is short of. */
const TABS = ['missing', 'cutoff'] as const
type Tab = (typeof TABS)[number]

const LISTS = { missing: listMissing, cutoff: listCutoffUnmet } as const

/**
 * What the library is short of: the films and episodes no file is held of,
 * and those whose file is below the target of its profile. Each line says how
 * the last search for it ended, why, and looks for it again in one click.
 */
export function WantedPage() {
  const [params, setParams] = useSearchParams()
  const tab: Tab = params.get('tab') === 'cutoff' ? 'cutoff' : 'missing'
  const filters = filtersOf(params)
  const [why, setWhy] = useState<WhyTarget>()
  // The media a search was queued for since the page opened.
  const [queued, setQueued] = useState<ReadonlySet<number>>(new Set())
  const search = useMutation({
    mutationFn: searchMedia,
    onSuccess: (_, mediaId) => setQueued(current => new Set(current).add(mediaId)),
  })
  const list = useInfiniteQuery({
    queryKey: ['wanted', tab, filters],
    queryFn: ({ pageParam }) => LISTS[tab]({ ...queryOf(filters), ...(pageParam === '' ? {} : { cursor: pageParam }) }),
    initialPageParam: '',
    getNextPageParam: page => page.nextCursor,
  })
  const units = list.data?.pages.flatMap(page => page.items) ?? []

  const go = (nextTab: Tab, next: WantedFilters) => setParams({ ...(nextTab === 'cutoff' ? { tab: 'cutoff' } : {}), ...paramsOf(next) })

  return (
    <Page title={t('wanted.title')}>
      <nav aria-label={t('wanted.tabs')} className="tabs">
        {TABS.map(name => (
          <button key={name} type="button" className="tab" aria-current={tab === name ? 'page' : undefined} onClick={() => go(name, filters)}>
            {t(`wanted.tab.${name}`)}
          </button>
        ))}
      </nav>
      <p className="meta">{t(`wanted.intro.${tab}`)}</p>
      <Filters filters={filters} onChange={next => go(tab, next)} />
      <p role="alert" className="error">
        {list.isError ? problemText(list.error) : search.isError ? problemText(search.error) : ''}
      </p>
      <div aria-live="polite">
        {list.isSuccess && units.length === 0 && (
          <p className="empty">{isFiltered(filters) ? t('wanted.none.filtered') : t(`wanted.none.${tab}`)}</p>
        )}
      </div>
      {units.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('wanted.column.title')}</th>
                <th scope="col">{t('wanted.column.release')}</th>
                {tab === 'cutoff' && <WantedHeldHeads />}
                <th scope="col">{t('wanted.column.last')}</th>
                <th scope="col">
                  <span className="visually-hidden">{t('wanted.column.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {units.map(unit => (
                <WantedRow
                  key={`${unit.unitId}-${unit.versionId}`}
                  unit={unit}
                  tab={tab}
                  queued={queued.has(unit.mediaId)}
                  searching={search.isPending && search.variables === unit.mediaId}
                  onSearch={() => search.mutate(unit.mediaId)}
                  onWhy={() => setWhy({ mediaId: unit.mediaId, unitId: unit.unitId, label: wantedLabel(unit) })}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
      {list.hasNextPage && (
        <p>
          <button type="button" className="quiet" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
            {list.isFetchingNextPage ? t('wanted.more.pending') : t('wanted.more')}
          </button>
        </p>
      )}
      {why !== undefined && <WhyDialog key={`${why.mediaId}-${why.unitId}`} target={why} onClose={() => setWhy(undefined)} />}
    </Page>
  )
}

function WantedHeldHeads() {
  return (
    <>
      <th scope="col">{t('wanted.column.held')}</th>
      <th scope="col">{t('wanted.column.cutoff')}</th>
    </>
  )
}

function WantedRow({
  unit,
  tab,
  queued,
  searching,
  onSearch,
  onWhy,
}: {
  unit: WantedUnit
  tab: Tab
  queued: boolean
  searching: boolean
  onSearch: () => void
  onWhy: () => void
}) {
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })
  const nameOf = (id: string | undefined) => qualities.data?.find(quality => quality.id === id)?.name ?? id ?? ''
  const label = wantedLabel(unit)

  return (
    <tr>
      <th scope="row">
        <Link to={`/media/${unit.mediaId}`}>{label}</Link>
        {unit.versionName !== '' && unit.versionName !== 'Default' && <span className="meta"> · {unit.versionName}</span>}
      </th>
      <td className="nowrap">{unit.releaseDate === undefined ? '' : formatDate(unit.releaseDate)}</td>
      {tab === 'cutoff' && (
        <>
          <td>{nameOf(unit.heldQuality)}</td>
          <td>
            {nameOf(unit.cutoff)}
            {unit.upgradesAllowed === false && <span className="meta"> · {t('wanted.upgrades.off')}</span>}
          </td>
        </>
      )}
      <td>
        {unit.lastSearchAt === undefined || unit.lastOutcome === undefined ? (
          <span className="meta">{t('wanted.last.never')}</span>
        ) : (
          <>
            <span className="status" data-verdict={unit.lastOutcome === 'accepted' ? 'accepted' : 'rejected'}>
              {describe('why.outcome.short', unit.lastOutcome)}
            </span>
            <br />
            <span className="meta">{formatDateTime(unit.lastSearchAt)}</span>
          </>
        )}
      </td>
      <td className="actions">
        <button
          type="button"
          className="quiet"
          disabled={searching || queued}
          title={t('wanted.search.all')}
          aria-label={`${t('wanted.search')} : ${label}`}
          onClick={onSearch}
        >
          {searching ? t('wanted.search.pending') : queued ? t('wanted.search.queued') : t('wanted.search')}
        </button>
        <button type="button" className="quiet" aria-label={`${t('why.open')} : ${label}`} onClick={onWhy}>
          {t('why.open')}
        </button>
      </td>
    </tr>
  )
}

function Filters({ filters, onChange }: { filters: WantedFilters; onChange: (filters: WantedFilters) => void }) {
  const id = useId()
  const profiles = useQuery({ queryKey: QUALITY_PROFILES, queryFn: listQualityProfiles })

  return (
    <fieldset className="filters">
      <legend>{t('wanted.filters')}</legend>
      <label htmlFor={`${id}-kind`}>{t('wanted.filter.kind')}</label>
      <select
        id={`${id}-kind`}
        value={filters.kind}
        onChange={event => onChange({ ...filters, kind: event.target.value === 'movie' || event.target.value === 'series' ? event.target.value : '' })}
      >
        <option value="">{t('library.filter.all')}</option>
        <option value="movie">{t('library.filter.movie')}</option>
        <option value="series">{t('library.filter.series')}</option>
      </select>
      <label htmlFor={`${id}-profile`}>{t('wanted.filter.profile')}</label>
      <select id={`${id}-profile`} value={filters.profile} onChange={event => onChange({ ...filters, profile: event.target.value })}>
        <option value="">{t('wanted.filter.profile.all')}</option>
        {profiles.data?.map(profile => (
          <option key={profile.id} value={String(profile.id)}>
            {profile.name}
          </option>
        ))}
      </select>
      <label htmlFor={`${id}-from`}>{t('wanted.filter.from')}</label>
      <input id={`${id}-from`} type="date" value={filters.from} onChange={event => onChange({ ...filters, from: event.target.value })} />
      <label htmlFor={`${id}-to`}>{t('wanted.filter.to')}</label>
      <input id={`${id}-to`} type="date" value={filters.to} onChange={event => onChange({ ...filters, to: event.target.value })} />
      {isFiltered(filters) && (
        <button type="button" className="quiet" onClick={() => onChange(NO_FILTERS)}>
          {t('wanted.filter.clear')}
        </button>
      )}
    </fieldset>
  )
}
