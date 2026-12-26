import { expect, it } from 'vitest'
import { createPartialDraft } from './partialDraft'

it('extracts only root copy regardless of field order and delta boundaries', () => {
  const copy = {
    email_body: 'Bir "ürün"\n💌 \\ {{first_name}}',
    sms: 'Şimdi \t bak! 👋',
    email_subject: 'İstanbul { "sms": "nested" }',
  }
  const raw = JSON.stringify({
    status: 'draft', segment: { events: [{ sms: 'private', days: 7 }], city: ']"{}' }, ...copy,
  }).replace('İ', '\\u0130').replace('👋', '\\ud83d\\udc4b')
  for (let i = 0; i <= raw.length; i++) {
    const push = createPartialDraft()
    const preview = push(raw.slice(0, i))
    expect(JSON.stringify(preview)).not.toContain('private')
    expect(push(raw.slice(i))).toEqual(copy)
  }
  const push = createPartialDraft()
  for (const c of raw.split('')) push(c)
  expect(push('')).toEqual(copy)
})

it('publishes partial text but holds incomplete escapes and surrogate pairs', () => {
  const push = createPartialDraft()
  expect(push('{"sm')).toEqual({})
  expect(push('s":"Şimdi \\')).toEqual({ sms: 'Şimdi ' })
  expect(push('uD83D\\uDC')).toEqual({ sms: 'Şimdi ' })
  expect(push('4B\\nMer')).toEqual({ sms: 'Şimdi 👋\nMer' })
  expect(push('haba","email_body":"A')).toEqual({ sms: 'Şimdi 👋\nMerhaba', email_body: 'A' })
})

it.each([
  '{"sms":"bad\\q', '{"sms":"one","sms":"two"}', '{"status":"needs_clarification"}',
  '{"segment":{"sms":"hidden"}}', '{"sms":"' + 'x'.repeat(65537),
])('suppresses invalid, oversized or non-copy data %#', text => {
  expect(createPartialDraft()(text)).toEqual({})
})
