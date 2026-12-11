<script setup lang="ts">
import Switch from "@/components/ui/Switch.vue";

import type { ServerSettings } from "@/api/types";
import { useGitStore } from "@/stores/git";

import SettingsRow from "./SettingsRow.vue";
import SettingsSection from "./SettingsSection.vue";

const props = defineProps<{
  settings: ServerSettings;
  save: (patch: { git_write_enabled: boolean }) => Promise<boolean>;
}>();

const git = useGitStore();

async function toggle(on: boolean) {
  if (
    !on &&
    !window.confirm(
      "Turn changes off? A commit that is running now (its hooks included) is stopped.",
    )
  )
    return;
  if (await props.save({ git_write_enabled: on })) void git.load(true);
}
</script>

<template>
  <SettingsSection
    id="git"
    title="Git"
    hint="Saved on the server. Reading your repositories is always on and never changes them."
  >
    <SettingsRow
      label="Allow changes to repositories"
      hint="Stage, discard and commit from DockDuck. Git runs as the user DockDuck runs as, with that user’s config, hooks and ssh keys. Off by default."
    >
      <Switch
        label="Allow changes to repositories"
        :model-value="settings.git_write_enabled"
        @update:model-value="toggle"
      />
    </SettingsRow>
  </SettingsSection>
</template>
