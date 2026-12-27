import { computed, ref, shallowRef, watch } from 'vue'
import type { Copy, Draft, Provider } from '../types/campaign'
import { useApproval } from './useApproval'
import { useAudiencePreview } from './useAudiencePreview'
import { useContentValidation } from './useContentValidation'
import { useDraftGeneration } from './useDraftGeneration'

export function useCampaignEditor() {
  const brief = ref('')
  const { state: approval, locked, review, confirm: approve, cancel: cancelApproval, retry: retryApproval, reset: resetApproval } = useApproval()
  const { state: generation, provider, partial, generate, reset } = useDraftGeneration()
  const { state: preview, load, reset: clearPreview } = useAudiencePreview()
  const { state: validation, check, reset: clearValidation } = useContentValidation()
  const generating = computed(() => generation.value.status === 'loading')
  const draft = shallowRef<Draft>()
  const original = shallowRef<Draft>()
  const source = ref<Provider>()
  const confirmation = ref<'brief' | 'regenerate'>()
  const dirty = computed(() => !!draft.value && !!original.value &&
    (draft.value.sms !== original.value.sms || draft.value.email_subject !== original.value.email_subject ||
      draft.value.email_body !== original.value.email_body))

  function discard() {
    resetApproval()
    confirmation.value = undefined
    original.value = draft.value = undefined
    source.value = undefined
    reset()
  }

  function refresh() {
    if (locked.value || generating.value || !draft.value) return
    resetApproval()
    void load(draft.value.segment)
    check(draft.value)
  }

  // Keep the previous draft untouched while its replacement streams.
  watch(brief, discard, { flush: 'sync' })
  watch(generation, result => {
    if (result.status === 'idle' || result.status === 'loading') {
      resetApproval()
      clearPreview()
      clearValidation()
      return
    }
    if (result.status === 'complete') {
      const { segment, sms, email_subject, email_body } = result.draft
      original.value = draft.value = { segment, sms, email_subject, email_body }
      source.value = provider.value
    }
    // A failed regeneration restores the previous version and rechecks both APIs.
    refresh()
  }, { flush: 'sync' })

  function submit() {
    if (locked.value || generating.value || confirmation.value) return
    if (dirty.value) confirmation.value = 'regenerate'
    else void generate(brief.value)
  }

  function confirm() {
    if (confirmation.value === 'brief') discard()
    else if (confirmation.value === 'regenerate') {
      confirmation.value = undefined
      void generate(brief.value)
    }
  }

  function edit(field: keyof Copy, text: string) {
    if (locked.value || !draft.value || generating.value || confirmation.value) return
    // Each object is an immutable revision, even if the user retypes an earlier value.
    draft.value = { ...draft.value, [field]: text }
    check(draft.value, true)
  }

  function retryValidation() {
    if (!locked.value && draft.value && !generating.value) check(draft.value)
  }

  const lockReason = computed(() => {
    const current = draft.value
    const audience = preview.value
    const result = validation.value
    if (approval.value.status === 'changed') return 'The audience changed. Refresh and review the new audience before approving.'
    if (approval.value.status === 'rejected') return 'Approval was rejected. Refresh the audience and check the messages again.'
    if (approval.value.status === 'conflict') return 'This approval key belongs to another request. Review existing approvals before trying again.'
    if (locked.value) return 'Review in progress.'
    if (!current || generating.value || confirmation.value) return 'Waiting for a confirmed draft.'
    if (result.status === 'too_large') return 'Shorten the content to fit the 64 KiB request limit.'
    if (!current.sms.trim() || !current.email_subject.trim() || !current.email_body.trim() ||
      result.status === 'invalid') return 'Resolve the highlighted content issues.'
    if (audience.status === 'error') return 'Retry the audience preview.'
    if (audience.status !== 'ready') return 'Checking audience reach…'
    if (!audience.audience.total_planned_messages) return 'No reachable recipients.'
    if (result.status === 'error') return 'Content validation is unavailable.'
    if (result.status !== 'valid' || result.checked !== current) return 'Checking personalized messages…'
    if (result.report.sms.reachable !== audience.audience.sms_reachable ||
      result.report.email.reachable !== audience.audience.email_reachable) {
      return 'Audience reach changed. Refresh the audience to check again.'
    }
    if (typeof globalThis.crypto?.randomUUID !== 'function') {
      return 'Approval requires a modern browser on localhost, 127.0.0.1 or HTTPS.'
    }
    return ''
  })
  const canApprove = computed(() => !lockReason.value)
  function reviewApproval() {
    if (canApprove.value && draft.value && preview.value.status === 'ready') {
      review(draft.value, preview.value.audience)
    }
  }
  const visibleProvider = computed(() => draft.value && !generating.value ? source.value : provider.value)

  return {
    brief, generation, generating, provider: visibleProvider, partial, draft, preview, validation,
    approval, locked, reviewApproval, approve, cancelApproval, retryApproval,
    dirty, confirmation, canApprove, lockReason, submit, confirm, edit, refresh, retryValidation,
  }
}
