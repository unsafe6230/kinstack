<script setup lang="ts">
/**
 * Every validation message in one place. A failed submit otherwise leaves the
 * reader hunting for the one field that turned red somewhere in a long form,
 * and a screen reader gets no announcement at all. Focusing the first invalid
 * control here keeps every form that renders the summary consistent.
 */
import { nextTick, watch } from "vue";
import { useI18n } from "vue-i18n";

import { type FieldError, focusFirstInvalid } from "@/lib/form-errors";
import { prefersReducedMotion } from "@/lib/motion";

const props = defineProps<{ errors: FieldError[] }>();

const { t } = useI18n();

function reducedMotion(): boolean {
  return typeof window === "undefined" ? false : prefersReducedMotion(window);
}

function jumpTo(error: FieldError) {
  if (typeof document === "undefined") {
    return;
  }
  focusFirstInvalid(document, [error], "field-", reducedMotion());
}

watch(
  () => props.errors,
  async (errors) => {
    if (errors.length === 0) {
      return;
    }
    await nextTick();
    if (typeof document === "undefined") {
      return;
    }
    focusFirstInvalid(document, errors, "field-", reducedMotion());
  },
  { immediate: true },
);
</script>

<template>
  <div v-if="props.errors.length > 0" role="alert" class="border-error/40 bg-error/5 rounded-lg border p-3">
    <h2 class="text-error text-sm font-semibold">
      {{ t("components.appFormErrorSummary.title", props.errors.length) }}
    </h2>
    <ul class="mt-2 space-y-1">
      <li v-for="(error, index) in props.errors" :key="`${error.field}-${index}`">
        <UButton type="button" color="error" variant="link" size="sm" class="text-left" @click="jumpTo(error)">
          <span class="font-medium">{{ error.label || error.field }}</span>: {{ error.message }}
        </UButton>
      </li>
    </ul>
  </div>
</template>
