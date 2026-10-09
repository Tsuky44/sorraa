import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import { ApiError, type Media, type MediaKind, addMedia, listMedia } from './api/client'
import { plural, t } from './i18n'

const LIBRARY = ['media'] as const
const KINDS = ['movie', 'series'] as const satisfies readonly MediaKind[]

export function App() {
  return (
    <>
      <header>
        <h1>{t('app.title')}</h1>
      </header>
      <main>
        <AddMedia />
        <Library />
      </main>
      <footer>
        <small>{t('attribution.tmdb')}</small>
      </footer>
    </>
  )
}

function problemText(error: unknown): string {
  return error instanceof ApiError ? t(`problem.${error.problem.code}`) : t('problem.internal_error')
}

function AddMedia() {
  const [kind, setKind] = useState<MediaKind>('movie')
  const [tmdbId, setTmdbId] = useState('')
  const kindId = useId()
  const inputId = useId()
  const hintId = useId()
  const queryClient = useQueryClient()
  const add = useMutation({
    mutationFn: addMedia,
    onSuccess: () => {
      setTmdbId('')

      return queryClient.invalidateQueries({ queryKey: LIBRARY })
    },
  })

  function submit(event: FormEvent) {
    event.preventDefault()
    add.mutate({ kind, tmdbId: Number(tmdbId) })
  }

  return (
    <section aria-labelledby="add-title">
      <h2 id="add-title">{t('add.title')}</h2>
      <form onSubmit={submit}>
        <label htmlFor={kindId}>{t('add.kind')}</label>
        <select id={kindId} value={kind} onChange={event => setKind(event.target.value as MediaKind)}>
          {KINDS.map(option => (
            <option key={option} value={option}>
              {t(`library.kind.${option}`)}
            </option>
          ))}
        </select>
        <label htmlFor={inputId}>{t('add.label')}</label>
        <input
          id={inputId}
          type="number"
          inputMode="numeric"
          min={1}
          step={1}
          required
          value={tmdbId}
          aria-describedby={hintId}
          onChange={event => setTmdbId(event.target.value)}
        />
        <button type="submit" disabled={add.isPending}>
          {add.isPending ? t('add.pending') : t('add.submit')}
        </button>
        <p id={hintId} className="hint">
          {t('add.hint')}
        </p>
      </form>
      <p role="alert" className="error">
        {add.isError ? problemText(add.error) : ''}
      </p>
    </section>
  )
}

function Library() {
  const library = useQuery({ queryKey: LIBRARY, queryFn: listMedia })

  return (
    <section aria-labelledby="library-title">
      <h2 id="library-title">{t('library.title')}</h2>
      {library.isPending && <p>{t('library.loading')}</p>}
      {library.isError && (
        <p role="alert" className="error">
          {t('library.error')}
        </p>
      )}
      {library.data?.length === 0 && <p>{t('library.empty')}</p>}
      <ul className="library">
        {library.data?.map(media => (
          <MediaRow key={media.id} media={media} />
        ))}
      </ul>
    </section>
  )
}

function MediaRow({ media }: { media: Media }) {
  // Specials (season 0) are not counted as a season of the series.
  const seasons = media.units.filter(unit => unit.kind === 'season' && unit.seasonNumber !== 0).length
  const episodes = media.units.filter(unit => unit.kind === 'episode' && unit.seasonNumber !== 0).length
  const details = [t(`library.kind.${media.kind}`), String(media.year ?? t('library.year.unknown'))]
  if (media.kind === 'series') {
    details.push(`${seasons} ${plural(seasons, 'library.seasons')}`, `${episodes} ${plural(episodes, 'library.episodes')}`)
  }

  return (
    <li>
      <span className="title">{media.title}</span>
      <span className="meta">{details.join(' · ')}</span>
    </li>
  )
}
