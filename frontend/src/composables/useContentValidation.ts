import { onUnmounted, shallowRef } from 'vue'
import type { Draft } from '../types/campaign'
import { isReport, type Report } from '../types/validation'
import { useLatestRequest } from './useLatestRequest'

export type Validation =
  | { status: 'idle' | 'pending' | 'validating' | 'error' | 'too_large' }
  | { status: 'valid' | 'invalid'; report: Report; checked: Draft }

export function useContentValidation() {
  const state = shallowRef<Validation>({ status: 'idle' })
  const requests = useLatestRequest(6_000)
  let timer: ReturnType<typeof setTimeout> | undefined

  function reset() {
    clearTimeout(timer)
    requests.cancel()
    state.value = { status: 'idle' }
  }
  onUnmounted(() => clearTimeout(timer))

  function check(draft: Draft, debounce = false) {
    reset()
    if (debounce) {
      state.value = { status: 'pending' }
      timer = setTimeout(() => void validate(draft), 400)
    } else void validate(draft)
  }

  async function validate(draft: Draft) {
    const body = JSON.stringify(draft)
    if (new TextEncoder().encode(body).length > 64 * 1024) {
      state.value = { status: 'too_large' }
      return
    }
    const request = requests.start(() => { state.value = { status: 'error' } })
    state.value = { status: 'validating' }
    try {
      const response = await fetch('/api/content/validate', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body, signal: request.signal,
      })
      if (!response.ok) throw new Error('Validation unavailable')
      const report: unknown = await response.json()
      if (!request.current()) return
      if (!isReport(report)) throw new Error('Invalid validation response')
      state.value = { status: report.valid ? 'valid' : 'invalid', report, checked: draft }
    } catch {
      if (request.current()) state.value = { status: 'error' }
    } finally {
      request.finish()
    }
  }

  return { state, check, reset }
}
