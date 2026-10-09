import createClient from 'openapi-fetch'

import type { components, paths } from './schema'

export type Health = components['schemas']['Health']
export type Media = components['schemas']['Media']
export type MediaKind = components['schemas']['MediaKind']
export type MediaPage = components['schemas']['MediaPage']
export type Problem = components['schemas']['Problem']
export type Title = components['schemas']['Title']
export type Unit = components['schemas']['Unit']

/** The typed client of the sorraa API; its types come from the contract. */
export const api = createClient<paths>({ baseUrl: '/api/v1' })

/** A failed API call, carrying the problem document the server answered. */
export class ApiError extends Error {
  readonly problem: Problem

  constructor(problem: Problem) {
    super(problem.detail ?? problem.title)
    this.name = 'ApiError'
    this.problem = problem
  }
}

export async function getHealth(): Promise<Health> {
  const { data, error } = await api.GET('/health')
  if (error) throw new Error('health check failed')

  return data
}

/** One page of the library, of one kind when given, after cursor when given. */
export async function listMedia(page: { kind?: MediaKind; cursor?: string }): Promise<MediaPage> {
  const { data, error } = await api.GET('/media', { params: { query: page } })
  if (error) throw new ApiError(error)

  return data
}

export async function getMedia(mediaId: number): Promise<Media> {
  const { data, error } = await api.GET('/media/{mediaId}', { params: { path: { mediaId } } })
  if (error) throw new ApiError(error)

  return data
}

/** Monitors a media or not; its units keep their own monitoring. */
export async function setMediaMonitored(change: { mediaId: number; monitored: boolean }): Promise<Media> {
  const { data, error } = await api.PATCH('/media/{mediaId}', {
    params: { path: { mediaId: change.mediaId } },
    body: { monitored: change.monitored },
  })
  if (error) throw new ApiError(error)

  return data
}

/** Monitors a unit or not; a season carries its episodes. Answers the whole media. */
export async function setUnitMonitored(change: { mediaId: number; unitId: number; monitored: boolean }): Promise<Media> {
  const { data, error } = await api.PATCH('/media/{mediaId}/units/{unitId}', {
    params: { path: { mediaId: change.mediaId, unitId: change.unitId } },
    body: { monitored: change.monitored },
  })
  if (error) throw new ApiError(error)

  return data
}

export async function addMedia(title: { kind: MediaKind; tmdbId: number }): Promise<Media> {
  const { data, error } = await api.POST('/media', { body: title })
  if (error) throw new ApiError(error)

  return data
}

export async function searchTitles(search: { kind: MediaKind; query: string }): Promise<Title[]> {
  const { data, error } = await api.GET('/titles', { params: { query: search } })
  if (error) throw new ApiError(error)

  return data.items
}
