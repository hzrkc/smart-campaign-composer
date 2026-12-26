import { expect, it, vi } from 'vitest'
import { readDraftStream } from './draftStream'

const start = 'event: start\ndata: {"provider":"claude"}\n\n'
const draft = {
  segment: { city: 'İstanbul', events: [{ type: 'purchase', operator: 'not_exists', days: 7 }] },
  sms: 'İyi günler Çağrı 👋',
  email_subject: 'Günaydın',
  email_body: 'Ürünlerimize göz at.',
}
const complete = 'event: complete\ndata: ' + JSON.stringify(draft) + '\n\n'

function stream(text: string, byteByByte = false) {
  const bytes = new TextEncoder().encode(text)
  return new ReadableStream<Uint8Array>({
    start(controller) {
      if (byteByByte) {
        for (const byte of bytes) controller.enqueue(Uint8Array.of(byte))
      } else controller.enqueue(bytes)
      controller.close()
    },
  })
}

it.each(['\n', '\r\n', '\r'])('reassembles split UTF-8, delimiters and data lines with %j', async newline => {
  const onStart = vi.fn()
  const text = start + ': heartbeat\n\n' +
    'event: delta\ndata: {"text":\ndata: "Çağrı"}\n\n' + complete
  const result = await readDraftStream(stream(text.replaceAll('\n', newline), true), new AbortController().signal, onStart)
  expect(onStart).toHaveBeenCalledExactlyOnceWith('claude')
  expect(result).toEqual({ status: 'complete', draft })
})

it.each([0, 1])('enforces the frame limit even in a single read (extra characters: %i)', async extra => {
  const frame = complete.slice(0, -2).padEnd(512 * 1024 + extra) + '\n\n'
  const result = readDraftStream(stream(start + frame), new AbortController().signal, vi.fn())
  if (extra) await expect(result).rejects.toThrow()
  else await expect(result).resolves.toEqual({ status: 'complete', draft })
})

it('stops at the first terminal frame without waiting for EOF', async () => {
  const cancel = vi.fn()
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(new TextEncoder().encode(start + complete + 'event: error\ndata: {}\n\n'))
    },
    cancel,
  })
  expect(await readDraftStream(body, new AbortController().signal, vi.fn())).toEqual({ status: 'complete', draft })
  expect(cancel).toHaveBeenCalledOnce()
})

it.each([
  '', start, complete, start + start + complete,
  start + complete.trimEnd(), start + 'event: complete\ndata: {bad}\n\n',
  start + 'event: complete\ndata: {"segment":{"city":"İstanbul"}}\n\n',
  start + complete.replace('"city":"İstanbul"', '"age":25'),
  start + complete.replace('"days":7', '"days":0'),
  start + complete.replace('"days":7', '"days":366'),
  start + 'event: delta\ndata: {"text":"{}"}\n\n',
])('fails closed on incomplete or invalid streams %#', async text => {
  await expect(readDraftStream(stream(text), new AbortController().signal, vi.fn())).rejects.toThrow()
})
