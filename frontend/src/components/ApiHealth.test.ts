import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import ApiHealth from './ApiHealth.vue'

afterEach(() => vi.unstubAllGlobals())

it('shows the API result and allows recovery after a network error', async () => {
  const request = vi.fn()
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce(Response.json({ status: 'ok' }))
  vi.stubGlobal('fetch', request)
  const view = mount(ApiHealth)
  expect(view.text()).toContain('API checking')
  await flushPromises()
  expect(view.text()).toContain('API unavailable')
  await view.get('button').trigger('click')
  await flushPromises()
  expect(request).toHaveBeenCalledWith('/api/health', expect.objectContaining({ signal: expect.anything() }))
  expect(view.text()).toContain('API online')
  view.unmount()
})

it.each([
  Response.json({ status: 'ok' }, { status: 503 }),
  Response.json({ status: 'down' }),
  new Response('<html>Unexpected fallback</html>'),
])('rejects an unhealthy or malformed response %#', async (response) => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response))
  const view = mount(ApiHealth)
  await flushPromises()
  expect(view.text()).toContain('API unavailable')
  view.unmount()
})
