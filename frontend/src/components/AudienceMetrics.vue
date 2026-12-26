<script setup lang="ts">
import type { Audience } from '../types/campaign'

defineProps<{ audience: Audience }>()

const metrics = [
  { field: 'matched_users', label: 'Matched users', icon: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M13 7a4 4 0 1 1-8 0 4 4 0 1 1 8 0Zm9 14v-2a4 4 0 0 0-3-3.9M16 3.2a4 4 0 0 1 0 7.6' },
  { field: 'sms_reachable', label: 'SMS reachable', icon: 'M3 6a3 3 0 0 1 3-3h12a3 3 0 0 1 3 3v9a3 3 0 0 1-3 3H9l-6 4V6Zm5 3h8m-8 4h5' },
  { field: 'email_reachable', label: 'Email reachable', icon: 'M3 6a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6Zm0 1 9 6 9-6' },
  { field: 'total_planned_messages', label: 'Planned messages', icon: 'M3 10 21 3l-7 18-3-8-8-3Zm8 3L21 3' },
] as const
</script>

<template>
  <dl class="mt-5 grid grid-cols-2 gap-2.5 sm:grid-cols-4">
    <div v-for="metric in metrics" :key="metric.field"
      class="rounded-xl bg-inset px-3 py-4 text-muted last:bg-accent-soft last:text-accent sm:px-4">
      <dt class="flex flex-wrap items-center gap-1.5 text-xs font-medium">
        <svg aria-hidden="true" class="size-4" viewBox="0 0 24 24" stroke="currentColor" fill="none"
          stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path :d="metric.icon" />
        </svg>
        {{ metric.label }}
      </dt>
      <dd class="mt-2 text-2xl font-semibold tracking-tight tabular-nums sm:text-3xl"
        :class="metric.field === 'total_planned_messages' ? 'text-accent' : 'text-ink'">
        {{ audience[metric.field].toLocaleString('en-US') }}
      </dd>
    </div>
  </dl>
</template>
