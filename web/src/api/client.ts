import createClient from 'openapi-fetch'

import type { components, paths } from './schema'

export type BlockedRelease = components['schemas']['BlockedRelease']
export type Calendar = components['schemas']['Calendar']
export type CalendarEntry = components['schemas']['CalendarEntry']
export type Condition = components['schemas']['Condition']
export type CustomFormat = components['schemas']['CustomFormat']
export type CustomFormatDraft = components['schemas']['CustomFormatDraft']
export type DownloadClient = components['schemas']['DownloadClient']
export type DownloadClientDraft = components['schemas']['DownloadClientDraft']
export type DownloadClientTest = components['schemas']['DownloadClientTest']
export type ApiKey = components['schemas']['ApiKey']
export type ApiKeyCreated = components['schemas']['ApiKeyCreated']
export type RemoteShare = components['schemas']['RemoteShare']
export type RemoteShareDraft = components['schemas']['RemoteShareDraft']
export type RemoteShareTest = components['schemas']['RemoteShareTest']
export type RemoteShareProtocol = components['schemas']['RemoteShareProtocol']
export type Event = components['schemas']['Event']
export type ExistingFolder = components['schemas']['ExistingFolder']
export type ExistingFolderPage = components['schemas']['ExistingFolderPage']
export type FolderCandidate = components['schemas']['FolderCandidate']
export type FolderImportResult = components['schemas']['FolderImportResult']
export type FoundRelease = components['schemas']['FoundRelease']
export type Grab = components['schemas']['Grab']
export type GrabChoice = components['schemas']['GrabChoice']
export type Alternative = components['schemas']['Alternative']
export type HeldFile = components['schemas']['HeldFile']
export type Replacement = components['schemas']['Replacement']
export type GrabActionResult = components['schemas']['GrabActionResult']
export type GrabAction = components['schemas']['GrabActionRequest']['action']
export type Webhook = components['schemas']['Webhook']
export type WebhookDraft = components['schemas']['WebhookDraft']
export type WebhookEventKind = components['schemas']['WebhookEventKind']
export type WebhookTest = components['schemas']['WebhookTest']
export type Notification = components['schemas']['Notification']
export type NotificationDraft = components['schemas']['NotificationDraft']
export type NotificationField = components['schemas']['NotificationField']
export type NotificationProvider = components['schemas']['NotificationProvider']
export type NotificationSample = components['schemas']['NotificationSample']
export type NotificationTest = components['schemas']['NotificationTest']
export type CleanupRule = components['schemas']['CleanupRule']
export type CleanupRuleDraft = components['schemas']['CleanupRuleDraft']
export type CleanupPlan = components['schemas']['CleanupPlan']
export type CleanupItem = components['schemas']['CleanupItem']
export type CleanupRun = components['schemas']['CleanupRun']
export type CleanupSkipReason = components['schemas']['CleanupSkipReason']
export type LibraryRescan = components['schemas']['LibraryRescan']
export type TidyCategory = components['schemas']['TidyCategory']
export type LibraryTidyItem = components['schemas']['LibraryTidyItem']
export type LibraryTidyReport = components['schemas']['LibraryTidyReport']
export type LibraryTidyCounts = components['schemas']['LibraryTidyCounts']
export type LibraryTidyScan = components['schemas']['LibraryTidyScan']
export type LibraryTidySchedule = components['schemas']['LibraryTidySchedule']
export type TidyScanEvery = components['schemas']['TidyScanEvery']
export type TidyScanStep = components['schemas']['TidyScanStep']
export type LibraryNameReading = components['schemas']['LibraryNameReading']
export type LibraryTidyDeleteItem = components['schemas']['LibraryTidyDeleteItem']
export type LibraryTidyDeleteRequest = components['schemas']['LibraryTidyDeleteRequest']
export type LibraryTidyDeleteReport = components['schemas']['LibraryTidyDeleteReport']
export type LibraryTidyIgnore = components['schemas']['LibraryTidyIgnore']
export type LibraryTidyIgnoreItem = components['schemas']['LibraryTidyIgnoreItem']
export type LibraryTidyIgnorePage = components['schemas']['LibraryTidyIgnorePage']
export type TidyKeptReason = components['schemas']['TidyKeptReason']
export type RenameStatus = components['schemas']['RenameStatus']
export type LibraryRenameItem = components['schemas']['LibraryRenameItem']
export type LibraryRenameReport = components['schemas']['LibraryRenameReport']
export type LibraryRenameRequest = components['schemas']['LibraryRenameRequest']
export type LibraryRenameRun = components['schemas']['LibraryRenameRun']
export type LibraryTidyDeletionRun = components['schemas']['LibraryTidyDeletionRun']
export type TrashCopy = components['schemas']['TrashCopy']
export type FolderPreview = components['schemas']['FolderPreview']
export type LibraryTidyDeletionEntry = components['schemas']['LibraryTidyDeletionEntry']
export type RenameRunStep = components['schemas']['RenameRunStep']
export type ImportMonitoring = components['schemas']['ImportMonitoring']
export type ImportResult = components['schemas']['ImportResult']
export type ImportSettings = components['schemas']['ImportSettings']
export type ImportSettingsDraft = components['schemas']['ImportSettingsDraft']
export type ImportMode = components['schemas']['ImportMode']
export type MetadataSettings = components['schemas']['MetadataSettings']
export type NamingExamples = components['schemas']['NamingExamples']
export type NamingTemplates = components['schemas']['NamingTemplates']
export type NamingToken = components['schemas']['NamingToken']
export type NamingTarget = components['schemas']['NamingTarget']
export type NamingTokenEntry = components['schemas']['NamingTokenEntry']
export type NamingTokenCatalog = components['schemas']['NamingTokenCatalog']
export type ColonReplacement = components['schemas']['ColonReplacement']
export type MultiEpisodeStyle = components['schemas']['MultiEpisodeStyle']
export type NamingSeparator = NonNullable<NonNullable<paths['/naming-tokens']['get']['parameters']['query']>['separator']>
export type NamingCase = NonNullable<NonNullable<paths['/naming-tokens']['get']['parameters']['query']>['case']>
export type PathMapping = components['schemas']['PathMapping']
export type PathMappingDraft = components['schemas']['PathMappingDraft']
export type TrashContents = components['schemas']['TrashContents']
export type Health = components['schemas']['Health']
export type HealthIssue = components['schemas']['HealthIssue']
export type SystemHealth = components['schemas']['SystemHealth']
export type UnitWhy = components['schemas']['UnitWhy']
export type WantedPage = components['schemas']['WantedPage']
export type WantedUnit = components['schemas']['WantedUnit']
export type Indexer = components['schemas']['Indexer']
export type IndexerAnswer = components['schemas']['IndexerAnswer']
export type IndexerDraft = components['schemas']['IndexerDraft']
export type IndexerTest = components['schemas']['IndexerTest']
export type Media = components['schemas']['Media']
export type EpisodeJoin = components['schemas']['EpisodeJoin']
export type MediaSummary = components['schemas']['MediaSummary']
export type ActivityCriteria = components['schemas']['ActivityCriteria']
export type ActivityFilter = components['schemas']['ActivityFilter']
export type ActivityFilterDraft = components['schemas']['ActivityFilterDraft']
export type ActivityTab = components['schemas']['ActivityTab']
export type EventKind = components['schemas']['EventKind']
export type GrabStatus = components['schemas']['GrabStatus']
export type EventPage = components['schemas']['EventPage']
export type GrabPage = components['schemas']['GrabPage']
export type GrabTab = components['schemas']['GrabTab']
export type ImportJob = components['schemas']['ImportJob']
export type ImportFailure = components['schemas']['ImportFailure']
export type ImportLoad = components['schemas']['ImportLoad']
export type DownloadLoad = components['schemas']['DownloadLoad']
export type GrabClientDetail = components['schemas']['GrabClientDetail']
export type BlockedReleasePage = components['schemas']['BlockedReleasePage']
export type LibraryCriteria = components['schemas']['LibraryCriteria']
export type LibraryFilter = components['schemas']['LibraryFilter']
export type LibraryFilterDraft = components['schemas']['LibraryFilterDraft']
export type LibrarySort = components['schemas']['LibrarySort']
export type LibraryState = components['schemas']['LibraryState']
export type SortOrder = components['schemas']['SortOrder']
/** What a page of the library is asked with: criteria, sort, size and cursor. */
export type LibraryQuery = NonNullable<paths['/media']['get']['parameters']['query']>
export type MediaKind = components['schemas']['MediaKind']
export type MediaPage = components['schemas']['MediaPage']
export type LibraryItem = components['schemas']['LibraryItem']
export type LibraryItemPage = components['schemas']['LibraryItemPage']
export type LibraryItemQuery = NonNullable<paths['/library/items']['get']['parameters']['query']>
export type MediaRefresh = components['schemas']['MediaRefresh']
export type MetadataChange = components['schemas']['MetadataChange']
export type Problem = components['schemas']['Problem']
export type Quality = components['schemas']['Quality']
export type QualityProfile = components['schemas']['QualityProfile']
export type QualityProfileDraft = components['schemas']['QualityProfileDraft']
export type Rejection = components['schemas']['Rejection']
export type Decision = components['schemas']['Decision']
export type DownloadProtocol = components['schemas']['DownloadProtocol']
export type PackForEpisode = components['schemas']['PackForEpisodeRule']
export type EpisodeVerdict = components['schemas']['EpisodeVerdict']
export type ReleaseEvaluation = components['schemas']['ReleaseEvaluation']
export type ReleaseInfo = components['schemas']['ReleaseInfo']
export type ReleaseSearch = components['schemas']['ReleaseSearch']
export type RootFolder = components['schemas']['RootFolder']
export type RootFolderSuggestion = components['schemas']['RootFolderSuggestion']
export type RootFolderSuggestionList = components['schemas']['RootFolderSuggestionList']
export type ServerFolder = components['schemas']['ServerFolder']
export type ServerFolderPage = components['schemas']['ServerFolderPage']
export type ServerPlaceKind = components['schemas']['ServerPlaceKind']
export type Title = components['schemas']['Title']
export type Unit = components['schemas']['Unit']
export type Version = components['schemas']['Version']
export type AuthStatus = components['schemas']['AuthStatus']

/** The typed client of the sorraa API; its types come from the contract. */
export const api = createClient<paths>({ baseUrl: '/api/v1' })

/** Told when the server refuses a call for want of a session, so the sign-in state is asked for again. */
export const UNAUTHORIZED_EVENT = 'sorraa:unauthorized'

api.use({
  onResponse({ response }) {
    // Signing in itself answers 401 to a wrong password: that is not a lost session.
    if (response.status === 401 && !response.url.includes('/auth/')) window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
  },
})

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

/** One page of the library: the media the criteria keep, sorted, after cursor when given. */
export async function listMedia(query: LibraryQuery): Promise<MediaPage> {
  const { data, error } = await api.GET('/media', { params: { query } })
  if (error) throw new ApiError(error)

  return data
}

/**
 * One page of the listing of the library (ADR 0044): each media with its versions and its summary, without its units
 * and files. The browser asks again with the tag of what it has, and is answered 304 while it has not changed.
 */
export async function listLibraryItems(query: LibraryItemQuery): Promise<LibraryItemPage> {
  const { data, error } = await api.GET('/library/items', { params: { query } })
  if (error) throw new ApiError(error)

  return data
}

/** The saved filters of the library, by name. */
export async function listLibraryFilters(): Promise<LibraryFilter[]> {
  const { data, error } = await api.GET('/library-filters')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addLibraryFilter(draft: LibraryFilterDraft): Promise<LibraryFilter> {
  const { data, error } = await api.POST('/library-filters', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

export async function replaceLibraryFilter(filterId: number, draft: LibraryFilterDraft): Promise<LibraryFilter> {
  const { data, error } = await api.PUT('/library-filters/{filterId}', { params: { path: { filterId } }, body: draft })
  if (error) throw new ApiError(error)

  return data
}

export async function removeLibraryFilter(filterId: number): Promise<void> {
  const { error } = await api.DELETE('/library-filters/{filterId}', { params: { path: { filterId } } })
  if (error) throw new ApiError(error)
}

/** The saved filters of a tab of the activity, by name (ADR 0045). */
export async function listActivityFilters(tab: ActivityTab): Promise<ActivityFilter[]> {
  const { data, error } = await api.GET('/activity-filters', { params: { query: { tab } } })
  if (error) throw new ApiError(error)

  return data.items
}

export async function addActivityFilter(draft: ActivityFilterDraft): Promise<ActivityFilter> {
  const { data, error } = await api.POST('/activity-filters', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

export async function replaceActivityFilter(activityFilterId: number, draft: ActivityFilterDraft): Promise<ActivityFilter> {
  const { data, error } = await api.PUT('/activity-filters/{activityFilterId}', { params: { path: { activityFilterId } }, body: draft })
  if (error) throw new ApiError(error)

  return data
}

export async function removeActivityFilter(activityFilterId: number): Promise<void> {
  const { error } = await api.DELETE('/activity-filters/{activityFilterId}', { params: { path: { activityFilterId } } })
  if (error) throw new ApiError(error)
}

/** A page of the activity: where to go on from, and how many of each. */
export interface PageQuery {
  criteria: ActivityCriteria
  cursor?: string
  limit?: number
}

/** The criteria every listing of the activity shares, as the API names them. */
function sharedQuery(criteria: ActivityCriteria) {
  const { q, mediaKind, indexer, since, until, withinDays } = criteria

  return { q, mediaKind, indexer, since, until, withinDays }
}

/** A page of the history the criteria keep, of one media or of all; the first page says how many of each kind. */
export async function findEvents({ mediaId, criteria, cursor, limit }: PageQuery & { mediaId?: number }): Promise<EventPage> {
  const { data, error } = await api.GET('/events', {
    params: {
      query: { ...sharedQuery(criteria), kind: criteria.kind, downloadClient: criteria.downloadClient, mediaId, cursor, limit: limit ?? BATCH },
    },
  })
  if (error) throw new ApiError(error)

  return data
}

/**
 * A page of the grabs the criteria keep: still followed or ended, or of a tab of the activity (ADR 0054); the first
 * page says how many of each status.
 */
export async function findGrabs({
  active,
  tab,
  criteria,
  cursor,
  limit,
}: PageQuery & { active?: boolean; tab?: GrabTab }): Promise<GrabPage> {
  const { data, error } = await api.GET('/grabs', {
    params: {
      query: { ...sharedQuery(criteria), status: criteria.status, downloadClient: criteria.downloadClient, active, tab, cursor, limit: limit ?? BATCH },
    },
  })
  if (error) throw new ApiError(error)

  return data
}

/** One grab; with watch, its client is asked about it at every pass of the tracking for a minute (ADR 0054). */
export async function getGrab(grabId: number, watch: boolean): Promise<Grab> {
  const { data, error } = await api.GET('/grabs/{grabId}', { params: { path: { grabId }, query: { watch } } })
  if (error) throw new ApiError(error)

  return data
}

/** A page of the blocklist the criteria keep; the first page says how many. */
export async function findBlockedReleases({ criteria, cursor, limit }: PageQuery): Promise<BlockedReleasePage> {
  const { data, error } = await api.GET('/blocked-releases', { params: { query: { ...sharedQuery(criteria), cursor, limit: limit ?? BATCH } } })
  if (error) throw new ApiError(error)

  return data
}

export async function getMedia(mediaId: number): Promise<Media> {
  const { data, error } = await api.GET('/media/{mediaId}', { params: { path: { mediaId } } })
  if (error) throw new ApiError(error)

  return data
}

/** Reads the metadata of a media again; answers it with what changed. */
export async function refreshMedia(mediaId: number): Promise<MediaRefresh> {
  const { data, error } = await api.POST('/media/{mediaId}/refresh', { params: { path: { mediaId } } })
  if (error) throw new ApiError(error)

  return data
}

/** Takes a media out of the library; with `deleteFiles`, its files go to the trash of their root folder. */
export async function removeMedia(removal: { mediaId: number; deleteFiles: boolean }): Promise<void> {
  const { error } = await api.DELETE('/media/{mediaId}', {
    params: { path: { mediaId: removal.mediaId }, query: { deleteFiles: removal.deleteFiles } },
  })
  if (error) throw new ApiError(error)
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

/**
 * Chooses the episode group a series is numbered by, or the aired order with
 * an empty id. Answers the whole media; files keep their names until renamed.
 */
/** The seasons of a series whose releases join episodes, and what joining each does (ADR 0080). */
export async function listEpisodeJoins(mediaId: number): Promise<EpisodeJoin[]> {
  const { data, error } = await api.GET('/media/{mediaId}/episode-joins', { params: { path: { mediaId } } })
  if (error) throw new ApiError(error)

  return data.items
}

/** Joins the episodes of a season by per (1 keeps its numbering), and with relink applies it to the files held. */
export async function setEpisodeJoin(change: { mediaId: number; season: number; per: number; relink: boolean }): Promise<Media> {
  const { data, error } = await api.PUT('/media/{mediaId}/episode-joins/{season}', {
    params: { path: { mediaId: change.mediaId, season: change.season } },
    body: { per: change.per, relink: change.relink },
  })
  if (error) throw new ApiError(error)

  return data
}

export async function setEpisodeOrder(change: { mediaId: number; groupId: string }): Promise<Media> {
  const { data, error } = await api.PUT('/media/{mediaId}/episode-order', {
    params: { path: { mediaId: change.mediaId } },
    body: { groupId: change.groupId },
  })
  if (error) throw new ApiError(error)

  return data
}

/** Adds a title, under the given root folder or the default one of its kind. */
export async function addMedia(title: { kind: MediaKind; tmdbId: number; rootFolderId?: number; search?: boolean }): Promise<Media> {
  const { data, error } = await api.POST('/media', { body: title })
  if (error) throw new ApiError(error)

  return data
}

export async function searchTitles(search: { kind: MediaKind; query: string }): Promise<Title[]> {
  const { data, error } = await api.GET('/titles', { params: { query: search } })
  if (error) throw new ApiError(error)

  return data.items
}

export async function listRootFolders(): Promise<RootFolder[]> {
  const { data, error } = await api.GET('/root-folders')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addRootFolder(folder: { path: string; defaultFor?: MediaKind[] }): Promise<RootFolder> {
  const { data, error } = await api.POST('/root-folders', { body: folder })
  if (error) throw new ApiError(error)

  return data
}

/** Makes a root folder the default of exactly these kinds of media. */
export async function updateRootFolder(change: { rootFolderId: number; defaultFor: MediaKind[] }): Promise<RootFolder> {
  const { data, error } = await api.PATCH('/root-folders/{rootFolderId}', {
    params: { path: { rootFolderId: change.rootFolderId } },
    body: { defaultFor: change.defaultFor },
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeRootFolder(rootFolderId: number): Promise<void> {
  const { error } = await api.DELETE('/root-folders/{rootFolderId}', { params: { path: { rootFolderId } } })
  if (error) throw new ApiError(error)
}

/** The folders of the server that look like a library and are no root folder yet (ADR 0041). */
export async function listRootFolderSuggestions(): Promise<RootFolderSuggestionList> {
  const { data, error } = await api.GET('/root-folder-suggestions')
  if (error) throw new ApiError(error)

  return data
}

/** One page of the folders in a folder of the server, or the places to start from without a path. */
export async function listServerFolders(page: { path?: string | undefined; cursor?: string | undefined }): Promise<ServerFolderPage> {
  const { data, error } = await api.GET('/server-folders', { params: { query: { path: page.path, cursor: page.cursor } } })
  if (error) throw new ApiError(error)

  return data
}

/** Every quality a profile can accept, the best first. */
/** One page of the folders of a root folder the library holds nothing of, with the titles each may be. */
export async function listExistingFolders(page: {
  rootFolderId: number
  kind: MediaKind
  cursor?: string | undefined
  limit?: number | undefined
}): Promise<ExistingFolderPage> {
  const { data, error } = await api.GET('/root-folders/{rootFolderId}/folders', {
    params: { path: { rootFolderId: page.rootFolderId }, query: { kind: page.kind, cursor: page.cursor, limit: page.limit } },
  })
  if (error) throw new ApiError(error)

  return data
}

/** Brings a folder of a root folder into the library as a title; its files stay where they are. */
export async function importFolder(request: {
  rootFolderId: number
  folder: string
  kind: MediaKind
  tmdbId: number
  monitoring: ImportMonitoring
}): Promise<FolderImportResult> {
  const { rootFolderId, ...body } = request
  const { data, error } = await api.POST('/root-folders/{rootFolderId}/folder-imports', { params: { path: { rootFolderId } }, body })
  if (error) throw new ApiError(error)

  return data
}

export async function listQualities(): Promise<Quality[]> {
  const { data, error } = await api.GET('/qualities')
  if (error) throw new ApiError(error)

  return data.items
}

export async function listQualityProfiles(): Promise<QualityProfile[]> {
  const { data, error } = await api.GET('/quality-profiles')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addQualityProfile(draft: QualityProfileDraft): Promise<QualityProfile> {
  const { data, error } = await api.POST('/quality-profiles', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

/** Makes a quality profile say exactly what the draft says. */
export async function replaceQualityProfile(change: {
  qualityProfileId: number
  draft: QualityProfileDraft
}): Promise<QualityProfile> {
  const { data, error } = await api.PUT('/quality-profiles/{qualityProfileId}', {
    params: { path: { qualityProfileId: change.qualityProfileId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeQualityProfile(qualityProfileId: number): Promise<void> {
  const { error } = await api.DELETE('/quality-profiles/{qualityProfileId}', { params: { path: { qualityProfileId } } })
  if (error) throw new ApiError(error)
}

/**
 * Gives a version of a media a quality profile of its own or, without one,
 * lets it follow the default of its kind again. Answers the whole media.
 */
export async function setVersionQualityProfile(change: {
  mediaId: number
  versionId: number
  qualityProfileId?: number
}): Promise<Media> {
  const params = { path: { mediaId: change.mediaId, versionId: change.versionId } }
  const { data, error } =
    change.qualityProfileId === undefined
      ? await api.DELETE('/media/{mediaId}/versions/{versionId}/quality-profile', { params })
      : await api.PUT('/media/{mediaId}/versions/{versionId}/quality-profile', {
          params,
          body: { qualityProfileId: change.qualityProfileId },
        })
  if (error) throw new ApiError(error)

  return data
}

/** Keeps a version of a media in a root folder: what is imported for it from now on goes there. */
export async function setVersionRootFolder(change: { mediaId: number; versionId: number; rootFolderId: number }): Promise<Media> {
  const { data, error } = await api.PUT('/media/{mediaId}/versions/{versionId}/root-folder', {
    params: { path: { mediaId: change.mediaId, versionId: change.versionId } },
    body: { rootFolderId: change.rootFolderId },
  })
  if (error) throw new ApiError(error)

  return data
}

/** Reads a release name and decides whether a profile would take it; nothing is stored. */
export async function evaluateRelease(request: components['schemas']['ReleaseEvaluationRequest']): Promise<ReleaseEvaluation> {
  const { data, error } = await api.POST('/release-evaluations', { body: request })
  if (error) throw new ApiError(error)

  return data
}

export async function listCustomFormats(): Promise<CustomFormat[]> {
  const { data, error } = await api.GET('/custom-formats')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addCustomFormat(draft: CustomFormatDraft): Promise<CustomFormat> {
  const { data, error } = await api.POST('/custom-formats', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

/** Gives a custom format another name and other conditions; its scores stay. */
export async function replaceCustomFormat(change: { customFormatId: number; draft: CustomFormatDraft }): Promise<CustomFormat> {
  const { data, error } = await api.PUT('/custom-formats/{customFormatId}', {
    params: { path: { customFormatId: change.customFormatId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeCustomFormat(customFormatId: number): Promise<void> {
  const { error } = await api.DELETE('/custom-formats/{customFormatId}', { params: { path: { customFormatId } } })
  if (error) throw new ApiError(error)
}

export async function listIndexers(): Promise<Indexer[]> {
  const { data, error } = await api.GET('/indexers')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addIndexer(draft: IndexerDraft): Promise<Indexer> {
  const { data, error } = await api.POST('/indexers', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

/** Changes the settings of an indexer; it keeps its API key unless the draft states one. */
export async function replaceIndexer(change: { indexerId: number; draft: IndexerDraft }): Promise<Indexer> {
  const { data, error } = await api.PUT('/indexers/{indexerId}', {
    params: { path: { indexerId: change.indexerId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeIndexer(indexerId: number): Promise<void> {
  const { error } = await api.DELETE('/indexers/{indexerId}', { params: { path: { indexerId } } })
  if (error) throw new ApiError(error)
}

/** Asks an indexer what it is; one that fails the test is an outcome, not an error. */
export async function testIndexer(indexerId: number): Promise<IndexerTest> {
  const { data, error } = await api.POST('/indexers/{indexerId}/test', { params: { path: { indexerId } } })
  if (error) throw new ApiError(error)

  return data
}

/** Asks an indexer what it is with settings not saved: those of the indexer indexerId, or of a new one. */
export async function testIndexerSettings(trial: { indexerId?: number | undefined; draft: IndexerDraft }): Promise<IndexerTest> {
  const { data, error } =
    trial.indexerId === undefined
      ? await api.POST('/indexers/test', { body: trial.draft })
      : await api.POST('/indexers/{indexerId}/test', { params: { path: { indexerId: trial.indexerId } }, body: trial.draft })
  if (error) throw new ApiError(error)

  return data
}

/** Asks the indexers for a media, or one of its units, and decides on each release; nothing is grabbed. */
export async function searchReleases(request: { mediaId: number; unitId?: number | undefined }): Promise<ReleaseSearch> {
  const { data, error } = await api.POST('/media/{mediaId}/release-searches', {
    params: { path: { mediaId: request.mediaId } },
    body: request.unitId === undefined ? {} : { unitId: request.unitId },
  })
  if (error) throw new ApiError(error)

  return data
}

export async function listDownloadClients(): Promise<DownloadClient[]> {
  const { data, error } = await api.GET('/download-clients')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addDownloadClient(draft: DownloadClientDraft): Promise<DownloadClient> {
  const { data, error } = await api.POST('/download-clients', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

/** Changes the settings of a download client; it keeps its password unless the draft states one. */
export async function replaceDownloadClient(change: { downloadClientId: number; draft: DownloadClientDraft }): Promise<DownloadClient> {
  const { data, error } = await api.PUT('/download-clients/{downloadClientId}', {
    params: { path: { downloadClientId: change.downloadClientId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeDownloadClient(downloadClientId: number): Promise<void> {
  const { error } = await api.DELETE('/download-clients/{downloadClientId}', { params: { path: { downloadClientId } } })
  if (error) throw new ApiError(error)
}

/** Logs into a download client; one that fails the test is an outcome, not an error. */
export async function testDownloadClient(downloadClientId: number): Promise<DownloadClientTest> {
  const { data, error } = await api.POST('/download-clients/{downloadClientId}/test', {
    params: { path: { downloadClientId } },
  })
  if (error) throw new ApiError(error)

  return data
}

/** Logs into a download client with settings not saved: those of the client downloadClientId, or of a new one. */
export async function testDownloadClientSettings(trial: {
  downloadClientId?: number | undefined
  draft: DownloadClientDraft
}): Promise<DownloadClientTest> {
  const { data, error } =
    trial.downloadClientId === undefined
      ? await api.POST('/download-clients/test', { body: trial.draft })
      : await api.POST('/download-clients/{downloadClientId}/test', {
          params: { path: { downloadClientId: trial.downloadClientId } },
          body: trial.draft,
        })
  if (error) throw new ApiError(error)

  return data
}

/** The webhooks, by name. */
export async function listWebhooks(): Promise<Webhook[]> {
  const { data, error } = await api.GET('/webhooks')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addWebhook(draft: WebhookDraft): Promise<Webhook> {
  const { data, error } = await api.POST('/webhooks', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

/** Changes the settings of a webhook; it keeps its secret unless the draft states one. */
export async function replaceWebhook(change: { webhookId: number; draft: WebhookDraft }): Promise<Webhook> {
  const { data, error } = await api.PUT('/webhooks/{webhookId}', {
    params: { path: { webhookId: change.webhookId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeWebhook(webhookId: number): Promise<void> {
  const { error } = await api.DELETE('/webhooks/{webhookId}', { params: { path: { webhookId } } })
  if (error) throw new ApiError(error)
}

/** Sends a webhook a test delivery; a receiver that refuses it is an outcome, not an error. */
export async function testWebhook(webhookId: number): Promise<WebhookTest> {
  const { data, error } = await api.POST('/webhooks/{webhookId}/test', { params: { path: { webhookId } } })
  if (error) throw new ApiError(error)

  return data
}

/**
 * Sends a test delivery with settings not saved yet: those of a new webhook,
 * or those a webhook is being changed to, signed with its own secret when the
 * draft states none. Nothing is saved.
 */
export async function testWebhookSettings(trial: { webhookId?: number | undefined; draft: WebhookDraft }): Promise<WebhookTest> {
  const { data, error } =
    trial.webhookId === undefined
      ? await api.POST('/webhooks/test', { body: trial.draft })
      : await api.POST('/webhooks/{webhookId}/test', { params: { path: { webhookId: trial.webhookId } }, body: trial.draft })
  if (error) throw new ApiError(error)

  return data
}

/** A message of each colour as a person reads it, in the order of the legend (ADR 0053). */
export async function listNotificationSamples(language: 'fr' | 'en'): Promise<NotificationSample[]> {
  const { data, error } = await api.GET('/notification-samples', { params: { query: { language } } })
  if (error) throw new ApiError(error)

  return data.items
}

/** What each service a notification can speak to takes, in the order they are offered. */
export async function listNotificationProviders(): Promise<NotificationProvider[]> {
  const { data, error } = await api.GET('/notification-providers')
  if (error) throw new ApiError(error)

  return data.items
}

/** The notifications, by name. */
export async function listNotifications(): Promise<Notification[]> {
  const { data, error } = await api.GET('/notifications')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addNotification(draft: NotificationDraft): Promise<Notification> {
  const { data, error } = await api.POST('/notifications', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

/** Changes the settings of a notification; it keeps every secret the draft leaves out. */
export async function replaceNotification(change: { notificationId: number; draft: NotificationDraft }): Promise<Notification> {
  const { data, error } = await api.PUT('/notifications/{notificationId}', {
    params: { path: { notificationId: change.notificationId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeNotification(notificationId: number): Promise<void> {
  const { error } = await api.DELETE('/notifications/{notificationId}', { params: { path: { notificationId } } })
  if (error) throw new ApiError(error)
}

/** Sends a notification a test message; a service that refuses it is an outcome, not an error. */
export async function testNotification(notificationId: number): Promise<NotificationTest> {
  const { data, error } = await api.POST('/notifications/{notificationId}/test', { params: { path: { notificationId } } })
  if (error) throw new ApiError(error)

  return data
}

/** Sends a test message with the settings of a form, before they are saved. */
export async function testNotificationDraft(test: { draft: NotificationDraft; notificationId?: number }): Promise<NotificationTest> {
  const { data, error } = await api.POST('/notification-tests', { body: test })
  if (error) throw new ApiError(error)

  return data
}

/** The cleanup rules, by name. */
export async function listCleanupRules(): Promise<CleanupRule[]> {
  const { data, error } = await api.GET('/cleanup-rules')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addCleanupRule(draft: CleanupRuleDraft): Promise<CleanupRule> {
  const { data, error } = await api.POST('/cleanup-rules', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

export async function replaceCleanupRule(change: { cleanupRuleId: number; draft: CleanupRuleDraft }): Promise<CleanupRule> {
  const { data, error } = await api.PUT('/cleanup-rules/{cleanupRuleId}', {
    params: { path: { cleanupRuleId: change.cleanupRuleId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeCleanupRule(cleanupRuleId: number): Promise<void> {
  const { error } = await api.DELETE('/cleanup-rules/{cleanupRuleId}', { params: { path: { cleanupRuleId } } })
  if (error) throw new ApiError(error)
}

/** What a rule would remove now, whatever its mode: nothing is removed. */
export async function previewCleanupRule(cleanupRuleId: number): Promise<CleanupPlan> {
  const { data, error } = await api.POST('/cleanup-rules/{cleanupRuleId}/preview', { params: { path: { cleanupRuleId } } })
  if (error) throw new ApiError(error)

  return data
}

/** Runs a rule now, in its own mode: a rule in dry run removes nothing. */
export async function runCleanupRule(cleanupRuleId: number): Promise<CleanupRun> {
  const { data, error } = await api.POST('/cleanup-rules/{cleanupRuleId}/run', { params: { path: { cleanupRuleId } } })
  if (error) throw new ApiError(error)

  return data
}

/** The latest runs of a rule, the latest first. */
export async function listCleanupRuns(cleanupRuleId: number): Promise<CleanupRun[]> {
  const { data, error } = await api.GET('/cleanup-rules/{cleanupRuleId}/runs', { params: { path: { cleanupRuleId } } })
  if (error) throw new ApiError(error)

  return data.items
}

/** The API keys, by name. */
export async function listApiKeys(): Promise<ApiKey[]> {
  const { data, error } = await api.GET('/api-keys')
  if (error) throw new ApiError(error)

  return data.items
}

/** Makes a key: the key itself is in the answer and nowhere else. */
export async function createApiKey(name: string): Promise<ApiKeyCreated> {
  const { data, error } = await api.POST('/api-keys', { body: { name } })
  if (error) throw new ApiError(error)

  return data
}

export async function revokeApiKey(apiKeyId: number): Promise<void> {
  const { error } = await api.DELETE('/api-keys/{apiKeyId}', { params: { path: { apiKeyId } } })
  if (error) throw new ApiError(error)
}

/** Whether calls from other machines need a key. */
export async function getApiAccess(): Promise<boolean> {
  const { data, error } = await api.GET('/api-access')
  if (error) throw new ApiError(error)

  return data.required
}

export async function setApiAccess(required: boolean): Promise<boolean> {
  const { data, error } = await api.PUT('/api-access', { body: { required } })
  if (error) throw new ApiError(error)

  return data.required
}

/** The remote shares downloads are read from, by name. */
export async function listRemoteShares(): Promise<RemoteShare[]> {
  const { data, error } = await api.GET('/remote-shares')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addRemoteShare(draft: RemoteShareDraft): Promise<RemoteShare> {
  const { data, error } = await api.POST('/remote-shares', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

export async function replaceRemoteShare(change: { remoteShareId: number; draft: RemoteShareDraft }): Promise<RemoteShare> {
  const { data, error } = await api.PUT('/remote-shares/{remoteShareId}', {
    params: { path: { remoteShareId: change.remoteShareId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeRemoteShare(remoteShareId: number): Promise<void> {
  const { error } = await api.DELETE('/remote-shares/{remoteShareId}', { params: { path: { remoteShareId } } })
  if (error) throw new ApiError(error)
}

/** Connects to a remote share: a failure is an outcome, not an error. */
export async function testRemoteShare(remoteShareId: number): Promise<RemoteShareTest> {
  const { data, error } = await api.POST('/remote-shares/{remoteShareId}/test', { params: { path: { remoteShareId } } })
  if (error) throw new ApiError(error)

  return data
}

/** Connects to a remote share with settings not saved: those of the share remoteShareId, or of a new one. */
export async function testRemoteShareSettings(trial: { remoteShareId?: number | undefined; draft: RemoteShareDraft }): Promise<RemoteShareTest> {
  const { data, error } =
    trial.remoteShareId === undefined
      ? await api.POST('/remote-shares/test', { body: trial.draft })
      : await api.POST('/remote-shares/{remoteShareId}/test', { params: { path: { remoteShareId: trial.remoteShareId } }, body: trial.draft })
  if (error) throw new ApiError(error)

  return data
}

/** Hands a release a search found to a download client. */
export async function grabRelease(releaseId: string): Promise<Grab> {
  const { data, error } = await api.POST('/grabs', { body: { releaseId } })
  if (error) throw new ApiError(error)

  return data
}

/** The latest grabs: of one media, or only those still followed in their download client. */
export async function listGrabs(filter: { mediaId?: number; active?: boolean }): Promise<Grab[]> {
  const { data, error } = await api.GET('/grabs', { params: { query: { ...filter, limit: BATCH } } })
  if (error) throw new ApiError(error)

  return data.items
}

/** How many grabs, events or blocked releases one call reads or acts on. */
export const BATCH = 200

/** The pages of the queue read at most: the server follows 1000 downloads at once. */
const QUEUE_PAGES = 5

/** Every download under way in its client, page after page: what the menu and the posters show. */
export async function listQueue(): Promise<Grab[]> {
  return (await findWhole({ active: true }, {})).items
}

/**
 * The part of the queue of the activity the criteria keep, whole, with the counts of its first page: downloads under
 * way, and downloaded ones whose import waits, runs or failed (ADR 0054).
 */
export async function findQueue(criteria: ActivityCriteria): Promise<GrabPage> {
  return findWhole({ tab: 'queue' }, criteria)
}

async function findWhole(which: { active?: boolean; tab?: GrabTab }, criteria: ActivityCriteria): Promise<GrabPage> {
  const first = await findGrabs({ ...which, criteria })
  const items = [...first.items]
  let cursor = first.nextCursor
  for (let page = 1; page < QUEUE_PAGES && cursor !== undefined; page++) {
    const next = await findGrabs({ ...which, criteria, cursor })
    items.push(...next.items)
    cursor = next.nextCursor
  }

  return { ...first, items, nextCursor: cursor }
}

/** What giving up on a grab leads to. */
export interface GiveUpOptions {
  blocklist: boolean
  searchAgain: boolean
}

/** Gives up on a grab still under way: its release is blocked and another one is looked for, unless told otherwise. */
export async function failGrab(grabId: number, options?: GiveUpOptions): Promise<Grab> {
  const { data, error } = await api.POST('/grabs/{grabId}/fail', { params: { path: { grabId } }, ...(options === undefined ? {} : { body: options }) })
  if (error) throw new ApiError(error)

  return data
}

/** Removes a grab from sorraa; the download stays in its client. */
export async function forgetGrab(grabId: number): Promise<void> {
  const { error } = await api.DELETE('/grabs/{grabId}', { params: { path: { grabId } } })
  if (error) throw new ApiError(error)
}

/** Splits identifiers into the batches the server takes. */
export function batches(ids: readonly number[]): number[][] {
  const out: number[][] = []
  for (let start = 0; start < ids.length; start += BATCH) out.push(ids.slice(start, start + BATCH))

  return out
}

/** Does one thing to many grabs, a batch at a time; each grab is answered on its own. */
export async function actOnGrabs(action: GrabAction, grabIds: readonly number[], options?: GiveUpOptions): Promise<GrabActionResult[]> {
  const results: GrabActionResult[] = []
  for (const batch of batches(grabIds)) {
    const { data, error } = await api.POST('/grab-actions', { body: { action, grabIds: batch, ...options } })
    if (error) throw new ApiError(error)
    results.push(...data.results)
  }

  return results
}

/** Removes events from the history for good, and says how many there were. */
export async function deleteEvents(ids: readonly number[]): Promise<number> {
  let deleted = 0
  for (const batch of batches(ids)) {
    const { data, error } = await api.POST('/event-deletions', { body: { ids: batch } })
    if (error) throw new ApiError(error)
    deleted += data.deleted
  }

  return deleted
}

/** Takes releases off the blocklist, and says how many there were. */
export async function unblockReleases(ids: readonly number[]): Promise<number> {
  let deleted = 0
  for (const batch of batches(ids)) {
    const { data, error } = await api.POST('/blocked-release-deletions', { body: { ids: batch } })
    if (error) throw new ApiError(error)
    deleted += data.deleted
  }

  return deleted
}

/** The latest releases put on the blocklist. */
export async function listBlockedReleases(): Promise<BlockedRelease[]> {
  const { data, error } = await api.GET('/blocked-releases', { params: { query: { limit: BATCH } } })
  if (error) throw new ApiError(error)

  return data.items
}

export async function unblockRelease(blockedReleaseId: number): Promise<void> {
  const { error } = await api.DELETE('/blocked-releases/{blockedReleaseId}', { params: { path: { blockedReleaseId } } })
  if (error) throw new ApiError(error)
}

/** Brings a completed download into the library; an import that cannot be done is an outcome, said on the grab. */
export async function importGrab(grabId: number): Promise<ImportResult> {
  const { data, error } = await api.POST('/grabs/{grabId}/import', { params: { path: { grabId } } })
  if (error) throw new ApiError(error)

  return data
}

export async function getImportSettings(): Promise<ImportSettings> {
  const { data, error } = await api.GET('/settings/import')
  if (error) throw new ApiError(error)

  return data
}

export async function setImportSettings(settings: ImportSettingsDraft): Promise<ImportSettings> {
  const { data, error } = await api.PUT('/settings/import', { body: settings })
  if (error) throw new ApiError(error)

  return data
}

export async function getMetadataSettings(): Promise<MetadataSettings> {
  const { data, error } = await api.GET('/settings/metadata')
  if (error) throw new ApiError(error)

  return data
}

/** Changes the language of titles; every title of the library is queued for a refresh. */
export async function setMetadataSettings(settings: MetadataSettings): Promise<MetadataSettings> {
  const { data, error } = await api.PUT('/settings/metadata', { body: settings })
  if (error) throw new ApiError(error)

  return data
}

/** What naming templates give on a film and on episodes; nothing is saved. */
export async function previewNaming(naming: NamingTemplates): Promise<NamingExamples> {
  const { data, error } = await api.POST('/naming-previews', { body: naming })
  if (error) throw new ApiError(error)

  return data
}

/** The tokens a template may use, written with a separator and a case, and ready formats, each with what it gives. */
export async function listNamingTokens(separator: NamingSeparator, casing: NamingCase): Promise<NamingTokenCatalog> {
  const { data, error } = await api.GET('/naming-tokens', { params: { query: { separator, case: casing } } })
  if (error) throw new ApiError(error)

  return data
}

export async function listPathMappings(): Promise<PathMapping[]> {
  const { data, error } = await api.GET('/path-mappings')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addPathMapping(draft: PathMappingDraft): Promise<PathMapping> {
  const { data, error } = await api.POST('/path-mappings', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

/** Changes the client, the two folders and the share of a path mapping. */
export async function replacePathMapping(change: { pathMappingId: number; draft: PathMappingDraft }): Promise<PathMapping> {
  const { data, error } = await api.PUT('/path-mappings/{pathMappingId}', {
    params: { path: { pathMappingId: change.pathMappingId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

/** What the trash of the root folders holds. */
export async function getTrash(): Promise<TrashContents> {
  const { data, error } = await api.GET('/trash')
  if (error) throw new ApiError(error)

  return data
}

/** Empties the trash of the root folders for good, and says what that freed. */
export async function emptyTrash(): Promise<TrashContents> {
  const { data, error } = await api.DELETE('/trash')
  if (error) throw new ApiError(error)

  return data
}

export async function removePathMapping(pathMappingId: number): Promise<void> {
  const { error } = await api.DELETE('/path-mappings/{pathMappingId}', { params: { path: { pathMappingId } } })
  if (error) throw new ApiError(error)
}

/** Asks for what a media is missing to be looked for and taken, in the background. */
export async function searchMedia(mediaId: number): Promise<void> {
  const { error } = await api.POST('/media/{mediaId}/searches', { params: { path: { mediaId } } })
  if (error) throw new ApiError(error)
}

/** The latest events of the history: of one media, or of the whole library. */
export async function listEvents(mediaId?: number): Promise<Event[]> {
  const { data, error } = await api.GET('/events', { params: { query: { ...(mediaId === undefined ? {} : { mediaId }), limit: BATCH } } })
  if (error) throw new ApiError(error)

  return data.items
}

/** What comes out from one day to another, both included. */
export async function getCalendar(span: { from: string; to: string }): Promise<Calendar> {
  const { data, error } = await api.GET('/calendar', { params: { query: span } })
  if (error) throw new ApiError(error)

  return data
}

/** Whether this browser has to sign in, whether there is an account, and whether it is signed in. */
export async function getAuthStatus(): Promise<AuthStatus> {
  const { data, error } = await api.GET('/auth/status')
  if (error) throw new ApiError(error)

  return data
}

/** Makes the first account and signs it in. */
export async function setupAccount(credentials: { username: string; password: string }): Promise<void> {
  const { error } = await api.POST('/auth/setup', { body: credentials })
  if (error) throw new ApiError(error)
}

export async function login(credentials: { username: string; password: string }): Promise<void> {
  const { error } = await api.POST('/auth/login', { body: credentials })
  if (error) throw new ApiError(error)
}

export async function logout(): Promise<void> {
  const { error } = await api.POST('/auth/logout')
  if (error) throw new ApiError(error)
}

/** Why a film, season or episode is as it is: the last conclusion of the engine and the next attempt. */
export async function getUnitDecision(target: { mediaId: number; unitId: number }): Promise<UnitWhy> {
  const { data, error } = await api.GET('/media/{mediaId}/units/{unitId}/decision', { params: { path: target } })
  if (error) throw new ApiError(error)

  return data
}

/** What a list of wanted units can be narrowed to, and the page of it to read. */
export interface WantedQuery {
  kind?: MediaKind
  qualityProfileId?: number
  /** Release dates, as `2008-01-20`. */
  from?: string
  to?: string
  cursor?: string
}

/** A page of the monitored films and episodes already out that no file is held of. */
export async function listMissing(query: WantedQuery): Promise<WantedPage> {
  const { data, error } = await api.GET('/wanted/missing', { params: { query } })
  if (error) throw new ApiError(error)

  return data
}

/** A page of the monitored films and episodes whose file is below the cutoff of its profile. */
export async function listCutoffUnmet(query: WantedQuery): Promise<WantedPage> {
  const { data, error } = await api.GET('/wanted/cutoff-unmet', { params: { query } })
  if (error) throw new ApiError(error)

  return data
}

/** What the last check found wrong with the installation. */
export async function getSystemHealth(): Promise<SystemHealth> {
  const { data, error } = await api.GET('/system-health')
  if (error) throw new ApiError(error)

  return data
}

/**
 * Compares the library with the disk; without apply, only says what would
 * change. With addTitles it is a full import: the folders no title holds are
 * brought in too.
 */
export async function rescanLibrary({ apply, addTitles }: { apply: boolean; addTitles: boolean }): Promise<LibraryRescan> {
  const { data, error } = await api.POST('/library/rescans', { body: { apply, addTitles } })
  if (error) throw new ApiError(error)

  return data
}

/** Checks the installation now, and answers with what is found. */
export async function runHealthCheck(): Promise<SystemHealth> {
  const { data, error } = await api.POST('/system-health/checks')
  if (error) throw new ApiError(error)

  return data
}

/**
 * Reads again the names of the files whose tracks were never probed: the
 * languages they state are added, and their format score worked out again.
 */
export async function readLibraryNames(): Promise<LibraryNameReading> {
  const { data, error } = await api.POST('/library/name-readings')
  if (error) throw new ApiError(error)

  return data
}

/** Starts a scan of the root folders for duplicates and unused files, or joins the one that runs. */
export async function scanLibraryTidy(): Promise<LibraryTidyScan> {
  const { data, error } = await api.POST('/library/tidy-scans')
  if (error) throw new ApiError(error)

  return data
}

/** The tidy scan started last, running or ended; null when none was started since the service started. */
export async function getLatestLibraryTidyScan(): Promise<LibraryTidyScan | null> {
  const { data, error, response } = await api.GET('/library/tidy-scans/latest')
  if (response.status === 404) return null
  if (error) throw new ApiError(error)

  return data
}

/** When the library is scanned for duplicates on its own. */
export async function getLibraryTidySchedule(): Promise<LibraryTidySchedule> {
  const { data, error } = await api.GET('/library/tidy-schedule')
  if (error) throw new ApiError(error)

  return data
}

/** Changes how often the library is scanned on its own. */
export async function setLibraryTidySchedule(every: TidyScanEvery): Promise<LibraryTidySchedule> {
  const { data, error } = await api.PUT('/library/tidy-schedule', { body: { every } })
  if (error) throw new ApiError(error)

  return data
}

/** Removes the verified files (to trash or permanently) and video-less folders. */
export async function deleteLibraryTidyItems(request: LibraryTidyDeleteRequest): Promise<LibraryTidyDeleteReport> {
  const { data, error } = await api.POST('/library/tidy-deletions', { body: request })
  if (error) throw new ApiError(error)

  return data
}

/** Starts, in the background, the removal of the findings given (ADR 0075). */
export async function startLibraryTidyDeletion(request: LibraryTidyDeleteRequest): Promise<LibraryTidyDeletionRun> {
  const { data, error } = await api.POST('/library/tidy-deletion-runs', { body: request })
  if (error) throw new ApiError(error)

  return data
}

/** The removal run started last, running or ended; null when none was started since the service started. */
export async function getLatestLibraryTidyDeletion(): Promise<LibraryTidyDeletionRun | null> {
  const { data, error, response } = await api.GET('/library/tidy-deletion-runs/latest')
  if (response.status === 404) return null
  if (error) throw new ApiError(error)

  return data
}

/** Asks a removal run to stop once the item being removed is done. */
export async function stopLibraryTidyDeletion(tidyDeletionRunId: number): Promise<LibraryTidyDeletionRun> {
  const { data, error } = await api.POST('/library/tidy-deletion-runs/{tidyDeletionRunId}/stop', { params: { path: { tidyDeletionRunId } } })
  if (error) throw new ApiError(error)

  return data
}

/** A page of the findings the tidy scans leave out, the latest ignored first. */
export async function listLibraryTidyIgnores(cursor?: string): Promise<LibraryTidyIgnorePage> {
  const { data, error } = await api.GET('/library/tidy-ignores', { params: { query: { cursor, limit: 50 } } })
  if (error) throw new ApiError(error)

  return data
}

/** Leaves findings out of the tidy scans from now on; returns how many were not ignored before. */
export async function ignoreLibraryTidyItems(items: LibraryTidyIgnoreItem[]): Promise<number> {
  const { data, error } = await api.POST('/library/tidy-ignores', { body: { items } })
  if (error) throw new ApiError(error)

  return data.ignored
}

/** Stops ignoring one finding: it comes back at the next scan. */
export async function unignoreLibraryTidyItem(tidyIgnoreId: number): Promise<void> {
  const { error } = await api.DELETE('/library/tidy-ignores/{tidyIgnoreId}', { params: { path: { tidyIgnoreId } } })
  if (error) throw new ApiError(error)
}

/** Stops ignoring every finding. */
export async function clearLibraryTidyIgnores(): Promise<void> {
  const { error } = await api.DELETE('/library/tidy-ignores')
  if (error) throw new ApiError(error)
}

/** Previews or applies configured naming templates across existing library files. */
export async function renameLibrary(request: LibraryRenameRequest): Promise<LibraryRenameReport> {
  const { data, error } = await api.POST('/library/renames', { body: request })
  if (error) throw new ApiError(error)

  return data
}

/** Starts, in the background, a preview or an application of the naming templates; refused while one runs. */
export async function startLibraryRename(request: LibraryRenameRequest): Promise<LibraryRenameRun> {
  const { data, error } = await api.POST('/library/rename-runs', { body: request })
  if (error) throw new ApiError(error)

  return data
}

/** Asks a rename run to stop once the file being renamed is done; returns the run, stopping or ended. */
export async function stopLibraryRename(renameRunId: number): Promise<LibraryRenameRun> {
  const { data, error } = await api.POST('/library/rename-runs/{renameRunId}/stop', { params: { path: { renameRunId } } })
  if (error) throw new ApiError(error)

  return data
}

/** The rename run started last, running or ended; null when none was started since the service started. */
export async function getLatestLibraryRename(): Promise<LibraryRenameRun | null> {
  const { data, error, response } = await api.GET('/library/rename-runs/latest')
  if (response.status === 404) return null
  if (error) throw new ApiError(error)

  return data
}

export type FormatLadder = components['schemas']['FormatLadder']
export type FormatLadderDraft = components['schemas']['FormatLadderDraft']
export type FormatImportPreview = components['schemas']['FormatImportPreview']
export type QualityProfilePreset = components['schemas']['QualityProfilePreset']
export type PresetFormat = components['schemas']['PresetFormat']
export type QualityProfilePresetApplied = components['schemas']['QualityProfilePresetApplied']
export type SimulatedRelease = components['schemas']['SimulatedRelease']
export type SimulatedDecisions = components['schemas']['SimulatedDecisions']

export async function listFormatLadders(): Promise<FormatLadder[]> {
  const { data, error } = await api.GET('/format-ladders')
  if (error) throw new ApiError(error)

  return data.items
}

export async function addFormatLadder(draft: FormatLadderDraft): Promise<FormatLadder> {
  const { data, error } = await api.POST('/format-ladders', { body: draft })
  if (error) throw new ApiError(error)

  return data
}

/** Replaces a ladder and its tiers; the tiers that give their id keep their scores. */
export async function replaceFormatLadder(change: { formatLadderId: number; draft: FormatLadderDraft }): Promise<FormatLadder> {
  const { data, error } = await api.PUT('/format-ladders/{formatLadderId}', {
    params: { path: { formatLadderId: change.formatLadderId } },
    body: change.draft,
  })
  if (error) throw new ApiError(error)

  return data
}

export async function removeFormatLadder(formatLadderId: number): Promise<void> {
  const { error } = await api.DELETE('/format-ladders/{formatLadderId}', { params: { path: { formatLadderId } } })
  if (error) throw new ApiError(error)
}

/** Reads custom formats exported by Sonarr or Radarr; nothing is stored. */
export async function previewFormatImport(text: string): Promise<FormatImportPreview> {
  const { data, error } = await api.POST('/custom-formats/import-preview', { body: { text } })
  if (error) throw new ApiError(error)

  return data
}

export async function listQualityProfilePresets(): Promise<QualityProfilePreset[]> {
  const { data, error } = await api.GET('/quality-profile-presets')
  if (error) throw new ApiError(error)

  return data.items
}

/** Creates a quality profile from a preset, with the ladders and the formats it needs. */
export async function applyQualityProfilePreset(request: {
  presetId: string
  name: string
  defaultFor: MediaKind[]
}): Promise<QualityProfilePresetApplied> {
  const { data, error } = await api.POST('/quality-profile-presets/{presetId}/apply', {
    params: { path: { presetId: request.presetId } },
    body: { name: request.name, defaultFor: request.defaultFor },
  })
  if (error) throw new ApiError(error)

  return data
}

/** Weighs releases against profiles that are not saved; nothing is stored. */
export async function simulateQualityProfiles(
  request: components['schemas']['QualityProfileSimulationRequest'],
): Promise<SimulatedDecisions[]> {
  const { data, error } = await api.POST('/quality-profile-simulations', { body: request })
  if (error) throw new ApiError(error)

  return data.items
}

export type MediaFileDetail = components['schemas']['MediaFileDetail']
export type MediaFileDetails = components['schemas']['MediaFileDetails']
export type MediaInfo = components['schemas']['MediaInfo']
export type ProfileTerms = components['schemas']['ProfileTerms']

/** Every file a media holds, in detail, with the terms of the profiles of its versions (ADR 0046). */
export async function listMediaFiles(mediaId: number): Promise<MediaFileDetails> {
  const { data, error } = await api.GET('/media/{mediaId}/files', { params: { path: { mediaId } } })
  if (error) throw new ApiError(error)

  return data
}

/** What happened to a film, season or episode of a media; for an episode, with its season. */
export async function listUnitEvents(target: { mediaId: number; unitId: number }): Promise<Event[]> {
  const { data, error } = await api.GET('/events', { params: { query: { ...target, limit: BATCH } } })
  if (error) throw new ApiError(error)

  return data.items
}
