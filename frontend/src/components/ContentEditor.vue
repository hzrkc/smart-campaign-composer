<script setup lang="ts">
import { computed } from 'vue'
import type { Validation } from '../composables/useContentValidation'
import type { Copy } from '../types/campaign'
import MessageField from './MessageField.vue'

const props = defineProps<{
  copy: Partial<Copy>
  streaming: boolean
  dirty: boolean
  validation: Validation
}>()
const emit = defineEmits<{ edit: [field: keyof Copy, value: string]; retry: [] }>()
const report = computed(() => 'report' in props.validation ? props.validation.report : undefined)
function edit(field: keyof Copy, value: string) {
  if (!props.streaming) emit('edit', field, value)
}
</script>

<template>
  <article class="rounded-2xl border border-line bg-panel p-5 shadow-sm sm:p-7" aria-labelledby="content-heading">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 id="content-heading" class="font-semibold tracking-tight">Campaign content</h2>
      <div role="status" class="flex items-center gap-2 text-xs font-medium text-muted">
        <span v-if="streaming" class="rounded-full bg-accent-soft px-3 py-1 text-accent">Generating · Read only</span>
        <template v-else>
          <span v-if="dirty">Edited</span>
          <span v-if="validation.status === 'valid'" class="rounded-full bg-accent-soft px-3 py-1 text-accent">Content valid</span>
          <span v-else-if="validation.status === 'pending' || validation.status === 'validating'">Checking content…</span>
          <span v-else-if="validation.status === 'invalid'" class="text-danger">Needs attention</span>
        </template>
      </div>
    </div>
    <p class="mt-2 text-sm leading-6 text-muted">
      <template v-if="streaming">This draft may change. Editing unlocks when generation finishes.</template>
      <template v-else>Use <code v-pre class="rounded bg-inset px-1.5 py-0.5 text-xs text-accent">{{first_name}}</code> to personalize messages.</template>
    </p>
    <div class="mt-5 grid gap-5 sm:grid-cols-[2fr_3fr] sm:gap-6">
      <MessageField field="sms" label="SMS" :rows="8" :limit="160" :value="copy.sms ?? ''"
        :report="report?.sms.message" :streaming="streaming" @edit="edit" />
      <div class="min-w-0 space-y-4">
        <MessageField field="email_subject" label="Email subject" :rows="2" :limit="80"
          :value="copy.email_subject ?? ''" :report="report?.email.subject" :streaming="streaming" @edit="edit" />
        <MessageField field="email_body" label="Email body" :rows="4"
          :value="copy.email_body ?? ''" :report="report?.email.body" :streaming="streaming" @edit="edit" />
      </div>
    </div>
    <div v-if="validation.status === 'error'" role="alert" class="mt-4 rounded-xl bg-danger-soft p-3 text-sm text-danger">
      We couldn’t verify the personalized messages.
      <button type="button" class="ml-1 font-semibold underline" @click="emit('retry')">Retry validation</button>
    </div>
  </article>
</template>
