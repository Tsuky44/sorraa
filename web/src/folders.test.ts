import { describe, expect, it } from 'vitest'

import type { ExistingFolder, Title } from './api/client'
import {
  bringsNothing,
  candidatesOf,
  chosenTitle,
  countFolders,
  folderBucket,
  matchesFolderFilter,
  previewOf,
  readsNothing,
  sureOf,
} from './folders'

const title = (tmdbId: number, name: string): Title => ({
  kind: 'movie',
  tmdbId,
  title: name,
  originalTitle: name,
  overview: '',
  posterPath: '',
})

const folder = (exact: boolean, ...tmdbIds: number[]): ExistingFolder => ({
  name: 'Dune (2021)',
  title: 'Dune',
  exact,
  candidates: tmdbIds.map(tmdbId => ({ title: title(tmdbId, 'Dune') })),
})

describe('chosenTitle', () => {
  it('is the first proposed title until the user chooses', () => {
    expect(chosenTitle(folder(true, 438631, 841), undefined)).toBe(438631)
    expect(chosenTitle(folder(true, 438631, 841), { tmdbId: 841 })).toBe(841)
  })

  it('is none when nothing is proposed or the user said none', () => {
    expect(chosenTitle(folder(false), undefined)).toBeUndefined()
    expect(chosenTitle(folder(true, 438631), { tmdbId: null })).toBeUndefined()
  })

  it('is the first title of a search of the user', () => {
    const choice = { searched: [title(693134, 'Dune: Part Two')] }

    expect(candidatesOf(folder(true, 438631), choice).map(candidate => candidate.title.tmdbId)).toEqual([693134])
    expect(chosenTitle(folder(true, 438631), choice)).toBe(693134)
  })
})

describe('sureOf', () => {
  it('takes an exact proposal without a look', () => {
    expect(sureOf(folder(true, 438631), undefined)).toBe(true)
    expect(sureOf(folder(true, 438631), { monitoring: 'all' })).toBe(true)
  })

  it('leaves a guess until the user confirms a title', () => {
    expect(sureOf(folder(false, 841, 438631), undefined)).toBe(false)
    expect(sureOf(folder(false, 841, 438631), { tmdbId: 438631 })).toBe(true)
  })

  it('leaves a folder without a title, and the first result of a search not confirmed', () => {
    expect(sureOf(folder(false), undefined)).toBe(false)
    expect(sureOf(folder(true, 438631), { tmdbId: null })).toBe(false)
    expect(sureOf(folder(true, 438631), { searched: [title(693134, 'Dune: Part Two')] })).toBe(false)
  })
})

describe('folder filtering and counts', () => {
  const ready = folder(true, 438631)
  const review: ExistingFolder = { ...folder(false, 841, 438631), name: 'Dune', title: 'Dune' }
  const imported: ExistingFolder = { ...folder(true, 603), name: 'The Matrix (1999)', title: 'The Matrix' }

  it('places each folder in ready, review or done and counts them', () => {
    const done = new Set(['The Matrix (1999)'])
    expect(folderBucket(ready, undefined, false)).toBe('ready')
    expect(folderBucket(review, undefined, false)).toBe('review')
    expect(folderBucket(review, { tmdbId: 438631 }, false)).toBe('ready')
    expect(folderBucket(imported, undefined, true)).toBe('done')

    expect(countFolders([ready, review, imported], {}, done)).toEqual({ all: 3, ready: 1, review: 1, held: 0, done: 1 })
  })

  it('sets apart a folder that only holds copies of what the library has of its title', () => {
    const copy: ExistingFolder = {
      ...folder(true, 438631, 841),
      candidates: [
        { title: title(438631, 'Dune'), mediaId: 7, preview: { mediaFolder: 'Dune (2021)', brings: 0, held: 2, skipped: 0, skippedFiles: [] } },
        { title: title(841, 'Dune') },
      ],
    }
    expect(previewOf(copy, undefined)?.mediaFolder).toBe('Dune (2021)')
    expect(bringsNothing(copy, undefined)).toBe(true)
    expect(folderBucket(copy, undefined, false)).toBe('held')
    // Another title chosen: the preview of the first no longer applies.
    expect(previewOf(copy, { tmdbId: 841 })).toBeUndefined()
    expect(folderBucket(copy, { tmdbId: 841 }, false)).toBe('ready')

    const more: ExistingFolder = { ...copy, candidates: [{ title: title(438631, 'Dune'), mediaId: 7, preview: { brings: 1, held: 2, skipped: 0, skippedFiles: [] } }] }
    expect(bringsNothing(more, undefined)).toBe(false)
    expect(folderBucket(more, undefined, false)).toBe('ready')
  })

  it('has the user look at a folder of which no video is read as its title, though the title is exact', () => {
    const unread: ExistingFolder = {
      ...folder(true, 438631),
      candidates: [
        {
          title: title(438631, 'Dune'),
          mediaId: 7,
          preview: { brings: 0, held: 0, skipped: 1, skippedFiles: [{ path: 'Making of.mkv', reason: 'no_unit' }] },
        },
      ],
    }
    expect(readsNothing(unread, undefined)).toBe(true)
    expect(bringsNothing(unread, undefined)).toBe(false)
    expect(folderBucket(unread, undefined, false)).toBe('review')
  })

  it('filters by status bucket and text across folder name and candidates', () => {
    expect(matchesFolderFilter(review, undefined, false, 'review', 'dune')).toBe(true)
    expect(matchesFolderFilter(review, undefined, false, 'ready', 'dune')).toBe(false)
    expect(matchesFolderFilter(imported, undefined, true, 'done', 'matrix')).toBe(true)
    expect(matchesFolderFilter(ready, undefined, false, 'all', 'alien')).toBe(false)
  })
})
