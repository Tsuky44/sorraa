import { language, t } from './i18n'

/** The audio languages a release name can state, as ISO 639-1 codes. */
export const LANGUAGES = [
  'fr',
  'en',
  'de',
  'es',
  'it',
  'pt',
  'nl',
  'ja',
  'ko',
  'zh',
  'ru',
  'pl',
  'sv',
  'da',
  'no',
  'fi',
  'hi',
  'tr',
  'cs',
  'hu',
  'el',
  'uk',
  'ar',
  'he',
] as const

/** Stands for several audio tracks whose languages are not listed. */
export const MULTI = 'multi'

/** Stands for the original language of the title, which the name does not say (German DL). */
export const ORIGINAL = 'original'

const names = new Intl.DisplayNames([language], { type: 'language' })

/** The name of a language in the language of the interface. */
export function languageName(code: string): string {
  if (code === MULTI) return t('language.multi')
  if (code === ORIGINAL) return t('language.original')
  try {
    return names.of(code) ?? code
  } catch {
    return code
  }
}
