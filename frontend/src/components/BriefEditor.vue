<script setup lang="ts">
import { computed, ref } from 'vue'
import { countCharacters } from '../content'
import type { Provider } from '../types/campaign'

defineProps<{ generating?: boolean; provider?: Provider; hasDraft?: boolean; dirty?: boolean }>()
const emit = defineEmits<{ generate: []; editBrief: [] }>()
const brief = defineModel<string>({ default: '' })
const input = ref<HTMLTextAreaElement>()
const encoder = new TextEncoder()
const tooLong = computed(() => encoder.encode(brief.value).length > 8192 ||
  encoder.encode(JSON.stringify({ brief: brief.value })).length > 16384)
const example = "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun."

function loadExample() {
  brief.value = example
  input.value?.focus()
}
</script>

<template>
  <form class="rounded-2xl border border-line bg-panel shadow-sm" @submit.prevent="!generating && brief.trim() && !tooLong && emit('generate')">
    <div class="flex min-h-14 flex-wrap items-center justify-between gap-2 px-5 pt-4 sm:px-7">
      <label for="brief" class="font-semibold tracking-tight">Campaign brief</label>
      <button
        v-if="!brief"
        type="button"
        class="rounded-lg bg-accent-soft px-3 py-2 text-sm font-medium text-accent hover:bg-accent-hover"
        @click="loadExample"
      >Try Turkish example</button>
      <div v-else class="flex items-center gap-3">
        <button v-if="dirty && !generating" type="button" class="text-sm font-semibold text-accent hover:underline"
          @click="emit('editBrief')">Edit brief</button>
        <span v-if="provider" class="rounded-md bg-accent-soft px-2.5 py-1 text-xs font-semibold text-accent">
          {{ provider === 'mock' ? 'Mock' : 'Claude' }}
        </span>
      </div>
    </div>
    <textarea
      id="brief"
      ref="input"
      v-model="brief"
      :rows="hasDraft || generating ? 2 : 4"
      :readonly="dirty"
      aria-describedby="brief-count"
      :aria-invalid="tooLong"
      class="mx-3 my-3 block w-[calc(100%-1.5rem)] resize-y rounded-lg px-2 py-1 leading-7 placeholder:text-hint sm:mx-5 sm:w-[calc(100%-2.5rem)]"
      placeholder="For example, remind shoppers in Istanbul who added items to their cart but haven’t purchased in the last 30 days…"
    ></textarea>
    <div class="flex flex-wrap items-center justify-between gap-3 border-t border-line px-5 py-4 text-sm text-muted sm:px-7">
      <span id="brief-count">
        {{ countCharacters(brief) }} characters
        <span v-if="tooLong" role="alert" class="block text-danger">Shorten your brief to fit the request limit.</span>
      </span>
      <button type="submit" :disabled="generating || !brief.trim() || tooLong"
        class="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-indigo-600 px-5 py-3 font-semibold text-white shadow-sm transition-colors hover:bg-indigo-700 disabled:bg-accent-hover disabled:text-accent disabled:shadow-none sm:w-auto">
        <svg aria-hidden="true" viewBox="0 0 24 24" class="size-5" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linejoin="round" stroke-linecap="round">
          <path d="M10 3q1 8 8 9-7 1-8 9-1-8-8-9 7-1 8-9ZM19 2v6m-3-3h6m-2 11v4m-2-2h4" />
        </svg>
        {{ generating ? 'Generating…' : hasDraft ? 'Regenerate' : 'Generate campaign' }}
      </button>
    </div>
  </form>
</template>
