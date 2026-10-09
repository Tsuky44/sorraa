import { en } from './en'
import { fr } from './fr'

export type MessageKey = keyof typeof en
/** One language: a text for every key of the reference language. */
export type Messages = Record<MessageKey, string>

export const languages = { en, fr } satisfies Record<string, Messages>
export type Language = keyof typeof languages

/** The first of the browser's preferred languages the interface speaks. */
export function pickLanguage(preferred: readonly string[]): Language {
  for (const tag of preferred) {
    const base = tag.toLowerCase().split('-')[0]
    if (base !== undefined && base in languages) return base as Language
  }

  return 'en'
}

export const language: Language = pickLanguage(
  typeof navigator === 'undefined' ? [] : navigator.languages,
)

export function t(key: MessageKey): string {
  return languages[language][key]
}
