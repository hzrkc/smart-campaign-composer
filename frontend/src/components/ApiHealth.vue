<script setup lang="ts">
import { useApiHealth } from '../composables/useApiHealth'

const { status, failedServices, check } = useApiHealth()
</script>

<template>
  <button
    type="button"
    class="inline-flex items-center gap-2 rounded-full border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50"
    title="Check API connection"
    :disabled="status === 'checking'"
    @click="check()"
  >
    <span class="size-2 rounded-full" :class="{
      'bg-emerald-500': status === 'online',
      'bg-amber-500': status === 'checking',
      'bg-rose-500': status === 'unavailable',
    }"></span>
    <span role="status">
      API {{ status }}
      <span v-if="status === 'unavailable' && failedServices.length" class="block text-rose-700">
        {{ failedServices.join(', ') }}
      </span>
    </span>
    <svg aria-hidden="true" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
      <path d="M20 11a8 8 0 1 0-2 6M20 5v6h-6" />
    </svg>
  </button>
</template>
