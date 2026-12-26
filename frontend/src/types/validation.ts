export interface FieldReport {
  template_length: number
  template_error?: string
  limit?: number
  max_rendered_length: number
  overflow_count: number
  invalid_count: number
}

export interface Report {
  valid: boolean
  sms: { reachable: number; message: FieldReport }
  email: { reachable: number; subject: FieldReport; body: FieldReport }
}

function count(n: unknown): n is number {
  return typeof n === 'number' && Number.isSafeInteger(n) && n >= 0
}

function fieldFailed(field: FieldReport) {
  return !!field.template_error || field.invalid_count > 0 || field.overflow_count > 0
}

function validField(field: FieldReport, reachable: number, limit?: number) {
  if (!field || field.limit !== limit || !count(field.template_length)) return false
  const { template_error, invalid_count, overflow_count, max_rendered_length } = field
  if (!count(invalid_count) || !count(overflow_count) || !count(max_rendered_length) ||
    invalid_count + overflow_count > reachable) return false
  if (template_error !== undefined) {
    return typeof template_error === 'string' && template_error.length > 0 &&
      invalid_count + overflow_count + max_rendered_length === 0
  }
  return (!limit || field.template_length <= limit) &&
    (overflow_count > 0) === (limit !== undefined && max_rendered_length > limit) &&
    (reachable > invalid_count) === (max_rendered_length > 0)
}

export function isReport(value: unknown): value is Report {
  if (!value || typeof value !== 'object') return false
  const { sms, email, valid } = value as Report
  return count(sms?.reachable) && count(email?.reachable) &&
    validField(sms.message, sms.reachable, 160) &&
    validField(email.subject, email.reachable, 80) &&
    validField(email.body, email.reachable) &&
    valid === ![sms.message, email.subject, email.body].some(fieldFailed)
}
