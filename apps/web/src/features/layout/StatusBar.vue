<script setup lang="ts">
import { computed } from "vue";

import StatusDot from "@/components/ui/StatusDot.vue";

import { useContextsStore } from "@/stores/contexts";
import { usePackagesStore } from "@/stores/packages";
import { useProjectsStore } from "@/stores/projects";
import { useSystemStore } from "@/stores/system";
import { useWorkspacesStore } from "@/stores/workspaces";
import { toolchainSummary } from "@/utils/packages";

defineProps<{ live: boolean }>();
defineEmits<{ "open-palette": [] }>();

const contexts = useContextsStore();
const projects = useProjectsStore();
const system = useSystemStore();
const packages = usePackagesStore();
const workspaces = useWorkspacesStore();

const ctx = computed(() => contexts.selected);
const inPackages = computed(() => workspaces.currentId === "packages");
const toolchains = computed(() =>
  toolchainSummary(packages.view?.toolchains ?? []),
);
</script>

<template>
  <footer
    class="flex h-[26px] shrink-0 items-center gap-4 overflow-hidden border-t border-line bg-sidebar px-3 text-[11.5px] whitespace-nowrap text-muted"
  >
    <template v-if="inPackages">
      <span
        v-if="toolchains"
        class="min-w-0 shrink truncate font-mono text-fg"
        title="Programs found on the PATH scripts run with"
        >{{ toolchains }}</span
      >
      <span v-else-if="packages.loaded">No toolchains found</span>
      <span
        :class="packages.runningCount ? 'text-ok-fg' : ''"
        :title="packages.runningCount ? 'Scripts that are running now' : ''"
        >{{ packages.runningCount }}
        {{ packages.runningCount === 1 ? "task" : "tasks" }} running</span
      >
      <span v-if="packages.loaded"
        >{{ packages.repos.length }}
        {{ packages.repos.length === 1 ? "repo" : "repos" }}</span
      >
    </template>
    <template v-else>
      <RouterLink
        to="/contexts"
        class="flex h-5 items-center gap-1.5 rounded bg-raised px-1.5 font-mono text-fg"
        title="Docker context"
      >
        <StatusDot
          :tone="ctx?.available ? 'ok' : contexts.error ? 'err' : 'err'"
          size="xs"
        />
        {{ ctx?.name ?? "no context" }}
      </RouterLink>
      <span v-if="ctx?.version">Engine {{ ctx.version }}</span>
      <span
        >{{ projects.totalContainers }} containers ·
        {{ projects.runningContainers }} running</span
      >
    </template>
    <button
      type="button"
      class="ml-auto flex h-5 items-center gap-1.5 rounded px-1.5 text-dim hover:bg-hover hover:text-fg"
      title="Command palette (Alt+K)"
      @click="$emit('open-palette')"
    >
      <kbd class="font-mono text-[10.5px]">Alt K</kbd> commands
    </button>
    <span
      class="flex items-center gap-1.5"
      :title="live ? 'Live updates connected' : 'Live updates disconnected'"
    >
      <StatusDot :tone="live ? 'ok' : 'off'" size="xs" />
      {{ live ? "live" : "offline" }}
    </span>
    <span v-if="system.version" class="font-mono text-dim">{{
      system.version
    }}</span>
  </footer>
</template>
