<script setup lang="ts">
defineProps<{ canApprove: boolean; reason: string }>()
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-line bg-panel p-5 shadow-sm sm:px-7">
    <div role="status">
      <p class="text-sm font-semibold" :class="canApprove ? 'text-accent' : 'text-muted'">
        {{ canApprove ? 'Ready for approval' : 'Approval locked' }}
      </p>
      <p id="approval-help" class="mt-1 text-xs leading-5 text-muted">
        {{ reason || 'Review the audience and offer. Approval is unavailable in this preview.' }}
      </p>
    </div>
    <button type="button" disabled aria-describedby="approval-help"
      class="cursor-not-allowed rounded-xl bg-inset px-5 py-3 text-sm font-semibold text-muted">
      Approve campaign
    </button>
  </div>
</template>
