<script setup lang="ts">
import { useCampaignEditor } from '../composables/useCampaignEditor'
import ApprovalBar from './ApprovalBar.vue'
import AudiencePreview from './AudiencePreview.vue'
import BriefEditor from './BriefEditor.vue'
import ContentEditor from './ContentEditor.vue'
import RegenerateDialog from './RegenerateDialog.vue'

const {
  brief, generation, generating, provider, partial, draft, preview, validation,
  dirty, confirmation, canApprove, lockReason, submit, confirm, edit, refresh, retryValidation,
} = useCampaignEditor()
</script>

<template>
  <div class="space-y-5">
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
    <ApprovalBar v-if="draft || generating" :can-approve="canApprove" :reason="lockReason" />
    <p class="text-center text-xs leading-5 text-muted">
      Preview only. No messages will be sent. If Claude is enabled, generation sends your brief to Anthropic.
    </p>
  </div>
  <RegenerateDialog v-if="confirmation" :action="confirmation" @cancel="confirmation = undefined" @confirm="confirm" />
</template>
