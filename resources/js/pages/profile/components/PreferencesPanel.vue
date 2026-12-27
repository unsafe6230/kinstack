<script setup lang="ts">
import { computed } from "vue";

import AppFormErrorSummary from "@/components/AppFormErrorSummary.vue";
import { attachLabels, normaliseErrors } from "@/lib/form-errors";
import { icons } from "@/lib/icons";
import { previewNotificationSound } from "@/lib/sound";

import type { PreferencesForm, SelectOption, ThemeOption } from "../types";

const props = defineProps<{
  preferencesForm: PreferencesForm;
  themeOptions: ThemeOption[];
  rowsPerPageOptions: SelectOption[];
  fieldError: (field: string, local?: Record<string, unknown>) => string | undefined;
  submitPreferences: () => void;
}>();

const summaryErrors = computed(() => {
  const bag: Record<string, string> = {};
  for (const field of ["theme", "page_size"]) {
    const message = props.fieldError(field, props.preferencesForm.errors);
    if (message) {
      bag[field] = message;
    }
  }
  return attachLabels(normaliseErrors(bag), { theme: "Display theme", page_size: "Rows per page" });
});

function previewSound(enabled: boolean) {
  if (enabled) {
    previewNotificationSound("info");
  }
}
</script>

<template>
  <div class="max-w-2xl">
    <UCard>
      <h2 class="text-highlighted text-sm font-semibold">Personalization</h2>
      <form class="mt-4 space-y-4" @submit.prevent="submitPreferences">
        <AppFormErrorSummary :errors="summaryErrors" />
        <UFormField
          label="Display theme"
          description="Applies across all devices after saving."
          :error="fieldError('theme', preferencesForm.errors)">
          <USelect v-model="preferencesForm.theme" data-field="theme" :items="themeOptions" class="w-full" />
        </UFormField>

        <UFormField
          label="Rows per page"
          description="Default page size when a list opens."
          :error="fieldError('page_size', preferencesForm.errors)">
          <USelect
            data-field="page_size"
            :model-value="String(preferencesForm.page_size)"
            :items="rowsPerPageOptions"
            class="w-full"
            aria-label="Rows per page"
            @update:model-value="(value: unknown) => (preferencesForm.page_size = Number(value))" />
        </UFormField>

        <UFormField label="Notification sound">
          <USwitch
            v-model="preferencesForm.sound_enabled"
            label="Play a chime when a notification appears"
            description="A preview plays when enabled."
            @update:model-value="previewSound" />
        </UFormField>

        <div class="flex justify-end">
          <UButton
            type="submit"
            color="primary"
            label="Save preferences"
            :icon="icons.check"
            :loading="preferencesForm.processing" />
        </div>
      </form>
    </UCard>
  </div>
</template>
