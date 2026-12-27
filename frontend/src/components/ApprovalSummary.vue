<script setup lang="ts">
import type { Reach, Copy } from '../types/campaign'
import AudienceMetrics from './AudienceMetrics.vue'

defineProps<{ review: { draft: Copy; audience: Reach } }>()
</script>

<template>
  <p class="mt-3 text-sm leading-6 text-muted wrap-anywhere">{{ review.audience.summary }}</p>
  <AudienceMetrics :audience="review.audience" />
  <dl class="mt-5 space-y-3 rounded-xl border border-line p-4 text-sm">
    <div v-for="(label, field) in { sms: 'SMS', email_subject: 'Email subject', email_body: 'Email body' }" :key="field">
      <dt class="mb-1 text-xs font-semibold text-accent">{{ label }}</dt>
      <dd class="whitespace-pre-wrap wrap-anywhere">{{ review.draft[field] }}</dd>
    </div>
  </dl>
</template>
