<script setup lang="ts">
import { computed, watch } from "vue";

import Alert from "@/components/ui/Alert.vue";
import Switch from "@/components/ui/Switch.vue";

import type { ServerSettings } from "@/api/types";
import { usePackagesStore } from "@/stores/packages";
import { toolchainSummary } from "@/utils/packages";

import SettingsRow from "./SettingsRow.vue";
import SettingsSection from "./SettingsSection.vue";

const props = defineProps<{
  settings: ServerSettings;
  save: (patch: { packages_enabled: boolean }) => Promise<boolean>;
}>();

const packages = usePackagesStore();

const running = computed(() => packages.runningCount);

// the numbers below come from the scan; a page opened straight on Settings has none yet
watch(
  () => props.settings.packages_enabled,
  (on) => {
    if (on) void packages.load();
  },
  { immediate: true },
);

async function toggle(on: boolean) {
  if (!on && running.value) {
    const n = running.value;
    const what =
      n === 1
        ? "The script that is running is stopped and its output is lost."
        : `The ${n} scripts that are running are stopped and their output is lost.`;
    if (!window.confirm(`Turn Packages off? ${what}`)) return;
  }
  if (!(await props.save({ packages_enabled: on }))) return;
  if (on) await packages.load(true);
  else packages.reset();
}

const found = computed(() =>
  toolchainSummary(packages.view?.toolchains ?? [], [
    "node",
    "npm",
    "pnpm",
    "yarn",
    "bun",
    "php",
    "composer",
    "python3",
    "uv",
    "cargo",
    "go",
    "flutter",
    "make",
  ])
    .split(" · ")
    .filter(Boolean),
);
const missing = computed(() =>
  (packages.view?.toolchains ?? [])
    .filter((t) => !t.installed)
    .map((t) => t.bin)
    .join(", "),
);
</script>

<template>
  <SettingsSection
    title="Packages"
    hint="Saved on the server. Finds the scripts of your repositories and runs them here."
  >
    <SettingsRow
      label="Run scripts from your repositories"
      hint="Scripts run on this machine as the user DockDuck runs as: anything that user can do, a script can do. Off by default. Turning it off stops every running script."
    >
      <Switch
        label="Run scripts from your repositories"
        :model-value="settings.packages_enabled"
        @update:model-value="toggle"
      />
    </SettingsRow>

    <template v-if="settings.packages_enabled">
      <SettingsRow
        label="Repositories"
        hint="Found below your root directories, to the same scan depth as Compose projects (see Project discovery)."
      >
        <span class="font-mono text-[12.5px] text-muted">{{
          packages.loaded
            ? `${packages.repos.length} ${packages.repos.length === 1 ? "repo" : "repos"}`
            : "not scanned yet"
        }}</span>
      </SettingsRow>
      <SettingsRow
        label="Programs found"
        hint="Looked up on the PATH of your own terminal, so scripts use the same node, php and cargo you do."
      >
        <ul
          v-if="found.length"
          class="flex max-w-[340px] flex-wrap justify-end gap-1"
          aria-label="Programs found"
        >
          <li
            v-for="t in found"
            :key="t"
            class="rounded border border-line bg-surface px-1.5 font-mono text-[11.5px] leading-[18px] whitespace-nowrap text-muted"
          >
            {{ t }}
          </li>
        </ul>
        <span v-else class="font-mono text-[12px] text-muted">none found</span>
      </SettingsRow>
      <SettingsRow
        v-if="missing"
        label="Not found"
        hint="A repository that needs one of these shows it as not installed, with Run turned off."
      >
        <span class="max-w-[320px] text-right font-mono text-[12px] text-dim">{{
          missing
        }}</span>
      </SettingsRow>
      <div v-if="packages.view?.path_source === 'server'" class="px-3.5 py-2">
        <Alert tone="warn">
          Your login shell’s PATH could not be read
          <template v-if="packages.view.path_problem"
            >({{ packages.view.path_problem }})</template
          >, so DockDuck’s own PATH is used. Tools installed by nvm, asdf or
          similar may show as missing.
        </Alert>
      </div>
    </template>
  </SettingsSection>
</template>
