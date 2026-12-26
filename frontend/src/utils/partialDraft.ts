import type { Copy } from '../types/campaign'

// Display-only scanner for the provider's root object. Never builds a segment or a Draft.
export function createPartialDraft() {
  const copy: Partial<Copy> = {}
  const nested: string[] = []
  let phase: 'root' | 'key' | 'colon' | 'value' | 'separator' | 'done' = 'root'
  let key = ''
  let quoted = false
  let token = ''
  let escape = ''
  let size = 0
  let failed = false

  function scan(c: string) {
    if (quoted) {
      if (escape) {
        escape += c
        if (escape.startsWith('\\u') && escape.length < 6) return
        token += JSON.parse('"' + escape + '"')
        escape = ''
      } else if (c === '\\') {
        escape = c
      } else if (c === '"') {
        quoted = false
        if (nested.length) return
        if (phase === 'key') {
          key = token
          phase = 'colon'
        } else {
          if (isCopyKey(key)) copy[key] = token
          phase = 'separator'
        }
      } else if (c < ' ') {
        failed = true
      } else token += c
      return
    }
    if (' \t\r\n'.includes(c)) return
    if (c === '"' && (nested.length || phase === 'key' || phase === 'value')) {
      quoted = true
      token = ''
    } else if (phase === 'root' && c === '{') {
      phase = 'key'
    } else if (phase === 'value' && (c === '{' || c === '[')) {
      nested.push(c === '{' ? '}' : ']')
    } else if (nested.length) {
      if (c === '}' || c === ']') {
        if (nested.pop() !== c) failed = true
        if (!nested.length) phase = 'separator'
      }
    } else if (phase === 'colon' && c === ':') {
      if (isCopyKey(key) && key in copy) failed = true
      phase = 'value'
    } else if (phase === 'separator' && c === ',') {
      phase = 'key'
    } else if (phase === 'separator' && c === '}') {
      phase = 'done'
    } else failed = true
  }

  return (delta: string): Partial<Copy> => {
    size += delta.length
    if (failed || size > 64 * 1024) return {}
    try {
      for (const c of delta) {
        scan(c)
        if (failed) return {}
      }
    } catch {
      // An invalid escape disables preview. Only the server can complete generation.
      failed = true
      return {}
    }
    const visible = { ...copy }
    if (quoted && !nested.length && phase === 'value' && isCopyKey(key)) {
      // Hold a high surrogate until its low surrogate arrives.
      visible[key] = token.replace(/[\uD800-\uDBFF]$/, '')
    }
    return visible
  }
}

function isCopyKey(key: string): key is keyof Copy {
  return key === 'sms' || key === 'email_subject' || key === 'email_body'
}
