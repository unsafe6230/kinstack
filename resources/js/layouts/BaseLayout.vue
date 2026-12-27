<script setup lang="ts">
import { en as uiEn } from "@nuxt/ui/locale";
import { useI18n } from "vue-i18n";

import AppFlashToaster from "@/components/AppFlashToaster.vue";
import AppUpdatePrompt from "@/components/AppUpdatePrompt.vue";

const { t } = useI18n();
</script>

<template>
  <UApp :locale="uiEn" :toaster="{ position: 'top-center' }">
    <a
      href="#main-content"
      class="bg-default text-highlighted ring-default sr-only rounded-md text-sm font-medium shadow-lg ring focus:not-sr-only focus:absolute focus:top-20 focus:left-4 focus:z-[60] focus:px-3 focus:py-2">
      {{ t("shell.auth.skipToContent") }}
    </a>
    <div id="route-announcer" role="status" aria-live="polite" aria-atomic="true" class="sr-only" />
    <AppFlashToaster />
    <AppUpdatePrompt />
    <slot />
  </UApp>
</template>
