<script setup lang="ts">
import { Head, useForm } from "@inertiajs/vue3";
import type { AuthFormField, FormSubmitEvent } from "@nuxt/ui";
import { computed } from "vue";

import AppFormErrorSummary from "@/components/AppFormErrorSummary.vue";
import AuthLayout from "@/layouts/AuthLayout.vue";
import BaseLayout from "@/layouts/BaseLayout.vue";
import { forgotPasswordPageSchema } from "@/lib/contracts/pages";
import { attachLabels, normaliseErrors, withoutGeneralErrors } from "@/lib/form-errors";
import { icons } from "@/lib/icons";
import { usePageSchema } from "@/lib/page-props";

const { notice } = usePageSchema(forgotPasswordPageSchema);

defineOptions({
  layout: [
    BaseLayout,
    [AuthLayout, { title: "Forgot password", subtitle: "We will send a reset link to your email." }],
  ],
});

const form = useForm({ email: "" });

type Field = AuthFormField & { "data-field"?: string };

const fieldErrors = computed(() =>
  attachLabels(normaliseErrors(withoutGeneralErrors(form.errors)), { email: "Email" }),
);

const fields = computed<Field[]>(() => [
  {
    name: "email",
    id: "field-email",
    "data-field": "email",
    type: "email",
    label: "Email",
    placeholder: "name@example.com",
    icon: icons.mail,
    autocomplete: "email",
    required: true,
    size: "lg",
    error: form.errors.email,
  },
]);

function submit(payload: FormSubmitEvent<Record<string, unknown>>) {
  form.email = String(payload.data.email ?? "");
  form.post("/login/forgot");
}
</script>

<template>
  <Head title="Forgot password" />
  <div class="space-y-4">
    <UAlert v-if="notice" color="success" variant="subtle" :icon="icons.markRead" :title="notice" />
    <AppFormErrorSummary :errors="fieldErrors" />

    <UAuthForm
      :fields="fields"
      :submit="{
        label: form.processing ? 'Sending…' : 'Send reset link',
        color: 'primary',
        block: true,
        size: 'lg',
        loading: form.processing,
      }"
      @submit="submit" />

    <UButton to="/login" label="Back to sign in" color="neutral" variant="ghost" size="lg" block />
  </div>
</template>
