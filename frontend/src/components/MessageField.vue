<script setup lang="ts">
import { computed } from 'vue'
import { countCharacters } from '../content'
import type { Copy } from '../types/campaign'
import type { FieldReport } from '../types/validation'

const props = defineProps<{
  field: keyof Copy
  label: string
  value: string
  limit?: number
  rows: number
  streaming: boolean
  report?: FieldReport
}>()
const emit = defineEmits<{ edit: [field: keyof Copy, value: string] }>()
const length = computed(() => props.report?.template_length ?? countCharacters(props.value))
const errors = computed(() => {
  if (props.streaming) return []
  const report = props.report
  if (!props.value.trim()) return ['This field is required.']
  if (props.limit && length.value > props.limit) return ['Shorten this message to ' + props.limit + ' characters.']
  if (!report) return []
  switch (report.template_error) {
    case 'invalid_placeholder': return ['Only {{first_name}} is allowed. Check for extra or missing braces.']
    case 'invalid_character': return [props.field === 'email_subject'
      ? 'Remove line breaks and control characters.' : 'Remove unsupported control characters.']
    case 'required': return ['This field is required.']
    case 'too_long': return ['This message exceeds the character limit.']
  }
  if (report.template_error) return ['Check the message template.']
  const issues = []
  const recipients = (n: number) => n + (n === 1 ? ' recipient.' : ' recipients.')
  if (report.overflow_count) issues.push('Over the limit after personalization for ' + recipients(report.overflow_count))
  if (report.invalid_count) issues.push('Invalid after personalization for ' + recipients(report.invalid_count))
  return issues
})
function update(event: Event) {
  emit('edit', props.field, (event.target as HTMLTextAreaElement).value)
}
</script>

<template>
  <div class="min-w-0">
    <div class="mb-2 flex items-baseline justify-between gap-2">
      <label :for="field" class="text-sm font-semibold">{{ label }}</label>
      <span class="text-xs tabular-nums" :class="errors.length ? 'text-danger' : 'text-muted'">
        {{ length }}{{ limit ? ' / ' + limit : ' characters' }}
      </span>
    </div>
    <textarea :id="field" :rows="rows" :value="value" :readonly="streaming"
      :aria-invalid="!!errors.length" :aria-describedby="field + '-feedback'"
      :placeholder="streaming ? 'Waiting for text…' : undefined"
      class="block w-full resize-y rounded-xl border px-3.5 py-3 text-sm leading-6 placeholder:text-hint read-only:bg-inset"
      :class="errors.length ? 'border-danger bg-danger-soft' : 'border-line bg-panel'"
      @input="update"></textarea>
    <div :id="field + '-feedback'" class="mt-1.5 text-xs leading-5">
      <p v-for="issue in errors" :key="issue" class="text-danger">{{ issue }}</p>
      <p v-if="report && !report.template_error && report.max_rendered_length" class="text-muted">
        Longest personalized length · {{ report.max_rendered_length }}
      </p>
    </div>
  </div>
</template>
