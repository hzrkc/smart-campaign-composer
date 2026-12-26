<script setup lang="ts">
import { useCampaignEditor } from '../composables/useCampaignEditor'
import ApprovalDialog from './ApprovalDialog.vue'
import ApprovalSummary from './ApprovalSummary.vue'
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
</script>

<template>
  <section v-if="approval.status === 'approved'" class="rounded-2xl border border-line bg-panel p-5 shadow-sm sm:p-7">
    <div role="status">
      <h1 class="text-3xl font-semibold tracking-tight text-accent">Campaign approved</h1>
      <p class="mt-2 text-sm text-muted">Campaign ID <code class="wrap-anywhere">{{ approval.receipt.campaign_id }}</code></p>
      <p class="mt-1 text-sm text-muted">
        {{ approval.review.audience.total_planned_messages }} messages queued. Sending is not connected yet.
      </p>
    </div>
    <ApprovalSummary :review="approval.review" />
    <a href="/" class="mt-5 inline-block rounded-xl bg-accent-soft px-4 py-3 text-sm font-semibold text-accent hover:bg-accent-hover">Create another campaign</a>
  </section>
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
      Approval queues messages locally. No messages will be sent. If Claude is enabled, generation sends your brief to Anthropic.
    </p>
  </div>
  <ApprovalDialog v-if="approval.status === 'review'" :review="approval.review" @cancel="cancelApproval" @confirm="approve" />
  <RegenerateDialog v-if="confirmation" :action="confirmation" @cancel="confirmation = undefined" @confirm="confirm" />
</template>
