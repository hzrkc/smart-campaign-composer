<script setup lang="ts">
import { ref, watch } from 'vue'
import { useAudiencePreview } from '../composables/useAudiencePreview'
import { useDraftGeneration } from '../composables/useDraftGeneration'
import BriefEditor from './BriefEditor.vue'
import AudiencePreview from './AudiencePreview.vue'

const brief = ref('')
const { state: generation, provider, generate, reset } = useDraftGeneration()
const { state: preview, load, reset: clearPreview } = useAudiencePreview()

// Invalidate both requests immediately, even for an edit followed by a submit in the same tick.
watch(brief, reset, { flush: 'sync' })
watch(generation, current => {
  if (current.status === 'complete') void load(current.draft.segment)
  else clearPreview()
}, { flush: 'sync' })

function refresh() {
  if (generation.value.status === 'complete') void load(generation.value.draft.segment)
}
</script>

<template>
  <BriefEditor v-model="brief" :generating="generation.status === 'loading'"
    :provider="provider" @generate="generate(brief)" />
  <div class="mt-5" aria-live="polite">
    <div v-if="generation.status === 'needs_clarification'"
      class="rounded-2xl border border-warning-line bg-warning-soft p-5 text-warning sm:px-7">
      <h2 class="font-semibold">Clarify your audience</h2>
      <p class="mt-1 text-sm leading-6">{{ generation.message }}</p>
    </div>
    <div v-else-if="generation.status === 'error'" role="alert"
      class="rounded-2xl border border-danger-line bg-danger-soft p-5 text-danger sm:px-7">
      <h2 class="font-semibold">Campaign not generated</h2>
      <p class="mt-1 text-sm leading-6">{{ generation.message }}</p>
    </div>
    <AudiencePreview v-else :preview="preview" :generating="generation.status === 'loading'" @refresh="refresh" />
  </div>
  <p class="mt-5 text-center text-xs leading-5 text-muted">
    Preview only. No messages will be sent. If Claude is enabled, generation sends your brief to Anthropic.
  </p>
</template>
