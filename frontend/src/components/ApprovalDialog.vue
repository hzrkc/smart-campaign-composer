<script setup lang="ts">
import { onMounted, ref } from 'vue'
import type { Audience, Draft } from '../types/campaign'
import ApprovalSummary from './ApprovalSummary.vue'

defineProps<{ review: { draft: Draft; audience: Audience } }>()
defineEmits<{ cancel: []; confirm: [] }>()
const dialog = ref<HTMLDialogElement>()
onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog ref="dialog" aria-labelledby="review-title" class="m-auto max-h-[90dvh] w-[min(46rem,94vw)] rounded-2xl border border-line bg-panel p-5 text-ink shadow-xl backdrop:bg-black/50 sm:p-7"
    @cancel.prevent="$emit('cancel')">
    <h2 id="review-title" class="text-xl font-semibold">Review campaign</h2>
    <ApprovalSummary :review="review" />
    <p class="mt-4 text-sm leading-6 text-muted">
      Check the offer and targeting. Approval freezes the audience and personalized messages and queues delivery jobs. Sending is not connected yet.
    </p>
    <div class="mt-5 flex flex-wrap justify-end gap-3 text-sm font-semibold">
      <button autofocus type="button" class="rounded-xl border border-line px-4 py-3 hover:bg-inset" @click="$emit('cancel')">Back to editing</button>
      <button type="button" class="rounded-xl bg-indigo-600 px-4 py-3 text-white hover:bg-indigo-700" @click="$emit('confirm')">Confirm approval</button>
    </div>
  </dialog>
</template>
