<script setup lang="ts">
import { onMounted, ref } from 'vue'

defineProps<{ action: 'regenerate' | 'brief' }>()
defineEmits<{ cancel: []; confirm: [] }>()
const dialog = ref<HTMLDialogElement>()
onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog ref="dialog" aria-labelledby="confirm-title" aria-describedby="confirm-copy"
    class="m-auto w-[min(26rem,90vw)] rounded-2xl border border-line bg-panel p-6 text-ink shadow-xl backdrop:bg-black/50"
    @cancel.prevent="$emit('cancel')">
    <h2 id="confirm-title" class="text-lg font-semibold">
      {{ action === 'brief' ? 'Discard your draft?' : 'Replace your edits?' }}
    </h2>
    <p id="confirm-copy" class="mt-2 text-sm leading-6 text-muted">
      {{ action === 'brief' ? 'Editing the brief clears the current audience and all message edits.'
        : 'A new draft will replace your edited messages. If generation fails, we’ll keep your edits.' }}
    </p>
    <div class="mt-6 flex flex-wrap justify-end gap-3 text-sm font-semibold">
      <button autofocus type="button" class="rounded-lg border border-line px-4 py-2 hover:bg-inset" @click="$emit('cancel')">Keep editing</button>
      <button type="button" class="rounded-lg bg-indigo-600 px-4 py-2 text-white hover:bg-indigo-700" @click="$emit('confirm')">
        {{ action === 'brief' ? 'Discard and edit brief' : 'Regenerate' }}
      </button>
    </div>
  </dialog>
</template>
