<script setup lang="ts">
import type { Preview } from '../composables/useAudiencePreview'
import AudienceMetrics from './AudienceMetrics.vue'

defineProps<{ preview: Preview; generating: boolean }>()
defineEmits<{ refresh: [] }>()
</script>

<template>
  <section class="rounded-2xl border border-line bg-panel p-5 shadow-sm sm:p-7" aria-labelledby="audience-heading">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 id="audience-heading" class="font-semibold tracking-tight">Audience preview</h2>
      <button v-if="preview.status === 'ready' || preview.status === 'error'" type="button"
        class="flex items-center gap-1.5 rounded-md px-2 py-1 text-sm font-semibold text-accent hover:bg-accent-soft"
        @click="$emit('refresh')">
        <svg aria-hidden="true" class="size-4" viewBox="0 0 24 24" stroke="currentColor" fill="none" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M20 10a8 8 0 1 0-1 7M20 4v6h-6" />
        </svg>
        {{ preview.status === 'error' ? 'Retry' : 'Refresh' }}
      </button>
    </div>
    <div v-if="generating || preview.status === 'loading'" role="status" class="mt-5 flex items-center gap-3 text-sm text-muted">
      <span class="size-5 rounded-full border-2 border-accent-hover border-t-accent motion-safe:animate-spin"></span>
      {{ generating ? 'Generating your campaign…' : 'Calculating audience reach…' }}
    </div>
    <p v-else-if="preview.status === 'error'" role="alert" class="mt-3 text-sm text-danger">
      We couldn’t load the audience. Retry to check reach without generating a new campaign.
    </p>
    <template v-else-if="preview.status === 'ready'">
      <p class="mt-3 text-sm leading-6 wrap-anywhere text-muted">{{ preview.audience.summary }}</p>
      <AudienceMetrics :audience="preview.audience" />
      <p v-if="preview.audience.matched_users === 0" class="mt-4 text-sm text-warning">
        No users match this audience. Adjust the targeting in your brief.
      </p>
      <p v-else-if="preview.audience.total_planned_messages === 0" class="mt-4 text-sm text-warning">
        Matching users cannot be reached by SMS or email.
      </p>
      <div class="mt-4 flex flex-wrap justify-between gap-2 text-xs leading-5 text-muted">
        <span>Each reachable channel counts as one message per user.</span>
        <span>Calculated at <time :datetime="preview.audience.as_of">{{ new Date(preview.audience.as_of).toLocaleTimeString('en-GB') }}</time></span>
      </div>
    </template>
    <div v-else class="mt-4 flex items-center gap-4 rounded-xl bg-inset p-4">
      <svg aria-hidden="true" class="size-12 shrink-0" viewBox="0 0 48 48" fill="none" stroke-linecap="round" stroke-width="2">
        <circle cx="24" cy="24" r="24" class="fill-accent-soft"/>
        <path d="M13 17a4 4 0 1 0 0 8m0 3a6 6 0 0 0-6 5m28-16a4 4 0 1 1 0 8m0 3a6 6 0 0 1 6 5" class="stroke-accent opacity-60"/>
        <circle cx="24" cy="19" r="6" class="fill-panel stroke-accent"/>
        <path d="M14 36a10 8 0 0 1 20 0Z" class="fill-panel stroke-accent"/>
      </svg>
      <p class="text-sm leading-6 text-muted">Generate a campaign to see who matches your brief and how many people you can reach on each channel.</p>
    </div>
  </section>
</template>
