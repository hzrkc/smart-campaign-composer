import { isDraft, type Draft, type Provider } from '../types/campaign'

type Terminal =
  | { status: 'complete'; draft: Draft }
  | { status: 'needs_clarification' | 'error'; code: string }

export class InterruptedStream extends Error {}

const maxFrameLength = 512 * 1024

function parseFrame(frame: string) {
  let event = ''
  const lines: string[] = []
  for (const line of frame.split('\n')) {
    if (line.startsWith('event:')) event = line.slice(6).trim()
    if (line.startsWith('data:')) lines.push(line.slice(5).replace(/^ /, ''))
  }
  if (!lines.length) return
  const data = JSON.parse(lines.join('\n'))
  if (!data || typeof data !== 'object') throw new InterruptedStream()
  return { event, data }
}

export async function readDraftStream(
  body: ReadableStream<Uint8Array>,
  signal: AbortSignal,
  onStart: (provider: Provider) => void,
  onDelta?: (text: string) => void,
): Promise<Terminal> {
  const reader = body.getReader()
  const decoder = new TextDecoder('utf-8', { fatal: true })
  const cancel = () => { void reader.cancel().catch(() => {}) }
  signal.addEventListener('abort', cancel, { once: true })
  let buffer = ''
  let scanFrom = 0
  let previousCR = false
  let started = false
  try {
    while (!signal.aborted) {
      const { done, value } = await reader.read()
      if (signal.aborted) throw new InterruptedStream()
      let chunk = decoder.decode(value, { stream: !done })
      if (chunk) {
        // CRLF can span reads, just like a multibyte UTF-8 character.
        if (previousCR && chunk.startsWith('\n')) chunk = chunk.slice(1)
        previousCR = chunk.endsWith('\r')
        buffer += chunk.replace(/\r\n?/g, '\n')
      }

      let end: number
      while ((end = buffer.indexOf('\n\n', scanFrom)) >= 0) {
        if (end > maxFrameLength) throw new InterruptedStream()
        const frame = parseFrame(buffer.slice(0, end))
        buffer = buffer.slice(end + 2)
        scanFrom = 0
        if (!frame) continue
        const { event, data } = frame
        if (event === 'start') {
          if (started || (data.provider !== 'mock' && data.provider !== 'claude')) throw new InterruptedStream()
          started = true
          onStart(data.provider)
          continue
        }
        if (!started) throw new InterruptedStream()
        if (event === 'delta' && typeof data.text === 'string') {
          onDelta?.(data.text)
          continue
        }
        if (event === 'complete' && isDraft(data)) return { status: 'complete', draft: data }
        if ((event === 'needs_clarification' || event === 'error') && typeof data.code === 'string') {
          return { status: event, code: data.code }
        }
        throw new InterruptedStream()
      }
      // Only the last newline can be half of the next delimiter.
      scanFrom = buffer.length - (buffer.endsWith('\n') ? 1 : 0)
      if (done || scanFrom > maxFrameLength) throw new InterruptedStream()
    }
    throw new InterruptedStream()
  } finally {
    signal.removeEventListener('abort', cancel)
    cancel()
    reader.releaseLock()
  }
}
