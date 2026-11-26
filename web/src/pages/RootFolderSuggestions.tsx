import { useQuery } from '@tanstack/react-query'
import { useId } from 'react'

import {
  type MediaKind,
  type RootFolder,
  type RootFolderSuggestion,
  listRootFolderSuggestions,
} from '../api/client'
import { fill } from '../decision'
import { language, plural, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { shareOf, suggestionDefaults } from '../rootFolders'
import { formatSize } from '../search'
import { problemText } from './problem'

/** The query key of the suggestions, refreshed when the root folders change. */
export const ROOT_FOLDER_SUGGESTIONS = ['root-folder-suggestions'] as const

const counts = new Intl.NumberFormat(language)

/**
 * The folders of the server that look like a library, as large cards: each
 * says what it suits, what it holds and why it is proposed, and one click
 * makes it a root folder (ADR 0039).
 */
export function RootFolderSuggestions({
  folders,
  adding,
  onAdd,
}: {
  folders: readonly RootFolder[]
  adding: boolean
  onAdd: (path: string, defaultFor: MediaKind[]) => void
}) {
  const titleId = useId()
  const suggestions = useQuery({
    queryKey: ROOT_FOLDER_SUGGESTIONS,
    queryFn: listRootFolderSuggestions,
    // A survey reads the disks: it is not done again behind the user.
    staleTime: 5 * 60_000,
    refetchOnWindowFocus: false,
    retry: false,
  })
  // A folder just added leaves at once, before the survey is done again.
  const items = suggestions.data?.items.filter(item => !folders.some(folder => folder.path === item.path)) ?? []
  const downloads = suggestions.data?.skipped.filter(skipped => skipped.reason === 'download_folder') ?? []

  return (
    <section aria-labelledby={titleId} className="suggestions-section">
      <div className="section-head">
        <h3 id={titleId}>{t('settings.folders.suggest.title')}</h3>
        <span className="meta grow">{t('settings.folders.suggest.hint')}</span>
        <button type="button" className="ghost" disabled={suggestions.isFetching} onClick={() => void suggestions.refetch()}>
          <Icon name="refresh" size={15} />
          {t('settings.folders.suggest.again')}
        </button>
      </div>
      {suggestions.isFetching && (
        <p role="status" className="meta">
          {t('settings.folders.suggest.loading')}
        </p>
      )}
      {suggestions.isError && (
        <p role="alert" className="error">
          {problemText(suggestions.error)}
        </p>
      )}
      {suggestions.isSuccess && items.length === 0 && <p className="meta">{t('settings.folders.suggest.none')}</p>}
      {items.length > 0 && (
        <ul className="suggestions">
          {items.map(suggestion => (
            <li key={suggestion.path}>
              <SuggestionCard suggestion={suggestion} folders={folders} disabled={adding} onAdd={onAdd} />
            </li>
          ))}
        </ul>
      )}
      {downloads.length > 0 && (
        <p className="meta skipped">
          {t('settings.folders.suggest.skipped')}{' '}
          {downloads.map((skipped, index) => (
            <span key={skipped.path}>
              {index > 0 && ' · '}
              <span className="path">{skipped.path}</span>, {t(`settings.folders.suggest.skipped.${skipped.reason}`)}
            </span>
          ))}
        </p>
      )}
    </section>
  )
}

function SuggestionCard({
  suggestion,
  folders,
  disabled,
  onAdd,
}: {
  suggestion: RootFolderSuggestion
  folders: readonly RootFolder[]
  disabled: boolean
  onAdd: (path: string, defaultFor: MediaKind[]) => void
}) {
  const defaults = suggestionDefaults(suggestion, folders)
  const kind = suggestion.kind
  const action =
    kind === undefined
      ? t('settings.folders.suggest.add.none')
      : defaults.length > 0
        ? t(`settings.folders.suggest.add.default.${kind}`)
        : t(`settings.folders.suggest.add.${kind}`)
  const where =
    suggestion.place === suggestion.path
      ? t(`settings.folders.place.${suggestion.placeKind}`)
      : fill(t(`settings.folders.suggest.in.${suggestion.placeKind}`), { place: suggestion.place })
  const more = suggestion.atLeast ? '+' : ''

  return (
    <button type="button" className="suggestion-card" data-kind={kind ?? 'none'} disabled={disabled} onClick={() => onAdd(suggestion.path, defaults)}>
      <span className="suggestion-head">
        <span className="suggestion-icon">
          <Icon name={kind ?? 'folder'} size={20} />
        </span>
        <span className="suggestion-kind">{t(`settings.folders.suggest.kind.${kind ?? 'none'}`)}</span>
      </span>
      <span className="suggestion-name">
        <span className="suggestion-path">{suggestion.path}</span>
        <span className="meta">{where}</span>
      </span>
      <span className="suggestion-facts">
        <span>
          <strong>
            {counts.format(suggestion.videos)}
            {more}
          </strong>
          <span>{plural(suggestion.videos, 'settings.folders.suggest.videos')}</span>
        </span>
        {suggestion.freeBytes !== undefined && (
          <span>
            <strong>{formatSize(suggestion.freeBytes) || '0 B'}</strong>
            <span>{t('settings.folders.suggest.free')}</span>
          </span>
        )}
      </span>
      <span className="suggestion-reasons">
        {suggestion.reasons.map(reason => (
          <span key={reason}>{reasonText(reason, suggestion, more)}</span>
        ))}
      </span>
      <span className="suggestion-action">
        <Icon name="add" size={16} />
        {action}
      </span>
    </button>
  )
}

/** Why a folder is proposed, in words, with its numbers. */
function reasonText(reason: RootFolderSuggestion['reasons'][number], suggestion: RootFolderSuggestion, more: string): string {
  const text = t(`settings.folders.suggest.reason.${reason}`)
  switch (reason) {
    case 'library_name':
      return fill(text, { name: suggestion.name })
    case 'several_titles':
      return fill(text, { count: counts.format(suggestion.titles) + more })
    case 'episodes':
    case 'films':
      return fill(text, { share: String(shareOf(suggestion, reason)) })
    default:
      return text
  }
}
