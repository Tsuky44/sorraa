import type { Grab, MediaFileDetail, MediaFileDetails, ProfileTerms } from './api/client'
import { t } from './i18n'

/** The files of a media, by the unit they hold: one per version. */
export function filesByUnit(files: readonly MediaFileDetail[]): Map<number, MediaFileDetail[]> {
  const byUnit = new Map<number, MediaFileDetail[]>()
  for (const file of files) byUnit.set(file.unitId, [...(byUnit.get(file.unitId) ?? []), file])

  return byUnit
}

/** The terms of the profile a version follows, if any. */
export type TermsOf = (versionId: number) => ProfileTerms | undefined

export function termsOf(details: MediaFileDetails | undefined): TermsOf {
  const terms = new Map(details?.versions.map(version => [version.versionId, version.profile]) ?? [])

  return versionId => terms.get(versionId)
}

/** What a season, or any set of files, holds at a glance. */
export interface Recap {
  files: number
  size: number
  /** The qualities held, the most held first. */
  qualities: { quality: string; count: number }[]
  /** The least and the greatest score; absent without a file. */
  scores?: { least: number; most: number }
  /** The score past which the profile no longer upgrades; absent when none. */
  scoreCutoff?: number
  /** How many files are in a quality under the cutoff of their profile. */
  belowCutoff: number
  /** When the latest file arrived. */
  latest?: string
  /** The audio languages the files hold, in the order first met. */
  languages: string[]
  /** How many files tell their languages. */
  withLanguages: number
}

export function recapOf(files: readonly MediaFileDetail[], terms: TermsOf): Recap {
  const recap: Recap = { files: files.length, size: 0, qualities: [], belowCutoff: 0, languages: [], withLanguages: 0 }
  const qualities = new Map<string, number>()
  for (const file of files) {
    recap.size += file.size
    qualities.set(file.quality, (qualities.get(file.quality) ?? 0) + 1)
    recap.scores =
      recap.scores === undefined
        ? { least: file.formatScore, most: file.formatScore }
        : { least: Math.min(recap.scores.least, file.formatScore), most: Math.max(recap.scores.most, file.formatScore) }
    if (file.belowCutoff) recap.belowCutoff += 1
    if (recap.latest === undefined || file.importedAt > recap.latest) recap.latest = file.importedAt
    const spoken = audioLanguages(file)
    if (spoken.length > 0) recap.withLanguages += 1
    for (const language of spoken) if (!recap.languages.includes(language)) recap.languages.push(language)
    recap.scoreCutoff ??= terms(file.versionId)?.formatScoreCutoff
  }
  recap.qualities = [...qualities].map(([quality, count]) => ({ quality, count })).sort((a, b) => b.count - a.count)

  return recap
}

/**
 * The audio languages of a file: those the engine weighs it with, else what
 * its name says. MULTi says nothing more once a language is known.
 */
export function audioLanguages(file: MediaFileDetail): string[] {
  const stated = file.languages.length > 0 ? file.languages : file.name.languages
  const known = stated.filter(code => code !== 'multi' && code !== 'original')

  return known.length > 0 ? known : stated.filter(code => code === 'multi')
}

/** A language code as a file row writes it: FR, EN, MULTi. */
export function languageCode(code: string): string {
  return code === 'multi' ? 'MULTi' : code.toUpperCase()
}

const VIDEO_CODECS: Readonly<Record<string, string>> = {
  hevc: 'H.265',
  h265: 'H.265',
  h264: 'H.264',
  av1: 'AV1',
  vp9: 'VP9',
  xvid: 'XviD',
  mpeg4: 'MPEG-4',
  mpeg2: 'MPEG-2',
  mpeg2video: 'MPEG-2',
  vc1: 'VC-1',
}

const AUDIO_CODECS: Readonly<Record<string, string>> = {
  eac3: 'EAC3',
  ac3: 'AC3',
  aac: 'AAC',
  truehd: 'TrueHD',
  dts: 'DTS',
  'dts-hd': 'DTS-HD',
  'dts-x': 'DTS:X',
  flac: 'FLAC',
  opus: 'Opus',
  mp3: 'MP3',
  pcm: 'PCM',
}

const HDR_FORMATS: Readonly<Record<string, string>> = {
  dv: 'Dolby Vision',
  hdr10: 'HDR10',
  hdr10plus: 'HDR10+',
  hlg: 'HLG',
  hdr: 'HDR',
}

export function videoCodecName(codec: string): string {
  return VIDEO_CODECS[codec.toLowerCase()] ?? codec.toUpperCase()
}

export function audioCodecName(codec: string): string {
  return AUDIO_CODECS[codec.toLowerCase()] ?? (codec.startsWith('pcm_') ? 'PCM' : codec.toUpperCase())
}

export function hdrName(format: string): string {
  return HDR_FORMATS[format] ?? format.toUpperCase()
}

/** How many channels a layout says, as people write it: 5.1, 7.1, 2.0. */
function channelsText(channels: number, layout: string | undefined): string {
  const told = layout?.match(/^(\d\.\d)/)?.[1]
  if (told !== undefined) return told
  if (layout === 'stereo' || channels === 2) return '2.0'
  if (layout === 'mono' || channels === 1) return '1.0'
  if (channels === 6) return '5.1'
  if (channels === 8) return '7.1'

  return String(channels)
}

/** What is known of the content of a file, and where it was read. */
export interface Content {
  /** Read in the file itself (true), or what its name says (false). */
  probed: boolean
  /** The codec, the definition, the HDR formats; empty parts are left out. */
  video: string[]
  /** One line per audio track, or what the name says of the audio. */
  audio: string[]
  subtitles: string[]
  group?: string
}

export function contentOf(file: MediaFileDetail): Content {
  const info = file.mediaInfo
  const group = file.name.group
  if (info !== undefined) {
    const video = info.video
    const audio = info.audio.map(track =>
      [audioCodecName(track.codec), channelsText(track.channels, track.layout), track.language === undefined ? '' : languageCode(track.language)]
        .filter(Boolean)
        .join(' '),
    )
    const subtitles = info.subtitles.map(
      track => `${track.language === undefined ? '?' : languageCode(track.language)}${track.forced ? ` ${t('files.subtitles.forced')}` : ''}`,
    )

    return {
      probed: true,
      video:
        video === undefined
          ? []
          : [
              videoCodecName(video.codec),
              `${video.width}×${video.height}`,
              video.bitDepth === undefined ? '' : `${video.bitDepth} bits`,
              ...video.hdr.map(hdrName),
            ].filter(Boolean),
      audio,
      subtitles,
      ...(group === undefined ? {} : { group }),
    }
  }

  const name = file.name
  const languages = audioLanguages(file).map(languageCode).join(' · ')
  const audio = [name.audioCodec === undefined ? '' : audioCodecName(name.audioCodec), name.audioChannels ?? '', languages].filter(Boolean).join(' ')

  return {
    probed: false,
    video: [
      name.videoCodec === undefined ? '' : videoCodecName(name.videoCodec),
      name.resolution === undefined ? '' : `${name.resolution}p`,
      name.bitDepth === undefined ? '' : `${name.bitDepth} bits`,
      ...name.hdr.map(hdrName),
    ].filter(Boolean),
    audio: audio === '' ? [] : [audio],
    subtitles: name.subtitleLanguages.map(languageCode),
    ...(group === undefined ? {} : { group }),
  }
}

/** Where a score sits between the least score and the cutoff of a profile, in percent of a scale. */
export interface ScoreScale {
  score: number
  minimum?: number
  cutoff?: number
}

export function scoreScale(score: number, terms: ProfileTerms | undefined): ScoreScale {
  const cutoff = terms?.formatScoreCutoff
  const top = Math.max(score, (cutoff ?? 0) * 1.07, terms?.minFormatScore ?? 0, 1)
  const at = (value: number) => Math.max(0, Math.min(100, (value / top) * 100))

  return {
    score: at(score),
    ...(terms === undefined || terms.minFormatScore <= 0 ? {} : { minimum: at(terms.minFormatScore) }),
    ...(cutoff === undefined ? {} : { cutoff: at(cutoff) }),
  }
}

/** Whether the score of a file reached the score cutoff of its profile. */
export function atScoreCutoff(file: MediaFileDetail, terms: ProfileTerms | undefined): boolean {
  return terms?.formatScoreCutoff !== undefined && file.formatScore >= terms.formatScoreCutoff
}

const ENDED: ReadonlySet<Grab['status']> = new Set(['imported', 'unneeded', 'failed', 'missing'])

/** The latest grab of a unit still on its way, if any. */
export function pendingGrab(grabs: readonly Grab[] | undefined, unitId: number): Grab | undefined {
  return grabs
    ?.filter(grab => grab.unitId === unitId && !ENDED.has(grab.status))
    .reduce<Grab | undefined>((latest, grab) => (latest === undefined || grab.grabbedAt > latest.grabbedAt ? grab : latest), undefined)
}
