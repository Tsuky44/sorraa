import createClient from 'openapi-fetch'

import type { components, paths } from './schema'

export type Media = components['schemas']['Media']
export type MediaKind = components['schemas']['MediaKind']
export type Title = components['schemas']['Title']
export type Problem = components['schemas']['Problem']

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

export async function listMedia(): Promise<Media[]> {
  const { data, error } = await api.GET('/media', { params: { query: { limit: 200 } } })
  if (error) throw new ApiError(error)

  return data.items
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
