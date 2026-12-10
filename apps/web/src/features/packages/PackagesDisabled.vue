<script setup lang="ts">
import { IconPackages } from "@/icons";

import Alert from "@/components/ui/Alert.vue";
import Btn from "@/components/ui/Btn.vue";
import EmptyState from "@/components/ui/EmptyState.vue";

import { useServerSettings } from "@/composables/useServerSettings";
import { usePackagesStore } from "@/stores/packages";

const packages = usePackagesStore();
const server = useServerSettings();

async function enable() {
  if (await server.save({ packages_enabled: true })) await packages.load(true);
}
</script>

<template>
  <EmptyState
    title="Packages is turned off"
    text="Find the scripts of your repositories (npm, composer, artisan, cargo, make, …) and run them from here, with live output."
  >
    <template #icon><IconPackages class="size-5" /></template>
    <Alert tone="warn" class="text-left">
      Scripts run <b>on this machine, as the user DockDuck runs as</b>. That is
      more than Docker access: a script can do anything that user can. Turn this
      on only if you trust who can open this page.
    </Alert>
    <div class="flex items-center gap-2">
      <Btn variant="primary" :loading="server.saving.value" @click="enable"
        >Turn on Packages</Btn
      >
      <RouterLink
        to="/settings"
        class="text-[12.5px] text-accent-text hover:underline"
        >Open Settings</RouterLink
      >
    </div>
  </EmptyState>
</template>
