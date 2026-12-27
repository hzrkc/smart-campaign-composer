<script setup lang="ts">
import { useCampaignProgress } from '../composables/useCampaignProgress'
import ApprovalSummary from './ApprovalSummary.vue'
import ChannelBreakdown from './ChannelBreakdown.vue'
import DeliveryProgress from './DeliveryProgress.vue'
import DeliveryServices from './DeliveryServices.vue'

const props = defineProps<{ id: string; approved?: boolean }>()
const { valid, progress, loading, error, services, checking, finished, refresh } = useCampaignProgress(props.id)
</script>

<template>
  <section class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0">
        <h1 class="text-3xl font-semibold tracking-tight">{{ approved ? 'Campaign approved' : 'Campaign delivery' }}</h1>
        <p v-if="valid" class="mt-2 text-xs text-muted">Campaign ID <code class="wrap-anywhere">{{ id }}</code></p>
      </div>
      <button v-if="valid" class="flex items-center gap-2 rounded-xl border border-line bg-panel px-4 py-2 text-sm font-semibold text-accent hover:bg-accent-soft"
        :disabled="loading" @click="refresh">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" class="size-4" aria-hidden="true">
          <path d="M20 11a8 8 0 1 0-1 6M20 4v7h-7" />
        </svg>
        Refresh
      </button>
    </div>

    <p v-if="!valid || error === 'missing'" role="alert" class="rounded-xl bg-danger-soft p-4 text-sm text-danger">
      Campaign not found. Check the campaign link.
    </p>
    <p v-else-if="error" role="alert" class="rounded-xl bg-warning-soft p-4 text-sm text-warning">
      Progress unavailable. {{ progress ? 'Showing the last snapshot.' : '' }} {{ finished ? 'Refresh to try again.' : 'Retrying automatically.' }}
    </p>
    <p v-else-if="!progress" role="status" class="text-sm text-muted">Loading delivery progress…</p>

    <template v-if="progress && error !== 'missing'">
      <DeliveryProgress :progress="progress" :finished="finished" :stale="!!error" />
      <ChannelBreakdown :progress="progress" />
      <details class="rounded-2xl border border-line bg-panel p-5 sm:px-7">
        <summary class="cursor-pointer font-semibold">Approved audience and messages</summary>
        <p class="mt-3 text-xs text-muted">Approved {{ new Date(progress.approved_at).toLocaleString('en-GB') }}</p>
        <ApprovalSummary :review="{ draft: progress.copy, audience: {
          summary: progress.summary, matched_users: progress.matched_users,
          sms_reachable: progress.sms.planned, email_reachable: progress.email.planned,
          total_planned_messages: progress.total.planned,
        } }" />
      </details>
    </template>
    <DeliveryServices v-if="valid && error !== 'missing'" :services="services" :checking="checking" :finished="finished" />
    <a href="/" class="inline-block rounded-xl bg-accent-soft px-4 py-3 text-sm font-semibold text-accent hover:bg-accent-hover">Create another campaign</a>
  </section>
</template>
