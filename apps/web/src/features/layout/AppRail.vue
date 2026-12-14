<script setup lang="ts">
import { type Component, computed } from "vue";

import { useRoute } from "vue-router";

import {
  IconAbout,
  IconContext,
  IconFolder,
  IconFolderGit,
  IconPorts,
  IconProjects,
  IconRegistry,
  IconSettings,
  IconSidebarOpen,
} from "@/icons";

import { useUiStore } from "@/stores/ui";
import { useWorkspacesStore } from "@/stores/workspaces";
import type { WorkspaceId } from "@/utils/workspaces";

interface RailItem {
  to: string;
  label: string;
  icon: Component;
  /** true when this item is the page being shown */
  active: (path: string) => boolean;
}

const route = useRoute();
const workspaces = useWorkspacesStore();
const ui = useUiStore();

const under = (p: string, prefix: string) =>
  p === prefix || p.startsWith(`${prefix}/`);
const exact = (prefix: string) => (p: string) => under(p, prefix);

/**
 * Each workspace has its own rail. Shared pages (roots, settings) keep the rail of
 * the workspace the user came from, so the rail never jumps to Docker.
 */
const ITEMS: Partial<Record<WorkspaceId, RailItem[]>> = {
  docker: [
    {
      to: "/",
      label: "Projects",
      icon: IconProjects,
      active: (p) => p === "/" || under(p, "/projects"),
    },
    {
      to: "/contexts",
      label: "Docker contexts",
      icon: IconContext,
      active: exact("/contexts"),
    },
    {
      to: "/roots",
      label: "Project roots",
      icon: IconFolder,
      active: exact("/roots"),
    },
    { to: "/ports", label: "Ports", icon: IconPorts, active: exact("/ports") },
    {
      to: "/registries",
      label: "Registries",
      icon: IconRegistry,
      active: exact("/registries"),
    },
  ],
  packages: [
    {
      to: "/packages",
      label: "Repositories",
      icon: IconProjects,
      active: exact("/packages"),
    },
    {
      to: "/roots",
      label: "Project roots",
      icon: IconFolder,
      active: exact("/roots"),
    },
  ],
  git: [
    {
      to: "/git",
      label: "Repositories",
      icon: IconFolderGit,
      active: exact("/git"),
    },
    {
      to: "/roots",
      label: "Project roots",
      icon: IconFolder,
      active: exact("/roots"),
    },
  ],
};

const items = computed(() => ITEMS[workspaces.currentId] ?? ITEMS.docker!);
const settingsActive = computed(() => under(route.path, "/settings"));
const aboutActive = computed(() => under(route.path, "/about"));

const ACTIVE =
  "bg-accent text-accent-fg shadow-sm before:absolute before:top-1.5 before:bottom-1.5 before:-left-2 before:w-[3px] before:rounded-r before:bg-accent";
const IDLE = "text-muted hover:bg-hover hover:text-fg";
</script>

<template>
  <nav
    aria-label="App"
    class="flex w-13 shrink-0 flex-col items-center gap-1.5 border-r border-line bg-rail py-3"
  >
    <!-- the collapsed sidebar opens from here, so the button never covers a page -->
    <template v-if="ui.sidebarCollapsed">
      <button
        type="button"
        aria-label="Expand sidebar"
        title="Expand sidebar ([)"
        class="grid size-9 place-items-center rounded-lg text-muted transition-colors hover:bg-hover hover:text-fg"
        @click="ui.sidebarCollapsed = false"
      >
        <IconSidebarOpen class="size-[18px]" />
      </button>
      <span class="my-0.5 h-px w-6 bg-line" aria-hidden="true" />
    </template>
    <RouterLink
      v-for="it in items"
      :key="it.to"
      v-slot="{ href, navigate }"
      :to="it.to"
      custom
    >
      <a
        :href="href"
        :aria-label="it.label"
        :title="it.label"
        :aria-current="it.active(route.path) ? 'page' : undefined"
        class="relative grid size-9 place-items-center rounded-lg transition-colors"
        :class="it.active(route.path) ? ACTIVE : IDLE"
        @click="navigate"
      >
        <component :is="it.icon" class="size-[18px]" />
      </a>
    </RouterLink>
    <RouterLink v-slot="{ href, navigate }" to="/about" custom>
      <a
        :href="href"
        aria-label="About DockDuck"
        title="About DockDuck"
        :aria-current="aboutActive ? 'page' : undefined"
        class="relative mt-auto grid size-9 place-items-center rounded-lg transition-colors"
        :class="aboutActive ? ACTIVE : IDLE"
        @click="navigate"
      >
        <IconAbout class="size-[18px]" />
      </a>
    </RouterLink>
    <RouterLink v-slot="{ href, navigate }" to="/settings" custom>
      <a
        :href="href"
        aria-label="Settings"
        title="Settings"
        :aria-current="settingsActive ? 'page' : undefined"
        class="relative grid size-9 place-items-center rounded-lg transition-colors"
        :class="settingsActive ? ACTIVE : IDLE"
        @click="navigate"
      >
        <IconSettings class="size-[18px]" />
      </a>
    </RouterLink>
  </nav>
</template>
