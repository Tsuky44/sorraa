import type { Condition } from './api/client'
import { t } from './i18n'

/** One condition as a sentence: "Codec vidéo : h265", "pas Groupe : evo". */
export function conditionText(condition: Condition): string {
  const text = `${t(`condition.${condition.kind}`)} : ${condition.value}`
  if (condition.negate === true) return `${t('settings.formats.not')} ${text}`

  return condition.required === true ? `${text} (${t('settings.formats.required')})` : text
}
