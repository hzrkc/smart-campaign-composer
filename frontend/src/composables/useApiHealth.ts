import { onMounted, onUnmounted, ref } from 'vue'

export function useApiHealth() {
  const status = ref<'checking' | 'online' | 'unavailable'>('checking')
  let pending: AbortController | undefined

  async function check() {
    if (pending) return
    pending = new AbortController()
    const timeout = setTimeout(() => pending?.abort(), 5000)
    status.value = 'checking'
    try {
      const response = await fetch('/api/health', { signal: pending.signal })
      const healthy = response.ok && (await response.json())?.status === 'ok'
      status.value = healthy ? 'online' : 'unavailable'
    } catch {
      status.value = 'unavailable'
    } finally {
      clearTimeout(timeout)
      pending = undefined
    }
  }

  onMounted(check)
  onUnmounted(() => pending?.abort())
  return { status, check }
}
