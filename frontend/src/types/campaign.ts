export type Provider = 'mock' | 'claude'

interface EventCondition {
  type: 'view_product' | 'add_to_cart' | 'purchase'
  operator: 'exists' | 'not_exists'
  days: number
}

export interface Segment {
  city?: string
  events?: EventCondition[]
}

export interface Copy {
  sms: string
  email_subject: string
  email_body: string
}

export interface Draft extends Copy {
  segment: Segment
}

export interface Audience extends Reach {
  as_of: string
  audience_revision: string
}

export interface Reach {
  summary: string
  matched_users: number
  sms_reachable: number
  email_reachable: number
  total_planned_messages: number
}

export function record(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === 'object' && !Array.isArray(value)
}

export function nonblank(value: unknown): value is string {
  return typeof value === 'string' && value.trim().length > 0
}

function condition(value: unknown): value is EventCondition {
  return record(value) && Object.keys(value).length === 3 &&
    (value.type === 'view_product' || value.type === 'add_to_cart' || value.type === 'purchase') &&
    (value.operator === 'exists' || value.operator === 'not_exists') &&
    typeof value.days === 'number' && Number.isInteger(value.days) && value.days >= 1 && value.days <= 365
}

// Preserve every condition. The API remains responsible for domain validation.
export function isDraft(value: unknown): value is Draft {
  if (!record(value) || !record(value.segment)) return false
  const segment = value.segment
  return nonblank(value.sms) && nonblank(value.email_subject) && nonblank(value.email_body) &&
    Object.keys(segment).every(key => key === 'city' || key === 'events') &&
    ('city' in segment || 'events' in segment) &&
    (!('city' in segment) || nonblank(segment.city)) &&
    (!('events' in segment) || (Array.isArray(segment.events) &&
      segment.events.length > 0 && segment.events.every(condition)))
}

export function count(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
}

export function isAudience(value: unknown): value is Audience {
  if (!record(value)) return false
  const { summary, as_of, matched_users, sms_reachable, email_reachable, total_planned_messages } = value
  return typeof value.audience_revision === 'string' && /^[a-f0-9]{64}$/.test(value.audience_revision) &&
    nonblank(summary) && nonblank(as_of) &&
    /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z$/.test(as_of) && Number.isFinite(Date.parse(as_of)) &&
    count(matched_users) && count(sms_reachable) && count(email_reachable) && count(total_planned_messages) &&
    sms_reachable <= matched_users && email_reachable <= matched_users &&
    total_planned_messages === sms_reachable + email_reachable
}
