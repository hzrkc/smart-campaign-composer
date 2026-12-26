import { countCharacters } from '../content'
import type { Copy } from '../types/campaign'
import type { Report } from '../types/validation'

export function reportFor(copy: Copy, sms = 68, email = 72): Report {
  const field = (text: string, reach: number, limit?: number) => ({
    template_length: countCharacters(text), limit, overflow_count: 0, invalid_count: 0,
    max_rendered_length: reach ? countCharacters(text.replaceAll('{{first_name}}', 'Çağrı')) : 0,
  })
  return {
    valid: true,
    sms: { reachable: sms, message: field(copy.sms, sms, 160) },
    email: { reachable: email, subject: field(copy.email_subject, email, 80), body: field(copy.email_body, email) },
  }
}
