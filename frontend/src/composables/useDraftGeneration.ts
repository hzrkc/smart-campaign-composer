import { ref, shallowRef } from 'vue'
import type { Copy, Draft, Provider } from '../types/campaign'
import { createPartialDraft } from '../utils/partialDraft'
import { InterruptedStream, readDraftStream } from './draftStream'
import { useLatestRequest } from './useLatestRequest'

type Generation =
  | { status: 'idle' | 'loading' }
  | { status: 'complete'; draft: Draft }
  | { status: 'needs_clarification' | 'error'; message: string }

function clarification(code: string) {
  if (code === 'unsupported_or_ambiguous_city') {
    return 'Use one city from the audience, such as İstanbul, Ankara or İzmir. Check the spelling and leave out districts or regions.'
  }
  if (code === 'unsupported_or_ambiguous_brief') {
    return 'Specify one city, or people who viewed a product, added to cart or purchased in the last 1–365 days. You can also exclude an action. All conditions must apply. Age and event order are unsupported.'
  }
  return 'Please clarify the city or recent shopping activity in your brief.'
}

function failure(code: string) {
  switch (code) {
    case 'provider_rate_limited': return 'The provider is busy. Please try again in a moment.'
    case 'generation_timeout': return 'Generation timed out. Please try again.'
    case 'invalid_content': return 'The generated messages failed validation. Try a shorter or more specific brief.'
    case 'stream_interrupted': return 'Generation was interrupted. Please try again.'
    case 'audience_unavailable': return 'Audience data is unavailable. Please try again.'
    default: return 'Could not generate a campaign. Check your connection and try again.'
  }
}

export function useDraftGeneration() {
  const state = shallowRef<Generation>({ status: 'idle' })
  const provider = ref<Provider>()
  const partial = shallowRef<Partial<Copy>>({})
  const requests = useLatestRequest(65_000)

  function reset() {
    requests.cancel()
    partial.value = {}
    provider.value = undefined
    state.value = { status: 'idle' }
  }

  async function generate(brief: string) {
    const parse = createPartialDraft()
    partial.value = {}
    const request = requests.start(() => {
      partial.value = {}
      state.value = { status: 'error', message: failure('generation_timeout') }
    })
    provider.value = undefined
    state.value = { status: 'loading' }
    try {
      const response = await fetch('/api/drafts/generate', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
        body: JSON.stringify({ brief }),
        signal: request.signal,
      })
      if (!request.current()) return
      if (!response.ok || !response.body || response.headers.get('content-type')?.split(';')[0].trim() !== 'text/event-stream') {
        throw new Error('Invalid generation response')
      }
      const result = await readDraftStream(response.body, request.signal, value => {
        if (request.current()) provider.value = value
      }, text => {
        if (request.current()) partial.value = parse(text)
      })
      if (!request.current()) return
      if (result.status === 'complete') {
        state.value = result
      } else {
        state.value = {
          status: result.status,
          message: result.status === 'needs_clarification' ? clarification(result.code) : failure(result.code),
        }
      }
    } catch (error) {
      if (request.current()) {
        state.value = { status: 'error', message: failure(error instanceof InterruptedStream ? 'stream_interrupted' : '') }
      }
    } finally {
      if (request.current()) partial.value = {}
      request.finish()
    }
  }

  return { state, provider, partial, generate, reset }
}
