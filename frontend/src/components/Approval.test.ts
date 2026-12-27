import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import { reportFor } from '../test/report'
import CampaignComposer from './CampaignComposer.vue'

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const draft = { segment: { city: 'İzmir' }, sms: 'Merhaba', email_subject: 'Selam', email_body: 'Günaydın' }
const counts = { matched_users: 3, sms_reachable: 1, email_reachable: 3, total_planned_messages: 4 }
const audience = { ...counts, summary: 'City is "İzmir"', as_of: '2026-12-26T12:15:37Z', audience_revision: 'a'.repeat(64) }
const receipt = { ...counts, campaign_id: 'bbbbbbbb-f055-46ab-8900-000000000012', approved_at: '2026-12-26T12:16:00Z' }

async function setup() {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] })
  Object.defineProperty(HTMLDialogElement.prototype, 'showModal', {
    value(this: HTMLDialogElement) { this.open = true }, configurable: true,
  })
  const approve = vi.fn((_init: RequestInit) => Promise.resolve(Response.json(receipt, { status: 201 })))
  const preview = vi.fn(() => Promise.resolve(Response.json(audience)))
  const generate = vi.fn(() => Promise.resolve(new Response(
    'event: start\ndata: {"provider":"mock"}\n\nevent: complete\ndata: ' + JSON.stringify(draft) + '\n\n',
    { headers: { 'Content-Type': 'text/event-stream' } },
  )))
  vi.stubGlobal('fetch', (url: string, init: RequestInit) => {
    if (url === '/api/drafts/generate') return generate()
    if (url === '/api/segments/preview') return preview()
    if (url === '/api/content/validate') return Promise.resolve(Response.json(reportFor(JSON.parse(init.body as string), 1, 3)))
    if (url === '/api/campaigns/approve') return approve(init)
    throw new Error('Unexpected endpoint')
  })
  const view = mount(CampaignComposer)
  await view.get('#brief').setValue('İzmir için hatırlatma gönder.')
  await view.get('form').trigger('submit')
  await flushPromises()
  const review = () => view.get('[aria-describedby="approval-help"]').trigger('click')
  const confirm = async () => {
    await view.get('dialog').get('button:last-child').trigger('click')
    await flushPromises()
  }
  const button = (name: string) => view.findAll('button').find(b => b.text() === name)!
  const init = (n: number) => approve.mock.calls[n][0]
  const key = (n: number) => new Headers(init(n).headers).get('Idempotency-Key')
  return { view, approve, preview, generate, review, confirm, button, init, key }
}

it('blocks approval with guidance when the origin cannot generate an idempotency key', async () => {
  vi.stubGlobal('crypto', {})
  const { view, approve, review } = await setup()
  expect(view.text()).toContain('Approval requires a modern browser on localhost, 127.0.0.1 or HTTPS.')
  expect(view.get('[aria-describedby="approval-help"]').attributes('disabled')).toBeDefined()
  await review()
  expect(view.find('dialog').exists()).toBe(false)
  expect(approve).not.toHaveBeenCalled()
})

it('reviews the latest edited copy and sends only the confirmed draft and revision', async () => {
  const { view, approve, review, confirm, init, key } = await setup()
  await view.get('#sms').setValue('Merhaba {{first_name}} 👋')
  expect(view.get('[aria-describedby="approval-help"]').attributes('disabled')).toBeDefined()
  await vi.advanceTimersByTimeAsync(400)
  await flushPromises()
  await review()
  const dialog = view.get('dialog')
  expect(dialog.text()).toContain('Merhaba {{first_name}} 👋')
  expect(dialog.text()).toContain(audience.summary)
  await dialog.get('button:first-child').trigger('click')
  expect(approve).not.toHaveBeenCalled()
  await review()
  await confirm()
  expect(approve).toHaveBeenCalledOnce()
  expect(init(0).method).toBe('POST')
  expect(key(0)).toMatch(/^[a-f0-9-]{36}$/)
  expect(JSON.parse(init(0).body as string)).toEqual({ ...draft, sms: 'Merhaba {{first_name}} 👋', audience_revision: audience.audience_revision })
  expect(view.get('h1').text()).toBe('Campaign approved')
  expect(view.emitted('approved')).toEqual([[receipt.campaign_id]])
  expect(view.text()).not.toContain('New campaign')
  expect(view.text()).toContain(receipt.campaign_id)
  expect(view.find('textarea').exists()).toBe(false)
})

it('requires manual refresh and a new confirmation after an audience change', async () => {
  const { view, approve, preview, generate, review, confirm, button, key, init } = await setup()
  approve.mockResolvedValueOnce(Response.json({ error: 'audience_changed' }, { status: 409 }))
  await review()
  await confirm()
  expect(view.text()).toContain('The audience changed')
  expect(view.find('[aria-describedby="approval-help"]').exists()).toBe(false)
  preview.mockResolvedValueOnce(Response.json({ ...audience, audience_revision: 'b'.repeat(64) }))
  await button('Refresh audience').trigger('click')
  await flushPromises()
  expect(approve).toHaveBeenCalledOnce()
  expect(generate).toHaveBeenCalledOnce()
  await review()
  await confirm()
  expect(key(1)).not.toBe(key(0))
  expect(JSON.parse(init(1).body as string).audience_revision).toBe('b'.repeat(64))
  expect(view.text()).toContain(receipt.campaign_id)
})

it.each(['timeout', 'disconnect', '503', 'malformed'])('retains one intent on %s and recovers the receipt on retry', async fault => {
  const { view, approve, review, confirm, button, init, key } = await setup()
  let late!: (response: Response) => void
  if (fault === 'timeout') approve.mockReturnValueOnce(new Promise(done => { late = done }))
  if (fault === 'disconnect') approve.mockRejectedValueOnce(new Error('network error'))
  if (fault === '503') approve.mockResolvedValueOnce(Response.json({}, { status: 503 }))
  if (fault === 'malformed') approve.mockResolvedValueOnce(Response.json({ ...receipt, matched_users: 999 }))
  approve.mockResolvedValueOnce(Response.json(receipt))
  await review()
  await confirm()
  if (fault === 'timeout') {
    expect(view.get('fieldset').attributes('disabled')).toBeDefined()
    expect(view.text()).toContain('Saving approval')
    await vi.advanceTimersByTimeAsync(12000)
    expect(init(0).signal?.aborted).toBe(true)
  }
  expect(view.get('fieldset').attributes('disabled')).toBeDefined()
  expect(approve).toHaveBeenCalledOnce()
  await button('Retry approval').trigger('click')
  await flushPromises()
  expect(key(1)).toBe(key(0))
  expect(init(1).body).toBe(init(0).body)
  if (fault === 'timeout') {
    late(Response.json({ error: 'audience_changed' }, { status: 409 }))
    await flushPromises()
  }
  expect(view.text()).toContain(receipt.campaign_id)
})

it.each([
  [409, 'idempotency_conflict', 'another request'],
  [422, 'invalid_content', 'Approval was rejected'],
] as const)('never creates a second campaign automatically on %s', async (status, error, expected) => {
  const { view, approve, review, confirm } = await setup()
  approve.mockResolvedValueOnce(Response.json({ error }, { status }))
  await review()
  await confirm()
  expect(view.text()).toContain(expected)
  expect(approve).toHaveBeenCalledOnce()
  expect(view.text()).not.toContain('Campaign approved')
})

it('blocks incomplete, past and expired times and allows switching back to send now', async () => {
  const { view, review, confirm, approve, button, init } = await setup()
  vi.setSystemTime(new Date('2030-01-02T13:00:00'))
  await review()
  await view.get('input[value="later"]').setValue()
  const disabled = () => button('Confirm approval').attributes('disabled') !== undefined
  expect(disabled()).toBe(true)
  await view.get('#scheduled-at').setValue('2030-01-02T12:59')
  expect(disabled()).toBe(true)
  await view.get('#scheduled-at').setValue('2030-01-02T13:00:01')
  expect(disabled()).toBe(false)
  await vi.advanceTimersByTimeAsync(1000)
  expect(disabled()).toBe(true)
  await confirm()
  expect(approve).not.toHaveBeenCalled()
  await view.get('input[value="now"]').setValue()
  await confirm()
  expect(JSON.parse(init(0).body as string)).not.toHaveProperty('scheduled_at')
})

it('preserves the UTC schedule on uncertain retry even past the due time', async () => {
  const { view, review, confirm, approve, init, key, button } = await setup()
  const local = '2030-05-11T13:04:05'
  const scheduled_at = new Date(local).toISOString()
  vi.setSystemTime(new Date('2030-05-11T12:00'))
  approve.mockResolvedValueOnce(Response.json(receipt, { status: 201 }))
    .mockResolvedValueOnce(Response.json({ ...receipt, scheduled_at: scheduled_at.replace('.000Z', 'Z') }))
  await review()
  await view.get('input[value="later"]').setValue()
  await view.get('#scheduled-at').setValue(local)
  expect(view.get('#schedule-help').text()).toContain(scheduled_at.slice(0, 19).replace('T', ' ') + ' UTC')
  await confirm()
  expect(JSON.parse(init(0).body as string).scheduled_at).toBe(scheduled_at)
  vi.setSystemTime(new Date('2030-05-12T12:00'))
  await button('Retry approval').trigger('click')
  await flushPromises()
  expect(key(1)).toBe(key(0))
  expect(init(1).body).toBe(init(0).body)
  expect(view.get('h1').text()).toBe('Campaign approved')
})

it('requires another explicit choice after the server rejects an elapsed schedule', async () => {
  const { view, review, confirm, approve, key, button } = await setup()
  vi.setSystemTime(new Date('2030-05-11T12:00'))
  approve.mockResolvedValueOnce(Response.json({ error: 'invalid_schedule' }, { status: 422 }))
  await review()
  await view.get('input[value="later"]').setValue()
  await view.get('#scheduled-at').setValue('2030-05-11T13:00')
  await confirm()
  expect(view.get('dialog').text()).toContain('Choose a new future time')
  expect(button('Confirm approval').attributes('disabled')).toBeDefined()
  expect(approve).toHaveBeenCalledOnce()
  await view.get('input[value="now"]').setValue()
  await confirm()
  expect(key(1)).not.toBe(key(0))
})
