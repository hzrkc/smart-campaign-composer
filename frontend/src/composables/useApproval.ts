import { computed, shallowRef } from 'vue'
import type { Audience, Draft } from '../types/campaign'
import { useLatestRequest } from './useLatestRequest'

interface Review {
  draft: Draft
  audience: Audience
}

interface Attempt extends Review {
  scheduledAt?: string
  key: string
  body: string
}

interface Receipt {
  campaign_id: string
  approved_at: string
  scheduled_at?: string
}

export type Approval =
  | { status: 'idle' | 'changed' | 'rejected' | 'conflict' }
  | { status: 'review'; review: Review; expired?: boolean }
  | { status: 'submitting' | 'uncertain'; attempt: Attempt }
  | { status: 'approved'; review: Review; receipt: Receipt }

function isReceipt(value: unknown, { audience, scheduledAt }: Attempt): value is Receipt {
  if (!value || typeof value !== 'object') return false
  const result = value as Record<string, unknown>
  if (scheduledAt === undefined ? 'scheduled_at' in result :
    typeof result.scheduled_at !== 'string' || Date.parse(result.scheduled_at) !== Date.parse(scheduledAt)) return false
  return typeof result.campaign_id === 'string' &&
    /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(result.campaign_id) &&
    typeof result.approved_at === 'string' && Number.isFinite(Date.parse(result.approved_at)) &&
    result.matched_users === audience.matched_users && result.sms_reachable === audience.sms_reachable &&
    result.email_reachable === audience.email_reachable && result.total_planned_messages === audience.total_planned_messages
}

export function useApproval() {
  const state = shallowRef<Approval>({ status: 'idle' })
  const requests = useLatestRequest(12_000)
  const locked = computed(() => ['review', 'submitting', 'uncertain', 'approved'].includes(state.value.status))

  function reset() {
    if (!locked.value) state.value = { status: 'idle' }
  }

  function review(draft: Draft, audience: Audience) {
    if (state.value.status === 'idle') state.value = { status: 'review', review: { draft, audience } }
  }

  function cancel() {
    if (state.value.status === 'review') state.value = { status: 'idle' }
  }

  function confirm(scheduledAt?: string) {
    if (state.value.status !== 'review') return
    const { draft, audience } = state.value.review
    void send({
      draft, audience, scheduledAt, key: crypto.randomUUID(),
      body: JSON.stringify({ ...draft, audience_revision: audience.audience_revision, scheduled_at: scheduledAt }),
    })
  }

  function retry() {
    if (state.value.status === 'uncertain') void send(state.value.attempt)
  }

  async function send(attempt: Attempt) {
    state.value = { status: 'submitting', attempt }
    // A timeout or a lost response can happen after COMMIT. Keep the exact intent.
    const uncertain = () => { state.value = { status: 'uncertain', attempt } }
    const request = requests.start(uncertain)
    try {
      const response = await fetch('/api/campaigns/approve', {
        method: 'POST', signal: request.signal, body: attempt.body,
        headers: { 'Content-Type': 'application/json', 'Idempotency-Key': attempt.key },
      })
      const data = await response.json()
      if (!request.current()) return
      if ((response.status === 201 || response.status === 200) && isReceipt(data, attempt)) {
        state.value = { status: 'approved', review: attempt, receipt: data }
      } else if (response.status === 409 && data?.error === 'audience_changed') {
        state.value = { status: 'changed' }
      } else if (response.status === 409 && data?.error === 'idempotency_conflict') {
        state.value = { status: 'conflict' }
      } else if (response.status === 422 && data?.error === 'invalid_schedule' && attempt.scheduledAt) {
        state.value = { status: 'review', review: attempt, expired: true }
      } else if ([400, 413, 415, 422].includes(response.status)) {
        state.value = { status: 'rejected' }
      } else uncertain()
    } catch {
      if (request.current()) uncertain()
    } finally {
      request.finish()
    }
  }

  return { state, locked, review, cancel, confirm, retry, reset }
}
