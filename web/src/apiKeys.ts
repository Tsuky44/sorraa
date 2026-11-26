/**
 * Whether the rule that requires an API key can be switched: off at any time,
 * on only once a key exists, so that nobody is locked out (ADR 0023).
 */
export function accessSwitchable(keys: number, required: boolean): boolean {
  return required || keys > 0
}

/** Whether revoking one of `keys` also lifts the rule: without any key left, the API stops requiring one. */
export function revokeLiftsRule(keys: number, required: boolean): boolean {
  return required && keys === 1
}
