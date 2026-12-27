<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'

// undefined means immediate delivery. null blocks an incomplete schedule.
const schedule = defineModel<string | null>()
const props = defineProps<{ expired?: boolean }>()
const mode = ref(props.expired ? 'later' : 'now')
const local = ref('')
const now = ref(Date.now())
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
const timer = setInterval(() => { now.value = Date.now() }, 1000)
onUnmounted(() => clearInterval(timer))

const instant = computed(() => {
  if (mode.value === 'now') return undefined
  const date = new Date(local.value)
  if (!Number.isFinite(date.getTime()) || date.getTime() <= now.value || date.getUTCFullYear() > 9999) return null
  // Reject a skipped local time instead of moving it across a daylight saving gap.
  const wall = new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString()
  if (!wall.startsWith(local.value)) return null
  return date.toISOString()
})
watch(instant, value => { schedule.value = value }, { immediate: true })
</script>

<template>
  <fieldset class="mt-5 min-w-0 rounded-xl border border-line p-4 text-sm">
    <legend class="px-1 font-semibold">Delivery time</legend>
    <div class="flex flex-wrap gap-x-6 gap-y-3">
      <label v-for="(label, value) in { now: 'Send now', later: 'Schedule for later' }" :key="value"
        class="flex cursor-pointer items-center gap-2">
        <input v-model="mode" type="radio" name="delivery-time" :value="value" class="size-4 accent-indigo-600" />
        {{ label }}
      </label>
    </div>
    <div v-if="mode === 'later'" class="mt-4">
      <label for="scheduled-at" class="block text-xs font-semibold text-muted">Local date and time · {{ zone }}</label>
      <input id="scheduled-at" v-model="local" type="datetime-local" step="1" required aria-describedby="schedule-help"
        class="mt-2 w-full max-w-xs rounded-lg border border-line bg-inset px-3 py-2 text-ink" />
      <p id="schedule-help" aria-live="polite" class="mt-2 text-xs leading-5" :class="instant ? 'text-accent' : 'text-warning'">
        <template v-if="instant">Earliest start · {{ instant.slice(0, 19).replace('T', ' ') }} UTC</template>
        <template v-else-if="expired && !local">The server rejected the previous time. Choose a new future time.</template>
        <template v-else>Choose a valid future date and time.</template>
      </p>
    </div>
  </fieldset>
</template>
