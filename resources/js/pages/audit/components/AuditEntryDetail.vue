<script setup lang="ts">
import { computed } from "vue";

import AppCellBadge from "@/components/cells/AppCellBadge.vue";
import AppCellTime from "@/components/cells/AppCellTime.vue";
import type { AuditEntry } from "@/lib/contracts/audit";
import { icons } from "@/lib/icons";

import { actionLabel, outcomeColor, outcomeLabel, statusColor } from "../columns";
import { formatAuditMetadata, formatAuditReason, formatAuditState, NOT_RECORDED } from "../detail";

const props = defineProps<{ entry: AuditEntry | null }>();
const open = defineModel<boolean>("open", { required: true });

const reason = computed(() => formatAuditReason(props.entry?.reason));
const beforeState = computed(() => formatAuditState(props.entry?.before_state));
const afterState = computed(() => formatAuditState(props.entry?.after_state));
const metadata = computed(() => formatAuditMetadata(props.entry?.metadata));
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="entry ? `Audit entry #${entry.id}` : 'Audit entry'"
    description="Request context and recorded changes."
    :ui="{ content: 'sm:max-w-lg' }">
    <template #body>
      <div v-if="entry" class="space-y-6">
        <section class="space-y-3" aria-labelledby="audit-detail-request">
          <h3 id="audit-detail-request" class="text-muted text-xs font-semibold tracking-wide uppercase">
            Request context
          </h3>
          <dl class="grid gap-3 text-sm sm:grid-cols-2">
            <div class="min-w-0">
              <dt class="text-muted text-xs">Actor</dt>
              <dd class="text-highlighted font-medium break-all">{{ entry.actor_key || "anonymous" }}</dd>
            </div>
            <div class="min-w-0">
              <dt class="text-muted text-xs">Request ID</dt>
              <dd class="text-toned font-mono text-xs break-all">{{ entry.request_id || NOT_RECORDED }}</dd>
            </div>
            <div class="min-w-0">
              <dt class="text-muted text-xs">Time</dt>
              <dd><AppCellTime :value="entry.occurred_at" inline /></dd>
            </div>
            <div class="min-w-0">
              <dt class="text-muted text-xs">Action</dt>
              <dd><AppCellBadge :label="actionLabel(entry.action)" /></dd>
            </div>
            <div class="min-w-0">
              <dt class="text-muted text-xs">Resource</dt>
              <dd class="text-toned font-mono text-xs break-all">{{ entry.resource || NOT_RECORDED }}</dd>
            </div>
            <div class="min-w-0">
              <dt class="text-muted text-xs">Method</dt>
              <dd class="text-toned font-mono text-xs">{{ entry.method || NOT_RECORDED }}</dd>
            </div>
            <div class="min-w-0">
              <dt class="text-muted text-xs">Status</dt>
              <dd>
                <AppCellBadge :color="statusColor(entry.status)" :label="String(entry.status || '-')" />
              </dd>
            </div>
            <div class="min-w-0">
              <dt class="text-muted text-xs">Outcome</dt>
              <dd>
                <AppCellBadge :color="outcomeColor(entry.outcome)" :label="outcomeLabel(entry.outcome)" />
              </dd>
            </div>
          </dl>
        </section>

        <USeparator />

        <section class="space-y-2" aria-labelledby="audit-detail-reason">
          <h3 id="audit-detail-reason" class="text-muted text-xs font-semibold tracking-wide uppercase">Reason</h3>
          <p class="text-toned text-sm break-words" :class="{ 'text-muted italic': reason === NOT_RECORDED }">
            {{ reason }}
          </p>
        </section>

        <USeparator />

        <section class="space-y-4" aria-labelledby="audit-detail-states">
          <h3 id="audit-detail-states" class="text-muted text-xs font-semibold tracking-wide uppercase">
            State changes
          </h3>
          <div class="space-y-2">
            <p class="text-toned text-xs font-medium">Before state</p>
            <pre
              class="border-default bg-elevated/50 overflow-x-auto rounded-md border p-3 font-mono text-xs break-words whitespace-pre-wrap"
              :class="{ 'text-muted italic': beforeState === NOT_RECORDED }"
              >{{ beforeState }}</pre>
          </div>
          <div class="space-y-2">
            <p class="text-toned text-xs font-medium">After state</p>
            <pre
              class="border-default bg-elevated/50 overflow-x-auto rounded-md border p-3 font-mono text-xs break-words whitespace-pre-wrap"
              :class="{ 'text-muted italic': afterState === NOT_RECORDED }"
              >{{ afterState }}</pre>
          </div>
        </section>

        <USeparator />

        <section class="space-y-2" aria-labelledby="audit-detail-metadata">
          <h3 id="audit-detail-metadata" class="text-muted text-xs font-semibold tracking-wide uppercase">Metadata</h3>
          <dl v-if="metadata.length > 0" class="divide-default border-default divide-y rounded-md border text-sm">
            <div v-for="item in metadata" :key="item.key" class="flex flex-wrap justify-between gap-2 px-3 py-2">
              <dt class="text-muted font-mono text-xs">{{ item.key }}</dt>
              <dd class="text-toned font-mono text-xs break-all">{{ item.value || NOT_RECORDED }}</dd>
            </div>
          </dl>
          <p v-else class="text-muted text-sm italic">{{ NOT_RECORDED }}</p>
        </section>
      </div>
    </template>
    <template #footer>
      <div class="flex justify-end">
        <UButton color="neutral" variant="outline" :icon="icons.close" label="Close" @click="open = false" />
      </div>
    </template>
  </USlideover>
</template>
