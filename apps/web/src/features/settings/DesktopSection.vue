<script setup lang="ts">
import { onMounted, ref } from "vue";

import { toast } from "vue-sonner";

import Alert from "@/components/ui/Alert.vue";
import Switch from "@/components/ui/Switch.vue";

import { desktopApi } from "@/api/about";
import { errorMessage } from "@/api/client";

import SettingsRow from "./SettingsRow.vue";
import SettingsSection from "./SettingsSection.vue";

const autostart = ref(false);
const loaded = ref(false);
const saving = ref(false);
const error = ref("");

onMounted(async () => {
  try {
    autostart.value = (await desktopApi.get()).autostart;
    loaded.value = true;
  } catch (e) {
    error.value = errorMessage(e);
  }
});

/** The entry on disk is the truth: whatever the server answers is what the switch shows. */
async function toggle(on: boolean) {
  saving.value = true;
  try {
    autostart.value = (await desktopApi.update({ autostart: on })).autostart;
  } catch (e) {
    toast.error("Couldn’t change start at login", {
      description: errorMessage(e),
    });
    try {
      autostart.value = (await desktopApi.get()).autostart;
    } catch {
      /* keep what we had */
    }
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <SettingsSection
    title="Desktop"
    hint="Only in the desktop app. Stored in your desktop session, not in DockDuck."
  >
    <div v-if="error" class="px-3.5 py-3">
      <Alert tone="err">{{ error }}</Alert>
    </div>
    <SettingsRow
      v-else
      label="Start DockDuck when I log in"
      hint="Off until you turn it on. It starts quietly in the tray (no window); click the tray icon to open it."
    >
      <Switch
        :model-value="autostart"
        label="Start DockDuck when I log in"
        :disabled="!loaded || saving"
        @update:model-value="toggle"
      />
    </SettingsRow>
  </SettingsSection>
</template>
