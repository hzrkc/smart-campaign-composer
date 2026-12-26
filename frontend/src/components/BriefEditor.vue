<script setup lang="ts">
import { ref } from 'vue'
import { countCharacters } from '../content'

const brief = ref('')
const input = ref<HTMLTextAreaElement>()
const example = "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun."

function loadExample() {
  brief.value = example
  input.value?.focus()
}
</script>

<template>
  <section class="rounded-2xl border border-slate-200 bg-white shadow-sm">
    <div class="flex items-center justify-between gap-2 px-5 pt-5 sm:px-7">
      <label for="brief" class="font-semibold tracking-tight">Campaign brief</label>
      <button
        v-if="!brief"
        type="button"
        class="rounded-lg bg-indigo-50 px-3 py-2 text-sm font-medium text-indigo-700 hover:bg-indigo-100"
        @click="loadExample"
      >Try Turkish example</button>
      <span v-else class="py-2 text-sm text-slate-500">Local draft</span>
    </div>
    <textarea
      id="brief"
      ref="input"
      v-model="brief"
      rows="6"
      class="mx-3 my-4 block w-[calc(100%-1.5rem)] resize-y rounded-lg px-2 py-2 leading-7 placeholder:text-slate-400 sm:mx-5 sm:w-[calc(100%-2.5rem)]"
      placeholder="Write a short, friendly reminder for shoppers in Istanbul who left items in their cart…"
    ></textarea>
    <div class="flex flex-wrap items-center justify-between gap-3 border-t border-slate-100 px-5 py-4 text-sm text-slate-500 sm:px-7">
      <span>SMS &amp; email</span>
      <span>{{ countCharacters(brief) }} characters</span>
    </div>
  </section>
  <p class="mt-4 text-sm leading-6 text-slate-500">
    Draft only. Your text stays in this tab and clears on refresh. Generation and sending are not available yet.
  </p>
</template>
