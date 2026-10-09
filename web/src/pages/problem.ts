import { ApiError } from '../api/client'
import { t } from '../i18n'

/** What to tell the user about a failed API call. */
export function problemText(error: unknown): string {
  return error instanceof ApiError ? t(`problem.${error.problem.code}`) : t('problem.internal_error')
}
