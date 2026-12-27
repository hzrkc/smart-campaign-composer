import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import ApiHealth from './ApiHealth.vue'

const ready = { status: 'ok', checks: { postgres: true, redis: true } }

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

it('shows the API result and allows recovery after a network error', async () => {
  const request = vi.fn()
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce(Response.json(ready))
  vi.stubGlobal('fetch', request)
  const view = mount(ApiHealth)
  const dot = () => view.get('span:first-child').classes()
  expect(dot()).toContain('bg-amber-500')
  expect(view.text()).toContain('API checking')
  await flushPromises()
  expect(view.text()).toContain('API unavailable')
  expect(dot()).toContain('bg-rose-500')
  await view.get('button').trigger('click')
  await flushPromises()
  expect(request).toHaveBeenCalledWith('/api/health', expect.objectContaining({ signal: expect.anything() }))
  expect(view.text()).toContain('API online')
  expect(dot()).toContain('bg-emerald-500')
  view.unmount()
})

it.each([
  Response.json(ready, { status: 503 }),
  Response.json({ status: 'ok' }),
  Response.json({ status: 'down' }),
  new Response('<html>Unexpected fallback</html>'),
])('rejects an unhealthy or malformed response %#', async (response) => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response))
  const view = mount(ApiHealth)
  await flushPromises()
  expect(view.text()).toContain('API unavailable')
  view.unmount()
})

it.each([
  [true, false, 'Redis'],
  [false, true, 'PostgreSQL'],
  [false, false, 'PostgreSQL, Redis'],
] as const)('reports failed checks and clears them on recovery (%s, %s)', async (postgres, redis, label) => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  const request = vi.fn()
    .mockResolvedValueOnce(Response.json(ready))
    .mockResolvedValueOnce(Response.json({ status: 'unavailable', checks: { postgres, redis } }, { status: 503 }))
    .mockResolvedValueOnce(Response.json(ready))
  vi.stubGlobal('fetch', request)
  const view = mount(ApiHealth)
  await flushPromises()
  expect(view.text()).toContain('API online')
  await vi.advanceTimersByTimeAsync(10_000)
  await flushPromises()
  expect(view.text()).toContain('API unavailable')
  expect(view.text()).toContain(label)
  await view.get('button').trigger('click')
  await flushPromises()
  expect(view.text()).toBe('API online')
  view.unmount()
  await vi.advanceTimersByTimeAsync(10_000)
  expect(request).toHaveBeenCalledTimes(3)
})
