import { onUnmounted } from 'vue'

// Aborting is best effort. A response already queued for delivery must also pass the ID check.
export function useLatestRequest(timeoutMs: number) {
  let id = 0
  let active: AbortController | undefined
  let timer: ReturnType<typeof setTimeout> | undefined

  function cancel() {
    id++
    clearTimeout(timer)
    active?.abort()
    active = undefined
  }

  function start(onTimeout: () => void) {
    cancel()
    const requestId = id
    active = new AbortController()
    const current = () => requestId === id
    timer = setTimeout(() => {
      if (!current()) return
      cancel()
      onTimeout()
    }, timeoutMs)
    return {
      signal: active.signal,
      current,
      finish() {
        if (!current()) return
        clearTimeout(timer)
        active = undefined
      },
    }
  }

  onUnmounted(cancel)
  return { start, cancel }
}
