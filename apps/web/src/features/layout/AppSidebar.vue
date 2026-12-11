<script setup lang="ts">
import { computed } from "vue";

import { useTimeAgo } from "@vueuse/core";

import { IconAdd, IconRefresh, IconSidebarClose } from "@/icons";

import IconBtn from "@/components/ui/IconBtn.vue";
import Spinner from "@/components/ui/Spinner.vue";

import GitSidebar from "@/features/git/GitSidebar.vue";
import PackagesSidebar from "@/features/packages/PackagesSidebar.vue";

import { useGitStore } from "@/stores/git";
import { usePackagesStore } from "@/stores/packages";
import { useProjectsStore } from "@/stores/projects";
import { useSearchStore } from "@/stores/search";
import { useUiStore } from "@/stores/ui";
import { useWorkspacesStore } from "@/stores/workspaces";

import ProjectTree from "./ProjectTree.vue";
import SidebarSearch from "./SidebarSearch.vue";

const projects = useProjectsStore();
const packages = usePackagesStore();
const git = useGitStore();
const inGit = computed(() => workspaces.currentId === "git");
const ui = useUiStore();
const search = useSearchStore();
const workspaces = useWorkspacesStore();
const searching = computed(() => search.query.trim().length > 0);

const inPackages = computed(() => workspaces.currentId === "packages");
const lastScan = computed(() =>
  inGit.value
    ? git.view
      ? new Date(git.view.read_at)
      : new Date()
    : inPackages.value
      ? packages.view
        ? new Date(packages.view.scanned_at)
        : new Date()
      : (projects.lastScan ?? new Date()),
);
const ago = useTimeAgo(lastScan);
const scanning = computed(() =>
  inGit.value
    ? git.loading
    : inPackages.value
      ? packages.loading
      : projects.loading,
);
const rescan = () =>
  inGit.value
    ? git.load(true)
    : inPackages.value
      ? packages.rescan()
      : projects.rescan();
</script>

<template>
  <aside
    class="flex w-[284px] shrink-0 flex-col border-r border-line bg-sidebar"
    :aria-label="
      workspaces.currentId === 'docker' ? 'Projects' : 'Repositories'
    "
  >
    <div
      class="flex h-11 shrink-0 items-center justify-between border-b border-line pr-2.5 pl-4"
    >
      <span class="font-semibold tracking-tight"
        >{{ workspaces.currentId === "docker" ? "Projects" : "Repositories" }}
        <span
          v-if="workspaces.currentId === 'docker' && projects.loaded"
          class="font-mono text-[11px] font-normal text-muted"
          >{{ projects.projects.length }}</span><span
          v-else-if="inGit && git.loaded"
          class="font-mono text-[11px] font-normal text-muted"
        >
          {{ git.repos.length }}</span
        ></span
      >
      <span class="flex gap-0.5">
        <IconBtn
          :label="inGit ? 'Read repositories again' : 'Rescan roots'"
          size="sm"
          :disabled="scanning"
          @click="rescan()"
        >
          <Spinner v-if="scanning" class="size-4" />
          <IconRefresh v-else class="size-4" />
        </IconBtn>
        <RouterLink
          to="/roots"
          aria-label="Add root directory"
          title="Add root directory"
          class="grid size-[26px] place-items-center rounded-md text-muted hover:bg-hover hover:text-fg"
        >
          <IconAdd class="size-4" />
        </RouterLink>
        <IconBtn
          label="Collapse sidebar"
          size="sm"
          @click="ui.sidebarCollapsed = true"
        >
          <IconSidebarClose class="size-4" />
        </IconBtn>
      </span>
    </div>

    <template v-if="workspaces.currentId === 'docker'">
      <SidebarSearch />
    </template>

    <PackagesSidebar v-if="workspaces.currentId === 'packages'" />
    <GitSidebar v-else-if="inGit" />
    <div v-else-if="!searching" class="min-h-0 flex-1 overflow-y-auto">
      <p
        v-if="projects.error"
        class="m-3 rounded-md border border-danger-line bg-danger-bg p-2 text-[12px] text-err-fg"
      >
        {{ projects.error }}
      </p>
      <div
        v-else-if="!projects.loaded"
        class="flex items-center gap-2 p-4 text-muted"
      >
        <Spinner class="size-4" /> Loading…
      </div>
      <p
        v-else-if="!projects.roots.length && !projects.projects.length"
        class="p-4 text-muted"
      >
        No root directories yet.
        <RouterLink to="/roots" class="text-accent-text underline"
          >Add one</RouterLink
        >
        to find your Compose projects.
      </p>
      <ProjectTree v-else />
    </div>

    <RouterLink
      to="/roots"
      class="m-3 flex flex-col gap-0.5 rounded-lg border border-line px-3 py-2.5 hover:bg-hover"
    >
      <span class="text-[12px] font-medium">
        {{ projects.roots.length }}
        {{ projects.roots.length === 1 ? "root" : "roots" }} ·
        <template v-if="inGit">
          {{ git.repos.length }}
          {{ git.repos.length === 1 ? "repo" : "repos" }}
        </template>
        <template v-else-if="inPackages">
          {{ packages.repos.length }}
          {{ packages.repos.length === 1 ? "repo" : "repos" }}
        </template>
        <template v-else>
          {{ projects.projects.length }}
          {{ projects.projects.length === 1 ? "project" : "projects" }}
        </template>
      </span>
      <span class="text-[11.5px] text-muted">{{
        inGit
          ? git.view
            ? `Read ${ago}`
            : "Not read yet"
          : inPackages
            ? packages.view
              ? `Last scan ${ago}`
              : "Not scanned yet"
            : projects.lastScan
              ? `Last scan ${ago}`
              : "Scanned at startup"
      }}</span>
    </RouterLink>
  </aside>
</template>
