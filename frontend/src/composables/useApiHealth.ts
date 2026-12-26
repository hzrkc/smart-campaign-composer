import { onMounted, onUnmounted, ref } from 'vue'

export function useApiHealth() {
  const status = ref<'checking' | 'online' | 'unavailable'>('checking')
  const failedServices = ref<string[]>([])
  let pending: AbortController | undefined
  let interval: ReturnType<typeof setInterval>

  async function check(background = false) {
    if (pending) return
    const controller = new AbortController()
    pending = controller
    const timeout = setTimeout(() => controller.abort(), 3000)
    if (!background) status.value = 'checking'
    try {
      const response = await fetch('/api/health', { signal: controller.signal })
      const data = await response.json()
      const { postgres, redis } = data?.checks ?? {}
      const healthy = response.ok && data?.status === 'ok' && postgres === true && redis === true
      status.value = healthy ? 'online' : 'unavailable'
      failedServices.value = []
      if (postgres === false) failedServices.value.push('PostgreSQL')
      if (redis === false) failedServices.value.push('Redis')
    } catch {
      status.value = 'unavailable'
      failedServices.value = []
    } finally {
      clearTimeout(timeout)
      pending = undefined
    }
  }

  onMounted(() => {
    void check()
    interval = setInterval(() => void check(true), 10_000)
  })
  onUnmounted(() => {
    clearInterval(interval)
    pending?.abort()
  })
  return { status, failedServices, check }
}
