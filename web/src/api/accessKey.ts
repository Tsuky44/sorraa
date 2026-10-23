const STORAGE_KEY = 'sorraa.accessKey'

/** Told when the server refuses a call for want of a key, and when a key is kept. */
export const ACCESS_KEY_EVENT = 'sorraa:access-key'

/** The API key this browser presents, or nothing: it only matters once keys are required. */
export function storedAccessKey(): string {
  try {
    return localStorage.getItem(STORAGE_KEY) ?? ''
  } catch {
    return ''
  }
}

/** Keeps the key this browser presents; an empty key forgets it. */
export function keepAccessKey(key: string): void {
  try {
    if (key === '') localStorage.removeItem(STORAGE_KEY)
    else localStorage.setItem(STORAGE_KEY, key)
  } catch {
    // Without storage the key lasts until the page is reloaded, which is all it can do.
  }
}

/** Whether a response says the call needed a key it did not carry. */
export function isKeyRefusal(status: number): boolean {
  return status === 401
}
