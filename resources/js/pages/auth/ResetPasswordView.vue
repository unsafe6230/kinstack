<script setup lang="ts">
import { Head, useForm } from "@inertiajs/vue3";
import type { AuthFormField, FormSubmitEvent } from "@nuxt/ui";
import { computed } from "vue";

import AppFormErrorSummary from "@/components/AppFormErrorSummary.vue";
import AuthLayout from "@/layouts/AuthLayout.vue";
import BaseLayout from "@/layouts/BaseLayout.vue";
import { resetPasswordPageSchema } from "@/lib/contracts/pages";
import { attachLabels, normaliseErrors, withoutGeneralErrors } from "@/lib/form-errors";
import { icons } from "@/lib/icons";
import { usePageSchema } from "@/lib/page-props";

defineOptions({
  layout: [BaseLayout, [AuthLayout, { title: "Reset password", subtitle: "Set a new password for your account." }]],
});

const props = usePageSchema(resetPasswordPageSchema);

const form = useForm({ new_password: "", confirm_password: "" });

type Field = AuthFormField & { "data-field"?: string };

const fieldErrors = computed(() =>
  attachLabels(normaliseErrors(withoutGeneralErrors(form.errors)), {
    new_password: "New password",
    confirm_password: "Confirm new password",
  }),
);

const fields = computed<Field[]>(() => [
  {
    name: "new_password",
    id: "field-new_password",
    "data-field": "new_password",
    type: "password",
    label: "New password",
    placeholder: "At least 8 characters",
    autocomplete: "new-password",
    required: true,
    size: "lg",
    error: form.errors.new_password,
  },
  {
    name: "confirm_password",
    id: "field-confirm_password",
    "data-field": "confirm_password",
    type: "password",
    label: "Confirm new password",
    placeholder: "Confirm new password",
    autocomplete: "new-password",
    required: true,
    size: "lg",
    error: form.errors.confirm_password,
  },
]);

function submit(payload: FormSubmitEvent<Record<string, unknown>>) {
  form.new_password = String(payload.data.new_password ?? "");
  form.confirm_password = String(payload.data.confirm_password ?? "");
  form.post(`/login/reset/${props.token ?? ""}`);
}
</script>

<template>
  <Head title="Reset password" />
  <div class="space-y-4">
    <template v-if="props.done">
      <UAlert
        color="success"
        variant="subtle"
        :icon="icons.shieldCheck"
        title="Password changed successfully"
        description="You can now sign in with your new password." />
      <UButton to="/login" color="primary" size="lg" block label="Sign in" />
    </template>

    <template v-else>
      <AppFormErrorSummary :errors="fieldErrors" />
      <UAuthForm
        :fields="fields"
        :submit="{
          label: form.processing ? 'Saving…' : 'Save password',
          color: 'primary',
          block: true,
          size: 'lg',
          loading: form.processing,
        }"
        @submit="submit" />

      <UButton to="/login" label="Back to sign in" color="neutral" variant="ghost" size="lg" block />
    </template>
  </div>
</template>
