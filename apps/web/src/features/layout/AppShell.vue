<script setup lang="ts">
import { onMounted, watch } from "vue";

import { IconSidebarOpen } from "@/icons";

import IconBtn from "@/components/ui/IconBtn.vue";

import CommandPalette from "@/features/palette/CommandPalette.vue";
import ShortcutsHelp from "@/features/palette/ShortcutsHelp.vue";

import { useLiveEvents } from "@/composables/useLiveEvents";
import { usePackagesSync } from "@/composables/usePackagesSync";
import { useShortcuts } from "@/composables/useShortcuts";
import { useContextsStore } from "@/stores/contexts";
import { usePackagesStore } from "@/stores/packages";
import { useProjectsStore } from "@/stores/projects";
import { useSearchStore } from "@/stores/search";
import { useSystemStore } from "@/stores/system";
import { useUiStore } from "@/stores/ui";
import { useWorkspacesStore } from "@/stores/workspaces";

import AppRail from "./AppRail.vue";
import AppSidebar from "./AppSidebar.vue";
import DockerBanner from "./DockerBanner.vue";
import StatusBar from "./StatusBar.vue";
import WorkspaceTabs from "./WorkspaceTabs.vue";

const ui = useUiStore();
const system = useSystemStore();
const contexts = useContextsStore();
const projects = useProjectsStore();
const { live } = useLiveEvents();
const search = useSearchStore();
const packages = usePackagesStore();
const workspaces = useWorkspacesStore();
usePackagesSync();
const { palette, help } = useShortcuts({
  toggleSidebar: () => (ui.sidebarCollapsed = !ui.sidebarCollapsed),
  focusSearch: () => {
    ui.sidebarCollapsed = false;
    search.requestFocus();
  },
});

onMounted(async () => {
  await Promise.all([system.load(), contexts.load()]);
  await projects.load();
});

// the first visit to Packages scans (a server that has the feature off answers 403,
// which the store turns into the "turned off" screen)
watch(
  () => workspaces.currentId,
  (id) => {
    if (id === "packages") void packages.load();
  },
  { immediate: true },
);

// a different context shows different containers
watch(
  () => contexts.selected?.name,
  (now, before) => {
    if (before && now !== before) {
      projects.resetDetails();
      projects.load();
    }
  },
);
</script>

<template>
  <div class="flex h-full flex-col">
    <WorkspaceTabs @open-palette="palette = true" />
    <div class="flex min-h-0 flex-1">
      <AppRail />
      <AppSidebar v-if="!ui.sidebarCollapsed" />
      <main class="relative flex min-w-0 flex-1 flex-col bg-app">
        <IconBtn
          v-if="ui.sidebarCollapsed"
          label="Expand sidebar"
          class="absolute top-2 left-2 z-10"
          size="sm"
          @click="ui.sidebarCollapsed = false"
        >
          <IconSidebarOpen class="size-4" />
        </IconBtn>
        <DockerBanner />
        <div class="min-h-0 flex-1 overflow-auto"><RouterView /></div>
      </main>
    </div>
    <StatusBar :live="live" @open-palette="palette = true" />
    <CommandPalette v-model:open="palette" />
    <ShortcutsHelp v-model:open="help" />
  </div>
</template>
