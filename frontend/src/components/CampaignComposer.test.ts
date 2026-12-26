import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import CampaignComposer from './CampaignComposer.vue'
import { reportFor } from '../test/report'

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const start = 'event: start\ndata: {"provider":"mock"}\n\n'
const event = (name: string, payload: unknown) => 'event: ' + name + '\ndata: ' + JSON.stringify(payload) + '\n\n'
const headers = { 'Content-Type': 'text/event-stream; charset=utf-8' }
const sse = (text: string) => new Response(start + text, { headers })
const complete = (city = 'İstanbul') => event('complete', {
  segment: { city }, sms: 'Selam', email_subject: 'Merhaba', email_body: 'Günaydın',
})
const audience = {
  summary: 'City is "İstanbul"', audience_revision: 'a'.repeat(64), as_of: '2026-12-26T12:15:37.123456Z',
  matched_users: 99, sms_reachable: 68, email_reachable: 72, total_planned_messages: 140,
}
function setup() {
  const fetch = vi.fn()
  // Route validation independently so these tests can control generation and preview order.
  vi.stubGlobal('fetch', (path: string, init: RequestInit) => path === '/api/content/validate'
    ? Promise.resolve(Response.json(reportFor(JSON.parse(init.body as string))))
    : fetch(path, init))
  const view = mount(CampaignComposer)
  const input = view.get('textarea')
  async function submit(brief = 'İstanbul') {
    await input.setValue(brief)
    await view.get('form').trigger('submit')
    await flushPromises()
  }
  const signal = (index: number): AbortSignal => fetch.mock.calls[index][1].signal
  return { fetch, view, input, submit, signal }
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(done => { resolve = done })
  return { promise, resolve }
}

it('uses the complete segment, shows all four server values and refreshes only the preview', async () => {
  const { fetch, view, submit, input } = setup()
  fetch.mockResolvedValueOnce(sse(complete())).mockResolvedValueOnce(Response.json(audience))
  await submit()
  expect(fetch).toHaveBeenNthCalledWith(1, '/api/drafts/generate', expect.objectContaining({
    method: 'POST', body: JSON.stringify({ brief: 'İstanbul' }),
  }))
  expect(fetch).toHaveBeenNthCalledWith(2, '/api/segments/preview', expect.objectContaining({
    method: 'POST', body: JSON.stringify({ city: 'İstanbul' }),
  }))
  expect(view.text()).toContain('Mock')
  expect(view.text()).toContain(audience.summary)
  expect(view.get('time').attributes('datetime')).toBe(audience.as_of)
  expect(view.findAll('dd').map(d => d.text())).toEqual(['99', '68', '72', '140'])
  fetch.mockResolvedValueOnce(Response.json({ ...audience, matched_users: 100 }))
  await view.get('section button').trigger('click')
  await flushPromises()
  expect(fetch.mock.calls.map(([path]) => path)).toEqual(['/api/drafts/generate', '/api/segments/preview', '/api/segments/preview'])
  expect(view.get('dd').text()).toBe('100')
  await input.setValue('Ankara')
  expect(view.find('dl').exists()).toBe(false)
  expect(view.text()).not.toContain('Mock')
})

it('keeps deltas provisional and cancels an open reader on edit', async () => {
  const { fetch, view, input, signal, submit } = setup()
  const cancel = vi.fn()
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      const text = start.replace('mock', 'claude') + event('delta', { text: '{"segment":{"city":"Ankara"}}' })
      controller.enqueue(new TextEncoder().encode(text))
    },
    cancel,
  })
  fetch.mockResolvedValueOnce(new Response(body, { headers }))
  await submit()
  expect(view.get('form').text()).toContain('Claude')
  expect(view.text()).toContain('Generating your campaign')
  expect(view.text()).not.toContain('Ankara')
  await input.setValue('İzmir')
  expect(signal(0).aborted).toBe(true)
  expect(cancel).toHaveBeenCalledOnce()
  expect(view.get('form').text()).not.toContain('Claude')
  expect(view.find('[role="alert"]').exists()).toBe(false)
  expect(fetch).toHaveBeenCalledOnce()
})

it.each([
  ['unsupported_or_ambiguous_city', 'Use one city'],
  ['unsupported_or_ambiguous_brief', '1–365 days'],
])('explains %s without querying an audience', async (code, message) => {
  const { fetch, view, submit } = setup()
  fetch.mockResolvedValueOnce(sse(event('needs_clarification', { code })))
  await submit()
  expect(view.text()).toContain('Clarify your audience')
  expect(view.text()).toContain(message)
  expect(view.text()).not.toContain(code)
  expect(fetch).toHaveBeenCalledOnce()
})

it.each([
  [() => sse(''), 'interrupted'],
  [() => sse(event('delta', { text: 'half' })), 'interrupted'],
  [() => sse(event('error', { code: 'provider_rate_limited' })), 'busy'],
  [() => new Response('private', { status: 503 }), 'Could not generate'],
  [() => new Response('<html>private</html>'), 'Could not generate'],
])('leaves loading on stream or HTTP failure %#', async (respond, message) => {
  const { fetch, view, submit } = setup()
  fetch.mockResolvedValueOnce(respond())
  await submit()
  expect(view.get('[role="alert"]').text()).toContain(message)
  expect(view.text()).not.toContain('private')
  expect(view.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
  expect(fetch).toHaveBeenCalledOnce()
})

it.each([
  () => Response.json({ error: 'private' }, { status: 503 }),
  () => Response.json({ ...audience, total_planned_messages: 1 }),
  () => Response.json({ ...audience, sms_reachable: null }),
  () => Response.json({ ...audience, as_of: 'invalid' }),
  () => Response.json({ ...audience, as_of: '123' }),
  () => Response.json({ ...audience, audience_revision: null }),
  () => Response.json({ ...audience, audience_revision: 'private' }),
  () => Response.json({ ...audience, matched_users: 65 }),
])('keeps failed previews separate from empty results and retries without generation %#', async respond => {
  const { fetch, view, submit } = setup()
  fetch.mockResolvedValueOnce(sse(complete())).mockResolvedValueOnce(respond())
  await submit()
  expect(view.find('dl').exists()).toBe(false)
  expect(view.get('section button').text()).toBe('Retry')
  fetch.mockResolvedValueOnce(Response.json({ ...audience, matched_users: 0, sms_reachable: 0, email_reachable: 0, total_planned_messages: 0 }))
  await view.get('section button').trigger('click')
  await flushPromises()
  expect(fetch.mock.calls[2][0]).toBe('/api/segments/preview')
  expect(view.text()).toContain('No users match')
  expect(view.findAll('dd').map(d => d.text())).toEqual(['0', '0', '0', '0'])
})

it('distinguishes matches without reachable channels from an empty audience', async () => {
  const { fetch, view, submit } = setup()
  fetch.mockResolvedValueOnce(sse(complete())).mockResolvedValueOnce(Response.json({
    ...audience, sms_reachable: 0, email_reachable: 0, total_planned_messages: 0,
  }))
  await submit()
  expect(view.findAll('dd').map(d => d.text())).toEqual(['99', '0', '0', '0'])
  expect(view.text()).toContain('cannot be reached')
  expect(view.text()).not.toContain('No users match')
})

it('ignores an old generation that resolves after the new one despite abort', async () => {
  const { fetch, submit, signal, view } = setup()
  const old = deferred<Response>()
  fetch.mockReturnValueOnce(old.promise).mockResolvedValueOnce(sse(complete())).mockResolvedValueOnce(Response.json(audience))
  await submit('Ankara')
  await submit('İstanbul')
  expect(signal(0).aborted).toBe(true)
  old.resolve(sse(complete('Ankara')))
  await flushPromises()
  expect(view.text()).toContain(audience.summary)
  expect(fetch).toHaveBeenCalledTimes(3)
})

it('invalidates a pending preview as soon as another generation starts for the same brief', async () => {
  const { fetch, view, submit, signal } = setup()
  const old = deferred<Response>()
  fetch.mockResolvedValueOnce(sse(complete())).mockReturnValueOnce(old.promise)
    .mockResolvedValueOnce(sse(complete())).mockResolvedValueOnce(Response.json(audience))
  await submit()
  expect(view.text()).toContain('Calculating')
  await view.get('form').trigger('submit')
  await flushPromises()
  expect(signal(1).aborted).toBe(true)
  old.resolve(Response.json({ ...audience, matched_users: 900 }))
  await flushPromises()
  expect(view.get('dd').text()).toBe('99')
})

it('invalidates a pending preview when the brief changes', async () => {
  const { fetch, view, submit, signal, input } = setup()
  const old = deferred<Response>()
  fetch.mockResolvedValueOnce(sse(complete())).mockReturnValueOnce(old.promise)
  await submit()
  await input.setValue('changed')
  expect(signal(1).aborted).toBe(true)
  old.resolve(Response.json(audience))
  await flushPromises()
  expect(view.find('dl').exists()).toBe(false)
})

it.each(['generation', 'preview'])('aborts pending %s on unmount', async stage => {
  const { fetch, submit, view, signal } = setup()
  if (stage === 'preview') fetch.mockResolvedValueOnce(sse(complete()))
  fetch.mockReturnValueOnce(new Promise(() => {}))
  await submit()
  view.unmount()
  expect(signal(stage === 'preview' ? 1 : 0).aborted).toBe(true)
})

it.each(['generation', 'preview'])('times out a stalled %s and ignores its late response', async stage => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  const { fetch, view, submit, signal } = setup()
  const stalled = deferred<Response>()
  if (stage === 'preview') fetch.mockResolvedValueOnce(sse(complete()))
  fetch.mockReturnValueOnce(stalled.promise)
  await submit()
  await vi.advanceTimersByTimeAsync(stage === 'preview' ? 6000 : 65000)
  expect(signal(stage === 'preview' ? 1 : 0).aborted).toBe(true)
  stalled.resolve(stage === 'preview' ? Response.json(audience) : sse(complete()))
  await flushPromises()
  expect(view.find('[role="alert"]').exists()).toBe(true)
  expect(view.find('dl').exists()).toBe(false)
})
