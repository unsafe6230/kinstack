<script setup lang="ts">
import type { AuditEntry } from "@/lib/contracts/audit";
import { icons } from "@/lib/icons";

defineProps<{ entry: AuditEntry }>();
const emit = defineEmits<{ view: [entry: AuditEntry] }>();
</script>

<template>
  <div class="flex justify-end">
    <UButton
      :icon="icons.eye"
      color="neutral"
      variant="ghost"
      size="xs"
      label="View details"
      :aria-label="`View details for audit entry ${entry.id}`"
      @click="emit('view', entry)" />
  </div>
</template>
