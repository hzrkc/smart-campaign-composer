<script setup lang="ts">
import { computed } from 'vue'
import type { Progress } from '../types/delivery'

const props = defineProps<{ progress: Progress; finished: boolean; stale: boolean }>()
const counts = computed(() => props.progress.total)
const percent = computed(() => Math.floor(100 * props.progress.terminal / counts.value.planned))
const mismatch = computed(() => props.finished && (['sms', 'email'] as const).some(channel =>
  props.progress[channel].provider_acceptances !== props.progress[channel].accepted))
const review = computed(() => counts.value.failed || counts.value.unknown || mismatch.value)
</script>

<template>
  <section class="rounded-2xl border border-line bg-panel p-5 shadow-sm sm:p-7">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-lg font-semibold tracking-tight">Delivery progress</h2>
      <span role="status" class="rounded-full px-3 py-1 text-xs font-semibold"
        :class="stale || review ? 'bg-warning-soft text-warning' : 'bg-accent-soft text-accent'">
        {{ stale ? 'Last snapshot' : finished ? (review ? 'Finished · Review needed' : 'Finished') : progress.starts_in_ms ? 'Scheduled' : 'In progress' }}
      </span>
    </div>
    <p v-if="progress.scheduled_at" class="mt-3 text-sm text-muted">
      Scheduled start · <time :datetime="progress.scheduled_at" class="font-semibold text-ink">{{ new Date(progress.scheduled_at).toLocaleString('en-GB', { timeZoneName: 'short' }) }}</time>
      <span class="block text-xs">{{ progress.scheduled_at.replace('T', ' ').replace('Z', ' UTC') }}</span>
    </p>
    <div class="mt-4 flex items-baseline justify-between gap-2 tabular-nums">
      <p class="text-sm text-muted"><strong class="mr-1 text-3xl font-semibold tracking-tight text-ink">{{ progress.terminal }}</strong> of {{ counts.planned }} jobs finished</p>
      <span class="text-xl font-semibold text-accent">{{ percent }}%</span>
    </div>
    <div role="progressbar" aria-label="Finished jobs" :aria-valuemax="counts.planned" :aria-valuenow="progress.terminal"
      class="mt-3 h-2.5 overflow-hidden rounded-full bg-inset">
      <div class="h-full rounded-full bg-indigo-500 motion-safe:transition-[width]" :style="{ width: percent + '%' }"></div>
    </div>
    <div class="mt-5 flex flex-wrap justify-between gap-3 border-t border-line pt-4 text-sm text-muted">
      <span v-for="(label, field) in { accepted: 'Accepted', skipped_opted_out: 'Opted out', failed: 'Failed', unknown: 'Unknown' }"
        :key="field" class="flex items-center gap-2">
        <i class="size-2 rounded-full" :class="{
          accepted: 'bg-emerald-500', skipped_opted_out: 'bg-slate-400', failed: 'bg-rose-500', unknown: 'bg-amber-500',
        }[field]"></i>{{ label }} <strong class="text-ink tabular-nums">{{ counts[field] }}</strong>
      </span>
    </div>
    <div v-if="counts.unknown || mismatch" role="alert" class="mt-4 space-y-1 rounded-xl bg-warning-soft p-3 text-sm text-warning">
      <p v-if="counts.unknown">Some jobs ended without a confirmed outcome. Check the mock provider records to verify acceptance.</p>
      <p v-if="mismatch">Provider acceptances differ from worker confirmations. An acceptance can precede a lost response or a later opt-out.</p>
    </div>
  </section>
</template>
