import { count, nonblank, record, type Copy } from './campaign'

const fields = [
  'planned', 'pending', 'processing', 'retry_pending', 'accepted', 'failed',
  'skipped_opted_out', 'unknown', 'attempt_count', 'provider_requests', 'provider_acceptances',
] as const

export type Counts = Record<typeof fields[number], number>
export interface Progress {
  campaign_id: string
  approved_at: string
  scheduled_at?: string
  starts_in_ms?: number
  summary: string
  matched_users: number
  copy: Copy
  sms: Counts
  email: Counts
  total: Counts
  terminal: number
}

export interface Services {
  worker: boolean
  provider: boolean
  redis: boolean
}

export function isServices(value: unknown): value is Services {
  return record(value) && ['worker', 'provider', 'redis'].every(key => typeof value[key] === 'boolean')
}

function terminal(c: Counts) {
  return c.accepted + c.failed + c.unknown + c.skipped_opted_out
}

function counts(value: unknown): value is Counts {
  if (!record(value) || !fields.every(key => count(value[key]))) return false
  const c = value as Counts
  return c.planned === terminal(c) + c.pending + c.processing + c.retry_pending &&
    c.provider_acceptances <= Math.min(c.planned, c.provider_requests)
}

export function isProgress(value: unknown, id: string): value is Progress {
  if (!record(value) || value.campaign_id !== id) return false
  const { sms, email, total, matched_users, copy, approved_at } = value
  if ('scheduled_at' in value && (!nonblank(value.scheduled_at) || !Number.isFinite(Date.parse(value.scheduled_at)))) return false
  if ('starts_in_ms' in value && (!value.scheduled_at || !count(value.starts_in_ms))) return false
  return nonblank(approved_at) && Number.isFinite(Date.parse(approved_at)) && nonblank(value.summary) &&
    record(copy) && nonblank(copy.sms) && nonblank(copy.email_subject) && nonblank(copy.email_body) &&
    counts(sms) && counts(email) && counts(total) && count(matched_users) &&
    sms.planned <= matched_users && email.planned <= matched_users &&
    (!value.starts_in_ms || total.pending === total.planned) &&
    total.planned > 0 && value.terminal === terminal(total) &&
    fields.every(key => sms[key] + email[key] === total[key])
}
