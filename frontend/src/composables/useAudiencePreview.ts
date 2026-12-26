import { shallowRef } from 'vue'
import { isAudience, type Audience, type Segment } from '../types/campaign'
import { useLatestRequest } from './useLatestRequest'

export type Preview =
  | { status: 'idle' | 'loading' | 'error' }
  | { status: 'ready'; audience: Audience }

export function useAudiencePreview() {
  const state = shallowRef<Preview>({ status: 'idle' })
  const requests = useLatestRequest(6_000)

  function reset() {
    requests.cancel()
    state.value = { status: 'idle' }
  }

  async function load(segment: Segment) {
    const request = requests.start(() => { state.value = { status: 'error' } })
    state.value = { status: 'loading' }
    try {
      const response = await fetch('/api/segments/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(segment),
        signal: request.signal,
      })
      if (!response.ok) throw new Error('Preview unavailable')
      const audience: unknown = await response.json()
      if (!isAudience(audience)) throw new Error('Invalid preview')
      if (request.current()) state.value = { status: 'ready', audience }
    } catch {
      if (request.current()) state.value = { status: 'error' }
    } finally {
      request.finish()
    }
  }

  return { state, reset, load }
}
