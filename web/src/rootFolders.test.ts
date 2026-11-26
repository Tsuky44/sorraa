import { describe, expect, it } from 'vitest'

import type { RootFolder, RootFolderSuggestion } from './api/client'
import { crumbsOf, shareOf, suggestionDefaults } from './rootFolders'

const suggestion = (change: Partial<RootFolderSuggestion>): RootFolderSuggestion => ({
  path: '/media/Films',
  name: 'Films',
  kind: 'movie',
  place: '/media',
  placeKind: 'mount',
  videos: 200,
  episodes: 4,
  titles: 190,
  atLeast: false,
  reasons: ['library_name', 'films'],
  ...change,
})

const folder = (path: string, ...defaultFor: RootFolder['defaultFor']): RootFolder => ({ id: 1, path, defaultFor })

describe('suggestionDefaults', () => {
  it('makes the folder the default of its kind when the kind has none', () => {
    expect(suggestionDefaults(suggestion({}), [])).toEqual(['movie'])
    expect(suggestionDefaults(suggestion({}), [folder('/media/Series', 'series')])).toEqual(['movie'])
  })

  it('asks for nothing when the kind has a default or the content is mixed', () => {
    expect(suggestionDefaults(suggestion({}), [folder('/media/Old', 'movie')])).toEqual([])
    expect(suggestionDefaults(suggestion({ kind: undefined }), [])).toEqual([])
  })
})

describe('shareOf', () => {
  it('is the share of episodes or of films, in whole percent', () => {
    expect(shareOf(suggestion({}), 'films')).toBe(98)
    expect(shareOf(suggestion({ episodes: 199 }), 'episodes')).toBe(100)
    expect(shareOf(suggestion({ videos: 0, episodes: 0 }), 'films')).toBe(0)
  })
})

describe('crumbsOf', () => {
  it('splits a path of a single tree', () => {
    expect(crumbsOf('/media/Series')).toEqual([
      { name: '/', path: '/' },
      { name: 'media', path: '/media' },
      { name: 'Series', path: '/media/Series' },
    ])
    expect(crumbsOf('/')).toEqual([{ name: '/', path: '/' }])
  })

  it('splits a path of a Windows drive', () => {
    expect(crumbsOf('D:\\Films\\Animés')).toEqual([
      { name: 'D:\\', path: 'D:\\' },
      { name: 'Films', path: 'D:\\Films' },
      { name: 'Animés', path: 'D:\\Films\\Animés' },
    ])
  })
})
