<script setup lang="ts">
import { useCampaignEditor } from '../composables/useCampaignEditor'
import ApprovalDialog from './ApprovalDialog.vue'
import { watch } from 'vue'
import CampaignDashboard from './CampaignDashboard.vue'
import ApprovalBar from './ApprovalBar.vue'
import AudiencePreview from './AudiencePreview.vue'
import BriefEditor from './BriefEditor.vue'
import ContentEditor from './ContentEditor.vue'
import RegenerateDialog from './RegenerateDialog.vue'

const {
  brief, generation, generating, provider, partial, draft, preview, validation,
  approval, locked, reviewApproval, approve, cancelApproval, retryApproval,
  dirty, confirmation, canApprove, lockReason, submit, confirm, edit, refresh, retryValidation,
} = useCampaignEditor()

const emit = defineEmits<{ approved: [id: string] }>()
watch(approval, state => {
  if (state.status === 'approved') emit('approved', state.receipt.campaign_id)
})
</script>

<template>
  <CampaignDashboard v-if="approval.status === 'approved'" :id="approval.receipt.campaign_id" approved />
  <div v-else class="space-y-5">
    <div>
      <h1 class="text-4xl font-semibold tracking-tight sm:text-5xl">New campaign</h1>
      <p class="mt-3 mb-6 text-base leading-6 text-muted">
        Describe your audience, offer and tone. Review your reach and edit the SMS and email copy.
      </p>
    </div>
    <fieldset :disabled="locked" class="min-w-0 space-y-5">
      <BriefEditor v-model="brief" :generating="generating" :has-draft="!!draft" :dirty="dirty"
        :provider="provider" @generate="submit" @edit-brief="confirmation = 'brief'" />

      <div v-if="generation.status === 'needs_clarification' || generation.status === 'error'" role="alert"
        class="rounded-2xl border p-5 sm:px-7" :class="generation.status === 'needs_clarification'
          ? 'border-warning-line bg-warning-soft text-warning' : 'border-danger-line bg-danger-soft text-danger'">
        <h2 class="font-semibold">{{ generation.status === 'needs_clarification' ? 'Clarify your audience' : 'Campaign not generated' }}</h2>
        <p class="mt-1 text-sm leading-6">{{ generation.message }}</p>
        <p v-if="draft" class="mt-1 text-sm font-semibold">Your previous draft has been restored.</p>
      </div>

      <ContentEditor v-if="generating || draft" :copy="generating ? partial : draft ?? {}" :streaming="generating"
        :dirty="dirty" :validation="validation" @edit="edit" @retry="retryValidation" />
      <div v-if="generating || draft || generation.status === 'idle'" aria-live="polite">
        <AudiencePreview :preview="preview" :generating="generating" @refresh="refresh" />
      </div>
    </fieldset>
    <ApprovalBar v-if="draft || generating" :can-approve="canApprove" :reason="lockReason" :status="approval.status"
      @review="reviewApproval" @retry="retryApproval" @refresh="refresh" />
    <p class="text-center text-xs leading-5 text-muted">
      Delivery is simulated locally. If Claude is enabled, generation sends your brief to Anthropic.
    </p>
  </div>
  <ApprovalDialog v-if="approval.status === 'review'" :review="approval.review" :expired="approval.expired" @cancel="cancelApproval" @confirm="approve" />
  <RegenerateDialog v-if="confirmation" :action="confirmation" @cancel="confirmation = undefined" @confirm="confirm" />
</template>
