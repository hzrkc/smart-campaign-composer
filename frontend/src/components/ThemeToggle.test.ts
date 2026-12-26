import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import App from '../App.vue'
import ThemeToggle from './ThemeToggle.vue'
import { reportFor } from '../test/report'

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.removeItem('composer-theme')
  document.documentElement.style.removeProperty('color-scheme')
})

function systemTheme(dark: boolean) {
  const media = Object.assign(new EventTarget(), { matches: dark })
  vi.stubGlobal('matchMedia', () => media)
  return (matches: boolean) => {
    media.matches = matches
    media.dispatchEvent(new Event('change'))
  }
}

it('follows the system until a choice is made and remembers it on remount', async () => {
  const change = systemTheme(true)
  const toggle = mount(ThemeToggle)
  expect(toggle.attributes('aria-pressed')).toBe('true')
  change(false)
  expect(document.documentElement.style.colorScheme).toBe('light')
  await toggle.trigger('click')
  change(true)
  change(false)
  expect(document.documentElement.style.colorScheme).toBe('dark')
  toggle.unmount()
  const restored = mount(ThemeToggle)
  expect(restored.attributes('aria-pressed')).toBe('true')
  await restored.trigger('click')
  expect(localStorage.getItem('composer-theme')).toBe('light')
})

it('keeps the toggle usable when browser storage is blocked', async () => {
  systemTheme(false)
  const blocked = () => { throw new Error('Storage unavailable') }
  vi.stubGlobal('localStorage', { getItem: blocked, setItem: blocked })
  const toggle = mount(ThemeToggle)
  await toggle.trigger('click')
  expect(toggle.attributes('aria-pressed')).toBe('true')
  expect(document.documentElement.style.colorScheme).toBe('dark')
})

it('preserves the current brief and audience without repeating any requests', async () => {
  systemTheme(false)
  const draft = { segment: { city: 'Ankara' }, sms: 'Hi', email_subject: 'Hi', email_body: 'Hello' }
  const fetch = vi.fn()
    .mockResolvedValueOnce(Response.json({ status: 'ok', checks: { postgres: true, redis: true } }))
    .mockResolvedValueOnce(new Response('event: start\ndata: {"provider":"mock"}\n\nevent: complete\ndata: ' +
      JSON.stringify(draft) + '\n\n', { headers: { 'Content-Type': 'text/event-stream' } }))
    .mockResolvedValueOnce(Response.json({
      summary: 'City is "Ankara"', audience_revision: 'a'.repeat(64), as_of: '2026-12-26T12:15:37Z',
      matched_users: 598, sms_reachable: 399, email_reachable: 450, total_planned_messages: 849,
    }))
    .mockResolvedValueOnce(Response.json(reportFor(draft, 399, 450)))
  vi.stubGlobal('fetch', fetch)
  const app = mount(App)
  await app.get('textarea').setValue('Ankara için hatırlatma gönder.')
  await app.get('form').trigger('submit')
  await flushPromises()
  await app.get('[aria-label="Dark mode"]').trigger('click')
  expect(app.get('textarea').element.value).toBe('Ankara için hatırlatma gönder.')
  expect(app.findAll('dd').map(d => d.text())).toEqual(['598', '399', '450', '849'])
  expect(fetch).toHaveBeenCalledTimes(4)
})
