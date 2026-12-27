import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import App from '../App.vue'
import CampaignDashboard from './CampaignDashboard.vue'

enableAutoUnmount(afterEach)
beforeEach(() => { vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }) })
afterEach(() => {
  history.replaceState(null, '', '/')
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const id = 'bbbbbbbb-f055-46ab-8900-000000000012'
const empty = {
  planned: 0, pending: 0, processing: 0, retry_pending: 0, accepted: 0, failed: 0, skipped_opted_out: 0,
  unknown: 0, attempt_count: 0, provider_requests: 0, provider_acceptances: 0,
}
const first = { ...empty, planned: 2, pending: 1, retry_pending: 1, attempt_count: 1 }
const last = { ...empty, planned: 2, unknown: 1, skipped_opted_out: 1, attempt_count: 4, provider_requests: 3, provider_acceptances: 1 }
const data = {
  campaign_id: id, approved_at: '2026-12-26T12:16:00Z', matched_users: 2, summary: 'City is "İzmir"',
  copy: { sms: 'Selam', email_subject: 'Konu', email_body: 'Merhaba' },
  sms: first, email: empty, total: first, terminal: 0,
}
const final = { ...data, sms: last, total: last, terminal: 2 }

function mock() {
  const progress = vi.fn((_signal: AbortSignal) => Promise.resolve(Response.json(data)))
  const services = vi.fn(() => Promise.resolve(Response.json({ worker: false, provider: true, redis: true })))
  vi.stubGlobal('fetch', vi.fn((url: string, options: RequestInit) => {
    if (url === '/api/delivery/health') return services()
    if (url === '/api/campaigns/' + id + '/progress') return progress(options.signal!)
    throw new Error('Unexpected request')
  }))
  return { progress, services }
}

async function tick(ms: number) {
  await vi.advanceTimersByTimeAsync(ms)
  await flushPromises()
}

it('restores a campaign from its URL, counts terminal jobs once and stops both loops', async () => {
  const { progress, services } = mock()
  history.replaceState(null, '', '/?campaign=' + id)
  const view = mount(App, { global: { stubs: { ApiHealth: true, ThemeToggle: true } } })
  await flushPromises()
  expect(view.text()).toContain('Worker unavailable')
  expect(view.text()).toContain('Mock provider online')
  expect(view.text()).toContain('Merhaba')
  expect(view.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('0')
  await tick(999)
  expect(progress).toHaveBeenCalledOnce()
  progress.mockResolvedValueOnce(Response.json(final))
  await tick(1)
  expect(view.text()).toContain('100%')
  expect(view.text()).toContain('Review needed')
  expect(view.text()).toContain('Provider acceptances differ')
  expect(view.text()).toContain('without a confirmed outcome')
  await tick(20000)
  expect(progress).toHaveBeenCalledTimes(2)
  expect(services).toHaveBeenCalledOnce()
  await view.get('main button').trigger('click')
  expect(services).toHaveBeenCalledTimes(2)
})

it('keeps the last snapshot on malformed or unavailable responses and backs off', async () => {
  const { progress, services } = mock()
  const view = mount(CampaignDashboard, { props: { id } })
  await flushPromises()
  progress.mockResolvedValueOnce(Response.json({ ...data, terminal: 2 }))
    .mockResolvedValueOnce(new Response('SQL error', { status: 503 }))
    .mockResolvedValueOnce(Response.json({ ...final, campaign_id: 'another' }))
  await tick(1000)
  expect(view.text()).toContain('Showing the last snapshot')
  await tick(1999)
  expect(progress).toHaveBeenCalledTimes(2)
  await tick(1)
  expect(view.text()).not.toContain('SQL error')
  await tick(4000)
  expect(services).toHaveBeenCalledTimes(2)
  expect(view.text()).toContain('Last snapshot')
  expect(view.text()).not.toContain('100%')
  await tick(8000)
  expect(view.text()).not.toContain('Last snapshot')
})

it('prevents overlaps, expires a hung request and ignores late results after refresh or unmount', async () => {
  const { progress } = mock()
  let resolve!: (response: Response) => void
  progress.mockImplementationOnce(() => new Promise<Response>(done => { resolve = done }))
  const view = mount(CampaignDashboard, { props: { id } })
  await tick(3999)
  expect(progress).toHaveBeenCalledOnce()
  await tick(1)
  expect(progress.mock.calls[0][0].aborted).toBe(true)
  await view.get('button').trigger('click')
  await flushPromises()
  resolve(Response.json(final))
  await flushPromises()
  expect(view.text()).not.toContain('100%')
  progress.mockImplementationOnce(() => new Promise<Response>(() => {}))
  await tick(1000)
  view.unmount()
  expect(progress.mock.calls[2][0].aborted).toBe(true)
  await tick(20000)
  expect(progress).toHaveBeenCalledTimes(3)
})

it('rejects invalid URLs before fetching and stops on missing campaigns', async () => {
  const { progress, services } = mock()
  const invalid = mount(CampaignDashboard, { props: { id: '../bad' } })
  expect(invalid.text()).toContain('Campaign not found')
  expect(fetch).not.toHaveBeenCalled()
  progress.mockResolvedValueOnce(new Response(null, { status: 404 }))
  const view = mount(CampaignDashboard, { props: { id } })
  await flushPromises()
  await tick(10000)
  expect(view.text()).toContain('Campaign not found')
  expect(progress).toHaveBeenCalledOnce()
  expect(services).toHaveBeenCalledOnce()
})

it('uses the server delay after reload, caps polls at 30 seconds and resumes active polling', async () => {
  const { progress } = mock()
  const pending = { ...empty, planned: 2, pending: 2 }
  const scheduled = { ...data, sms: pending, total: pending, scheduled_at: '2030-01-01T11:00:00Z' }
  progress.mockResolvedValueOnce(Response.json({ ...scheduled, starts_in_ms: 32500 }))
    .mockResolvedValueOnce(Response.json({ ...scheduled, starts_in_ms: 2500 }))
    .mockResolvedValueOnce(Response.json(scheduled))
    .mockResolvedValueOnce(Response.json({ ...final, scheduled_at: scheduled.scheduled_at }))
  history.replaceState(null, '', '/?campaign=' + id)
  const view = mount(App, { global: { stubs: { ApiHealth: true, ThemeToggle: true } } })
  await flushPromises()
  expect(view.text()).toContain('2030-01-01 11:00:00 UTC')
  await tick(29999)
  expect(progress).toHaveBeenCalledOnce()
  await tick(2500)
  expect(progress).toHaveBeenCalledTimes(2)
  expect(view.get('span[role="status"]').text()).toBe('Scheduled')
  await tick(1)
  expect(view.text()).toContain('In progress')
  await tick(1000)
  expect(view.text()).toContain('100%')
})

it.each([{ starts_in_ms: 5000 }, { scheduled_at: 'bad' }, { scheduled_at: '2030-01-01T11:00:00Z', starts_in_ms: -1 }])(
  'rejects invalid schedule metadata %o', async fields => {
    const { progress } = mock()
    progress.mockResolvedValueOnce(Response.json({ ...data, ...fields }))
    const view = mount(CampaignDashboard, { props: { id } })
    await flushPromises()
    expect(view.text()).toContain('Retrying automatically')
  },
)
