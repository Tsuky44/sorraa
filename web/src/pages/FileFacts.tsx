import type { MediaFileDetail, ProfileTerms } from '../api/client'
import { type NameOf, signed } from '../choice'
import { fill } from '../decision'
import { atScoreCutoff, audioLanguages, contentOf, languageCode, scoreScale } from '../files'
import { formatDate, formatDateTime, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { formatRuntime, formatSize } from '../library'

/** Opens the history of the unit a file is held for. */
export interface HistoryLink {
  label: string
  onOpen: () => void
}

/** The quality of a file, marked when it is under the cutoff of its profile. */
export function QualityChip({ file, nameOf }: { file: MediaFileDetail; nameOf: NameOf }) {
  return (
    <span className="file-quality" data-below={file.belowCutoff || undefined} title={file.belowCutoff ? t('files.below.hint') : undefined}>
      {nameOf(file.quality)}
    </span>
  )
}

/** The score of a file and a bar of where it stands against the score cutoff. */
export function ScoreCell({ file, terms }: { file: MediaFileDetail; terms: ProfileTerms | undefined }) {
  // Against the score cutoff when the profile has one: full once reached.
  const cutoff = terms?.formatScoreCutoff
  const filled = cutoff === undefined ? scoreScale(file.formatScore, terms).score : Math.min(100, (Math.max(file.formatScore, 0) / cutoff) * 100)

  return (
    <span className="file-score" data-done={atScoreCutoff(file, terms) || undefined}>
      {file.formatScore}
      <span className="file-score-bar" aria-hidden="true">
        <span style={{ width: `${filled}%` }} />
      </span>
    </span>
  )
}

/** When a file arrived, as a link to the history of its unit. */
export function ArrivalButton({ file, history, long = false }: { file: MediaFileDetail; history: HistoryLink; long?: boolean }) {
  const date = formatDate(file.importedAt)

  return (
    <button
      type="button"
      className="file-date"
      title={`${t(file.upgraded ? 'files.added.upgraded' : 'files.added.imported')} · ${t('files.history.open')}`}
      aria-label={`${t('files.history.open')} : ${history.label}`}
      onClick={history.onOpen}
    >
      {long ? fill(t(file.upgraded ? 'files.date.upgraded' : 'files.date.imported'), { date }) : date}
    </button>
  )
}

/** Everything known of a file: the file itself, what it holds, and how its profile scores it. */
export function FileFacts({
  file,
  terms,
  nameOf,
  history,
}: {
  file: MediaFileDetail
  terms: ProfileTerms | undefined
  nameOf: NameOf
  history?: HistoryLink
}) {
  const content = contentOf(file)
  const where = file.absolutePath ?? file.path
  const cut = Math.max(where.lastIndexOf('/'), where.lastIndexOf('\\'))
  const scale = scoreScale(file.formatScore, terms)
  const source = content.probed ? 'files.source.probed' : file.nameFrom === 'release' ? 'files.source.release' : 'files.source.file'

  return (
    <div className="file-facts">
      <section aria-label={t('files.part.file')}>
        <h3 className="file-part">{t('files.part.file')}</h3>
        <dl className="file-kv">
          <dt>{t('files.name')}</dt>
          <dd className="path">{where.slice(cut + 1)}</dd>
          <dt>{t('files.folder')}</dt>
          <dd className="path">{cut > 0 ? where.slice(0, cut) : '/'}</dd>
          <dt>{t('files.size')}</dt>
          <dd>
            {formatSize(file.size)} <span className="meta">· {fill(t('files.bytes'), { bytes: file.size.toLocaleString() })}</span>
          </dd>
          <dt>{t('files.release')}</dt>
          {file.releaseName === '' ? <dd className="meta">{t('files.release.none')}</dd> : <dd className="path">{file.releaseName}</dd>}
          <dt>{t('files.added')}</dt>
          <dd>
            {formatDateTime(file.importedAt)} · {t(file.upgraded ? 'files.added.upgraded' : 'files.added.imported')}
          </dd>
        </dl>
        {history !== undefined && (
          <button type="button" className="file-history" onClick={history.onOpen}>
            <Icon name="activity" size={15} />
            {history.label}
          </button>
        )}
      </section>
      <section aria-label={t('files.part.content')}>
        <h3 className="file-part">
          {t('files.part.content')} <span className="file-source">{t(source)}</span>
        </h3>
        <dl className="file-kv">
          <dt>{t('files.quality')}</dt>
          <dd>{nameOf(file.quality)}</dd>
          <dt>{t('files.video')}</dt>
          <Known values={content.video} />
          <dt>{t('files.audio')}</dt>
          {content.probed ? <Known values={content.audio} /> : <Known values={audioOfName(file, content.audio)} />}
          <dt>{t('files.subtitles')}</dt>
          {content.probed && content.subtitles.length === 0 ? <dd>{t('files.subtitles.none')}</dd> : <Known values={content.subtitles} />}
          <dt>{t('files.group')}</dt>
          {content.group === undefined ? <dd className="meta">{t('files.unknown')}</dd> : <dd>{content.group}</dd>}
          {file.mediaInfo?.durationSeconds !== undefined && (
            <>
              <dt>{t('files.duration')}</dt>
              <dd>{formatRuntime(Math.round(file.mediaInfo.durationSeconds / 60))}</dd>
            </>
          )}
        </dl>
        {!content.probed && <p className="meta file-note">{t('files.unprobed')}</p>}
      </section>
      <section aria-label={t('files.part.score')}>
        <h3 className="file-part">{terms === undefined ? t('files.part.score') : fill(t('files.part.score.profile'), { profile: terms.name })}</h3>
        {file.formats.length === 0 ? (
          <p className="meta">{t('choice.formats.none')}</p>
        ) : (
          <ul className="file-formats">
            {file.formats.map(format => (
              <li key={format.id}>
                <span>{format.ladder === undefined ? format.name : `${format.ladder} · ${format.name}`}</span>
                <span data-score={format.forbidden === true || format.score < 0 ? 'minus' : format.score > 0 ? 'plus' : undefined}>
                  {format.forbidden === true ? t('choice.formats.forbidden') : signed(format.score)}
                </span>
              </li>
            ))}
            <li className="file-total">
              <span>{t('files.total')}</span>
              <span>{file.currentFormatScore}</span>
            </li>
          </ul>
        )}
        {file.currentFormatScore !== file.formatScore && <p className="meta">{fill(t('files.score.changed'), { score: String(file.formatScore) })}</p>}
        {terms !== undefined && (
          <div className="file-scale" aria-hidden="true">
            <span className="file-scale-fill" data-done={atScoreCutoff(file, terms) || undefined} style={{ width: `${scale.score}%` }} />
            {scale.minimum !== undefined && (
              <span className="file-tick" style={{ left: `${scale.minimum}%` }}>
                <span>{fill(t('files.score.minimum'), { score: String(terms.minFormatScore) })}</span>
              </span>
            )}
            {scale.cutoff !== undefined && terms.formatScoreCutoff !== undefined && (
              <span className="file-tick" style={{ left: `${scale.cutoff}%` }}>
                <span>{fill(t('files.score.cutoff'), { score: String(terms.formatScoreCutoff) })}</span>
              </span>
            )}
          </div>
        )}
        <Verdict file={file} terms={terms} nameOf={nameOf} />
      </section>
    </div>
  )
}

/** The audio of a file never probed: what its name says, else its languages alone. */
function audioOfName(file: MediaFileDetail, audio: readonly string[]): string[] {
  if (audio.length > 0) return [...audio]
  const languages = audioLanguages(file).map(languageCode)

  return languages.length === 0 ? [] : [languages.join(' · ')]
}

/** What a list of facts says, or that nothing says it. */
function Known({ values }: { values: readonly string[] }) {
  if (values.length === 0) return <dd className="meta">{t('files.unknown')}</dd>

  return <dd>{values.join(' · ')}</dd>
}

/** What the profile will do with the file. */
function Verdict({ file, terms, nameOf }: { file: MediaFileDetail; terms: ProfileTerms | undefined; nameOf: NameOf }) {
  if (terms === undefined) return <p className="meta">{t('files.verdict.none')}</p>
  const values = { quality: nameOf(file.quality), cutoff: nameOf(terms.cutoff), gain: String(terms.minFormatScoreGain) }
  if (!terms.upgradesAllowed) return <p className="meta">{t('choice.quality.noUpgrades')}</p>
  if (file.belowCutoff) {
    return (
      <p className="file-verdict" data-tone="warning">
        {fill(t('files.verdict.below'), values)}
      </p>
    )
  }
  if (atScoreCutoff(file, terms)) {
    return (
      <p className="file-verdict" data-tone="success">
        {fill(t('files.verdict.done'), values)}
      </p>
    )
  }

  return (
    <p className="file-verdict">{fill(t(terms.formatScoreCutoff === undefined ? 'files.verdict.score.open' : 'files.verdict.score'), values)}</p>
  )
}

/** The one file of a film, its line first, then everything known of it. */
export function FileCard({
  file,
  terms,
  nameOf,
  history,
}: {
  file: MediaFileDetail
  terms: ProfileTerms | undefined
  nameOf: NameOf
  history: HistoryLink
}) {
  const content = contentOf(file)
  const line = [formatSize(file.size), content.video.join(' · '), (content.probed ? content.audio : audioOfName(file, content.audio)).join(', ')].filter(
    Boolean,
  )

  return (
    <div className="file-card">
      <div className="file-card-head">
        <QualityChip file={file} nameOf={nameOf} />
        {line.map(part => (
          <span key={part} className="meta">
            {part}
          </span>
        ))}
        <ScoreCell file={file} terms={terms} />
        <ArrivalButton file={file} history={history} long />
      </div>
      <FileFacts file={file} terms={terms} nameOf={nameOf} history={history} />
    </div>
  )
}
