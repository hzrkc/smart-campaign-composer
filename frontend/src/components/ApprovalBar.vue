<script setup lang="ts">
import type { Approval } from '../composables/useApproval'

defineProps<{ canApprove: boolean; reason: string; status: Approval['status'] }>()
defineEmits<{ review: []; retry: []; refresh: [] }>()
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-line bg-panel p-5 shadow-sm sm:px-7">
    <div class="min-w-48 flex-1" role="status">
      <p v-if="status === 'submitting'" class="text-sm font-semibold">Saving approval…</p>
      <p v-else-if="status === 'uncertain'" class="text-sm text-warning">
        Approval could not be confirmed. Retry here with the same request before leaving this page.
      </p>
      <template v-else>
        <p class="text-sm font-semibold" :class="canApprove ? 'text-accent' : 'text-muted'">
          {{ canApprove ? 'Ready for approval' : 'Approval locked' }}
        </p>
        <p id="approval-help" class="mt-1 text-xs leading-5 text-muted">
          {{ reason || 'Review the audience and offer before confirming.' }}
        </p>
      </template>
    </div>
    <button v-if="status === 'uncertain'" type="button" class="rounded-xl bg-indigo-600 px-5 py-3 text-sm font-semibold text-white hover:bg-indigo-700" @click="$emit('retry')">
      Retry approval
    </button>
    <button v-else-if="status === 'changed' || status === 'rejected'" type="button"
      class="rounded-xl bg-accent-soft px-5 py-3 text-sm font-semibold text-accent hover:bg-accent-hover" @click="$emit('refresh')">
      Refresh audience
    </button>
    <button v-else type="button" :disabled="!canApprove" aria-describedby="approval-help" @click="$emit('review')"
      class="rounded-xl bg-indigo-600 px-5 py-3 text-sm font-semibold text-white enabled:hover:bg-indigo-700 disabled:cursor-not-allowed disabled:bg-inset disabled:text-muted">
      Approve campaign
    </button>
  </div>
</template>
