<script setup lang="ts">
import type { Progress } from '../types/delivery'

defineProps<{ progress: Progress }>()
const rows = {
  planned: 'Planned', pending: 'Pending', processing: 'Processing', retry_pending: 'Awaiting retry',
  accepted: 'Accepted', skipped_opted_out: 'Opted out', failed: 'Failed', unknown: 'Unknown',
  attempt_count: 'Worker attempts', provider_requests: 'Provider requests', provider_acceptances: 'Unique acceptances',
}
</script>

<template>
  <section class="rounded-2xl border border-line bg-panel p-5 shadow-sm sm:px-7">
    <h2 class="mb-2 text-lg font-semibold tracking-tight">Channel breakdown</h2>
    <table aria-label="Jobs and attempts by channel" class="w-full table-fixed text-right text-sm tabular-nums">
      <thead class="text-xs text-muted">
        <tr><th class="w-[46%] py-2 text-left">Metric</th><th>SMS</th><th>Email</th><th>Total</th></tr>
      </thead>
      <tbody>
        <tr v-for="(label, field) in rows" :key="field" class="border-t border-line"
          :class="{ 'bg-inset': field === 'planned' || field === 'attempt_count' }">
          <th scope="row" class="py-1.5 text-left font-medium text-muted">{{ label }}</th>
          <td>{{ progress.sms[field] }}</td>
          <td>{{ progress.email[field] }}</td>
          <td class="font-semibold text-accent">{{ progress.total[field] }}</td>
        </tr>
      </tbody>
    </table>
    <p class="mt-3 text-xs leading-5 text-muted">Retries can add requests to a single job. Unique acceptances come from the mock provider. They do not confirm inbox delivery.</p>
  </section>
</template>
