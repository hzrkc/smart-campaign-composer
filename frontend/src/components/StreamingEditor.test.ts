import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import { reportFor } from '../test/report'
import CampaignComposer from './CampaignComposer.vue'

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const draft = {
  segment: { city: 'Ankara' }, sms: 'Merhaba {{first_name}}', email_subject: 'Selam', email_body: 'Günaydın',
}
const audience = {
  summary: 'City is "Ankara"', audience_revision: 'a'.repeat(64), as_of: '2026-12-26T12:15:37Z',
  matched_users: 99, sms_reachable: 68, email_reachable: 72, total_planned_messages: 140,
}
const frame = (name: string, payload: unknown) => 'event: ' + name + '\ndata: ' + JSON.stringify(payload) + '\n\n'
const start = frame('start', { provider: 'mock' })
const headers = { 'Content-Type': 'text/event-stream' }
const stream = (event: string, data: unknown) => new Response(start + frame(event, data), { headers })
const tick = async (ms = 400) => {
  await vi.advanceTimersByTimeAsync(ms)
  await flushPromises()
}

function setup() {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  // jsdom does not implement native dialog focus management.
  Object.defineProperty(HTMLDialogElement.prototype, 'showModal', {
    value(this: HTMLDialogElement) { this.open = true }, configurable: true,
  })
  const generate = vi.fn(() => Promise.resolve(stream('complete', draft)))
  const preview = vi.fn(() => Promise.resolve(Response.json(audience)))
  const validate = vi.fn((init: RequestInit) => Promise.resolve(Response.json(reportFor(JSON.parse(init.body as string)))))
  vi.stubGlobal('fetch', (path: string, init: RequestInit) => {
    if (path === '/api/drafts/generate') return generate()
    if (path === '/api/segments/preview') return preview()
    if (path === '/api/content/validate') return validate(init)
    throw new Error('Unexpected endpoint')
  })
  const view = mount(CampaignComposer)
  const field = (name: string) => view.get<HTMLTextAreaElement>('#' + name)
  const submit = async () => {
    if (!field('brief').element.value) await field('brief').setValue('Ankara için hatırlatma gönder.')
    await view.get('form').trigger('submit')
    await flushPromises()
  }
  const confirm = async () => {
    await view.get('dialog').get('button:last-child').trigger('click')
    await flushPromises()
  }
  return { view, generate, preview, validate, field, submit, confirm }
}

it('displays only provisional copy until complete replaces it and starts both checks', async () => {
  const { view, generate, field, submit, preview, validate } = setup()
  let controller!: ReadableStreamDefaultController<Uint8Array>
  const body = new ReadableStream<Uint8Array>({ start(c) { controller = c } })
  const send = (chunk: string) => controller.enqueue(new TextEncoder().encode(chunk))
  generate.mockResolvedValueOnce(new Response(body, { headers }))
  send(start + frame('delta', { text: '{"segment":{"city":"Secret"},"sms":"Geçi' }))
  await submit()
  expect(field('sms').element.readOnly).toBe(true)
  expect(field('sms').element.value).toBe('Geçi')
  expect(view.text()).not.toContain('Secret')
  expect(view.text()).toContain('Approval locked')
  send(frame('delta', { text: 'ci","email_body":"<b>Test</b>"' }))
  await flushPromises()
  expect(field('sms').element.value).toBe('Geçici')
  expect(field('email_body').element.value).toBe('<b>Test</b>')
  expect(view.find('b').exists()).toBe(false)
  expect(preview).not.toHaveBeenCalled()
  expect(validate).not.toHaveBeenCalled()
  send(frame('complete', draft))
  await flushPromises()
  expect(field('sms').element.readOnly).toBe(false)
  expect(field('sms').element.value).toBe(draft.sms)
  expect(preview).toHaveBeenCalledOnce()
  expect(validate).toHaveBeenCalledOnce()
  expect(JSON.parse(validate.mock.calls[0][0].body as string)).toEqual(draft)
  expect(view.text()).toContain('Ready for approval')
  expect(view.get('[aria-describedby="approval-help"]').attributes('disabled')).toBeUndefined()
})

it.each([['sms', 160], ['email_subject', 80]] as const)('counts %s locally and coalesces edits', async (name, limit) => {
  const { view, field, validate, submit } = setup()
  await submit()
  const exact = 'I\u0307' + '😀'.repeat(limit - 1)
  await field(name).setValue(exact)
  expect(view.text()).toContain(limit + ' / ' + limit)
  expect(view.text()).toContain('Approval locked')
  await tick(399)
  await field(name).setValue(exact + 'x')
  expect(field(name).attributes('aria-invalid')).toBe('true')
  expect(field(name).element.value).toBe(exact + 'x')
  await field(name).setValue(exact)
  await tick(399)
  expect(validate).toHaveBeenCalledOnce()
  await tick(1)
  expect(validate).toHaveBeenCalledTimes(2)
  expect(view.text()).toContain('Ready for approval')
  await field('email_body').setValue('  ')
  expect(view.text()).toContain('This field is required')
  expect(view.text()).not.toContain('Ready for approval')
})

it('uses the current Go report when browser and server counts straddle the limit', async () => {
  const { view, field, validate, submit } = setup()
  await submit()
  const sms = '😀'.repeat(161)
  const report = reportFor({ ...draft, sms })
  // Simulate different Unicode versions without depending on the test runtime.
  Object.assign(report.sms.message, { template_length: 160, max_rendered_length: 160 })
  validate.mockResolvedValueOnce(Response.json(report))
  await field('sms').setValue(sms)
  expect(view.text()).toContain('161 / 160')
  expect(view.text()).toContain('Approval locked')
  await tick()
  expect(view.text()).toContain('160 / 160')
  expect(field('sms').attributes('aria-invalid')).toBe('false')
  expect(view.text()).toContain('Ready for approval')
  await field('sms').setValue(sms + 'a')
  expect(view.text()).toContain('162 / 160')
  expect(view.text()).toContain('Approval locked')
})

it('honors a server length error even when the local subject fits', async () => {
  const { view, field, validate, submit } = setup()
  await submit()
  const subject = 'İ'.repeat(80)
  const report = reportFor({ ...draft, email_subject: subject })
  report.valid = false
  Object.assign(report.email.subject, { template_length: 81, template_error: 'too_long', max_rendered_length: 0 })
  validate.mockResolvedValueOnce(Response.json(report))
  await field('email_subject').setValue(subject)
  expect(view.text()).toContain('80 / 80')
  await tick()
  expect(view.text()).toContain('81 / 80')
  expect(field('email_subject').attributes('aria-invalid')).toBe('true')
  expect(view.text()).toContain('Approval locked')
  expect(view.text()).not.toContain('Retry validation')
})

it.each([-1, 1.5, Number.MAX_SAFE_INTEGER + 1, null, '5'])('rejects malformed template_length %j', async length => {
  const { view, submit, validate } = setup()
  const report = reportFor(draft)
  validate.mockResolvedValueOnce(Response.json({
    ...report, email: { ...report.email, body: { ...report.email.body, template_length: length } },
  }))
  await submit()
  expect(view.text()).toContain('Retry validation')
  expect(view.text()).toContain('Approval locked')
})

it('shows backend errors on the affected fields and blocks approval', async () => {
  const { view, field, validate, submit } = setup()
  await submit()
  const edit = { ...draft, email_subject: '{{coupon}}' }
  const report = reportFor(edit)
  report.valid = false
  Object.assign(report.email.subject, { template_error: 'invalid_placeholder', max_rendered_length: 0 })
  Object.assign(report.sms.message, { overflow_count: 12, max_rendered_length: 167 })
  report.email.body.invalid_count = 3
  validate.mockResolvedValueOnce(Response.json(report))
  await field('email_subject').setValue(edit.email_subject)
  await tick()
  expect(view.get('#sms-feedback').text()).toContain('12 recipient')
  expect(view.get('#sms-feedback').text()).toContain('167')
  expect(view.get('#email_subject-feedback').text()).toContain('Only {{first_name}}')
  expect(view.get('#email_body-feedback').text()).toContain('3 recipient')
  expect(view.text()).toContain('Approval locked')
})

it('ignores a late successful report after a newer edit failed validation', async () => {
  const { view, field, submit, validate } = setup()
  let resolve!: (response: Response) => void
  validate.mockReturnValueOnce(new Promise(done => { resolve = done }))
  await submit()
  await field('sms').setValue('{{coupon}}')
  expect(validate.mock.calls[0][0].signal?.aborted).toBe(true)
  validate.mockResolvedValueOnce(new Response(null, { status: 503 }))
  await tick()
  resolve(Response.json(reportFor(draft)))
  await flushPromises()
  expect(view.text()).toContain('Approval locked')
  expect(view.text()).toContain('Retry validation')
  await field('sms').setValue('Merhaba')
  await tick()
  expect(view.text()).toContain('Ready for approval')
})

it.each(['timeout', 'invalid response', 'unavailable'])('keeps edits on validation %s and retries', async failure => {
  const { view, field, submit, validate, generate } = setup()
  await submit()
  await field('email_body').setValue('Yeni')
  if (failure === 'timeout') validate.mockReturnValueOnce(new Promise(() => {}))
  else if (failure === 'unavailable') validate.mockResolvedValueOnce(new Response(null, { status: 503 }))
  else validate.mockResolvedValueOnce(Response.json({ valid: true }))
  await tick(6400)
  expect(view.text()).toContain('Approval locked')
  await view.get('article button').trigger('click')
  await flushPromises()
  expect(view.text()).toContain('Ready for approval')
  expect(field('email_body').element.value).toBe('Yeni')
  expect(generate).toHaveBeenCalledOnce()
})

it.each(['error', 'needs_clarification', 'complete'])('guards edits when regeneration returns %s', async terminal => {
  const { view, generate, field, submit, confirm, preview, validate } = setup()
  await submit()
  await field('sms').setValue('Koru')
  await submit()
  await view.get('dialog').get('button:first-child').trigger('click')
  expect(generate).toHaveBeenCalledOnce()
  expect(field('sms').element.value).toBe('Koru')
  await submit()
  const ok = terminal === 'complete'
  generate.mockResolvedValueOnce(stream(terminal, ok ? { ...draft, sms: 'Yeni' } : { code: 'unsupported_or_ambiguous_city' }))
  await confirm()
  await tick()
  expect(field('sms').element.value).toBe(ok ? 'Yeni' : 'Koru')
  expect(view.text().includes('previous draft has been restored')).toBe(!ok)
  expect(preview).toHaveBeenCalledTimes(2)
  expect(validate).toHaveBeenCalledTimes(2)
  expect(view.text()).toContain('Ready for approval')
})

it('confirms discarding edits and cancels pending checks before changing brief', async () => {
  const { view, field, submit, confirm, validate } = setup()
  await submit()
  await field('email_body').setValue('Yeni')
  expect(field('brief').element.readOnly).toBe(true)
  await view.get('form button[type="button"]').trigger('click')
  await confirm()
  await tick()
  expect(field('brief').element.readOnly).toBe(false)
  expect(view.find('#sms').exists()).toBe(false)
  expect(view.find('dl').exists()).toBe(false)
  expect(validate).toHaveBeenCalledOnce()
})

it.each(['zero', 'mismatch'])('locks approval on %s reach', async kind => {
  const { preview, view, submit } = setup()
  const count = kind === 'zero' ? 0 : 1
  preview.mockResolvedValueOnce(Response.json({
    ...audience, sms_reachable: count, email_reachable: 0, total_planned_messages: count,
  }))
  await submit()
  expect(view.text()).toContain('Approval locked')
  expect(view.text()).toContain(count ? 'reach changed' : 'No reachable recipients')
})

it('refuses a success flag with inconsistent rendered metrics', async () => {
  const { view, submit, validate } = setup()
  const report = reportFor(draft)
  report.sms.message.max_rendered_length = 0
  validate.mockResolvedValueOnce(Response.json(report))
  await submit()
  expect(view.text()).toContain('Retry validation')
  expect(view.text()).toContain('Approval locked')
})

it('enforces the byte limit on the complete serialized validation request', async () => {
  const { field, submit, validate, view } = setup()
  await submit()
  const fixed = new TextEncoder().encode(JSON.stringify({ ...draft, email_body: '' })).length
  const exact = 'İ' + 'a'.repeat(65536 - fixed - 2)
  await field('email_body').setValue(exact)
  await tick()
  expect(view.text()).toContain('Ready for approval')
  await field('email_body').setValue(exact + 'a')
  await tick()
  expect(validate).toHaveBeenCalledTimes(2)
  expect(view.text()).toContain('64 KiB')
  expect(view.text()).toContain('Approval locked')
})

it('cancels validation on regeneration and ignores its stale result for identical text', async () => {
  const { submit, validate, view } = setup()
  let resolve!: (response: Response) => void
  validate.mockReturnValueOnce(new Promise(done => { resolve = done }))
  await submit()
  await submit()
  expect(validate.mock.calls[0][0].signal?.aborted).toBe(true)
  expect(view.text()).toContain('Ready for approval')
  resolve(new Response(null, { status: 503 }))
  await flushPromises()
  expect(view.text()).toContain('Ready for approval')
})

it('clears the provisional fields on a stream interruption', async () => {
  const { submit, view, generate, validate } = setup()
  generate.mockResolvedValueOnce(stream('delta', { text: '{"sms":"provisional' }))
  await submit()
  expect(view.find('#sms').exists()).toBe(false)
  expect(view.text()).toContain('interrupted')
  expect(validate).not.toHaveBeenCalled()
})

it.each(['debounce', 'request'])('unmount cancels validation during %s', async stage => {
  const { view, field, submit, validate } = setup()
  await submit()
  await field('sms').setValue('Merhaba')
  validate.mockReturnValueOnce(new Promise(() => {}))
  if (stage === 'request') await tick()
  view.unmount()
  await tick()
  if (stage === 'request') expect(validate.mock.calls[1][0].signal?.aborted).toBe(true)
  else expect(validate).toHaveBeenCalledOnce()
})
