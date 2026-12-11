<script setup lang="ts">
import { computed, onMounted, shallowRef } from "vue";

import {
  useDocumentVisibility,
  useIntervalFn,
  useTimeAgo,
  useWindowFocus,
  whenever,
} from "@vueuse/core";
import { toast } from "vue-sonner";

import {
  IconDensityComfy,
  IconDensityCompact,
  IconFolderGit,
  IconGitFetch,
  IconRefresh,
  IconSecret,
} from "@/icons";

import EmptyState from "@/components/ui/EmptyState.vue";
import Spinner from "@/components/ui/Spinner.vue";

import RepoRow from "@/features/git/RepoRow.vue";

import { errorMessage } from "@/api/client";
import { useGitStore } from "@/stores/git";
import { useSystemStore } from "@/stores/system";
import { FILTERS, SORTS } from "@/utils/git";

const git = useGitStore();
const system = useSystemStore();

/** local state only: re-reading is cheap, so the page refreshes while it is in view */
const REFRESH_MS = 15_000;
const now = shallowRef(new Date());
const visibility = useDocumentVisibility();
const focused = useWindowFocus();
useIntervalFn(() => {
  now.value = new Date();
  if (visibility.value === "visible") void git.load();
}, REFRESH_MS);
whenever(focused, () => void git.load());
onMounted(() => void git.load());

const fetched = useTimeAgo(computed(() => git.lastFetch ?? new Date()));
const fetchedText = computed(() =>
  git.lastFetch
    ? `last fetch ${fetched.value} · fetch only runs when you click`
    : "fetch only runs when you click",
);

const ro = computed(() => git.view && !git.view.write_enabled);

async function fetchAll() {
  try {
    const r = await git.fetchAll();
    if (r.failed)
      toast.warning(
        `Fetched ${r.total - r.failed} of ${r.total} repositories`,
        {
          description: `${r.failed} failed: see “fetch failed” in the list`,
        },
      );
    else
      toast.success(
        `Fetched ${r.total} ${r.total === 1 ? "repository" : "repositories"}`,
      );
  } catch (e) {
    toast.error("Fetch all failed", { description: errorMessage(e) });
  }
}
const columns = [
  "repository",
  "branch",
  "sync",
  "changes",
  "last commit",
  "state",
  "actions",
];
const empty = computed(
  () => git.loaded && git.visible.length === 0 && git.repos.length > 0,
);
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <div
      v-if="ro && git.repos.length"
      role="note"
      class="flex items-center gap-2 border-b border-line bg-sidebar px-4 py-[7px] text-[12px] text-fg/75"
    >
      <IconSecret class="size-3.5 text-muted" />
      Reading only. Turn on changes in
      <RouterLink to="/settings#git" class="text-accent-text hover:underline"
        >Settings → Git</RouterLink
      >
    </div>

    <header
      class="flex flex-wrap items-center gap-x-3.5 gap-y-2.5 px-4 pt-3 pb-2.5"
    >
      <h1 class="text-[17px] font-semibold tracking-tight">Git</h1>
      <span v-if="git.loaded" class="font-mono text-[11.5px] text-muted">
        {{ git.repos.length }} {{ git.repos.length === 1 ? "repo" : "repos" }}
      </span>
      <div class="ml-auto flex items-center gap-1.5">
        <span class="hidden text-[11.5px] text-muted lg:inline">{{
          fetchedText
        }}</span>
        <button
          type="button"
          title="Read every repository again (local, no network)"
          class="flex h-7 items-center gap-1.5 rounded-md border border-line-strong px-2.5 text-[12.5px] text-fg/85 hover:bg-hover disabled:opacity-60"
          :disabled="git.loading"
          @click="git.load(true)"
        >
          <Spinner v-if="git.loading" class="size-3.5" />
          <IconRefresh v-else class="size-3.5" />
          Refresh
        </button>
        <button
          type="button"
          :disabled="!!ro || git.fetching"
          :title="
            ro
              ? 'Fetch all is off — turn on changes in Settings → Git'
              : 'git fetch --all --prune in every repository with a remote. Keys that need a passphrase fail here: fetch those from the repository page'
          "
          class="flex h-7 items-center gap-1.5 rounded-md border border-line-strong px-3 text-[12.5px] font-medium hover:bg-hover disabled:cursor-not-allowed disabled:bg-raised disabled:text-dim"
          @click="fetchAll"
        >
          <Spinner v-if="git.fetching" class="size-3.5" />
          <IconGitFetch v-else class="size-3.5" />
          {{ git.fetching ? "Fetching…" : "Fetch all" }}
          <IconSecret v-if="ro" class="size-3" />
        </button>
      </div>
    </header>

    <div
      class="flex flex-wrap items-center gap-x-3.5 gap-y-2 border-b border-line px-4 pb-2.5"
    >
      <div
        role="radiogroup"
        aria-label="Filter repositories"
        class="flex flex-wrap gap-1"
      >
        <button
          v-for="f in FILTERS"
          :key="f.id"
          type="button"
          role="radio"
          :aria-checked="git.filter === f.id"
          class="flex h-[26px] items-center gap-1.5 rounded-md border px-[9px] text-[12px]"
          :class="
            git.filter === f.id
              ? 'border-accent bg-accent-soft text-fg'
              : 'border-line text-fg/75 hover:bg-hover hover:text-fg'
          "
          @click="git.filter = f.id"
        >
          {{ f.label }}
          <span
            class="font-mono text-[11px]"
            :class="git.filter === f.id ? 'text-accent-text' : 'text-muted'"
            >{{ git.counts[f.id] ?? 0 }}</span
          >
        </button>
      </div>
      <div class="ml-auto flex items-center gap-2">
        <label class="flex items-center gap-1.5 text-[12px] text-muted">
          Sort
          <select
            v-model="git.sort"
            aria-label="Sort"
            class="h-[26px] rounded-md border border-line-strong bg-surface px-1.5 text-[12px] text-fg"
          >
            <option v-for="s in SORTS" :key="s.id" :value="s.id">
              {{ s.label }}
            </option>
          </select>
        </label>
        <div
          role="radiogroup"
          aria-label="Density"
          class="flex rounded-[7px] border border-line-strong p-0.5"
        >
          <button
            type="button"
            role="radio"
            :aria-checked="git.compact"
            aria-label="Compact"
            title="Compact"
            class="grid h-[22px] w-[26px] place-items-center rounded-[5px]"
            :class="
              git.compact ? 'bg-raised text-fg' : 'text-muted hover:text-fg'
            "
            @click="git.compact = true"
          >
            <IconDensityCompact class="size-3.5" />
          </button>
          <button
            type="button"
            role="radio"
            :aria-checked="!git.compact"
            aria-label="Comfortable"
            title="Comfortable"
            class="grid h-[22px] w-[26px] place-items-center rounded-[5px]"
            :class="
              !git.compact ? 'bg-raised text-fg' : 'text-muted hover:text-fg'
            "
            @click="git.compact = false"
          >
            <IconDensityComfy class="size-3.5" />
          </button>
        </div>
      </div>
    </div>

    <p
      v-if="git.error"
      class="m-4 rounded-md border border-danger-line bg-danger-bg p-3 text-[12.5px] text-err-fg"
    >
      {{ git.error }}
    </p>

    <div v-else-if="!git.loaded" class="flex items-center gap-2 p-6 text-muted">
      <Spinner class="size-4" /> Reading your repositories…
    </div>

    <EmptyState
      v-else-if="git.view?.problem === 'no_git'"
      title="Git is not installed"
    >
      <template #icon><IconFolderGit class="size-5" /></template>
      <p class="text-muted">
        <code class="font-mono">git</code> was not found on the PATH of the user
        DockDuck runs as. Install it (for example
        <code class="font-mono">apt install git</code>) and refresh.
      </p>
    </EmptyState>

    <EmptyState
      v-else-if="!git.view?.roots"
      title="No roots yet"
      text="Add a folder like ~/prj and every repository inside it shows up."
    >
      <template #icon><IconFolderGit class="size-5" /></template>
      <RouterLink to="/roots" class="text-accent-text hover:underline"
        >Add folder…</RouterLink
      >
    </EmptyState>

    <EmptyState v-else-if="!git.repos.length" title="No git repositories found">
      <template #icon><IconFolderGit class="size-5" /></template>
      <p class="text-muted">
        Scanned {{ git.view.roots }}
        {{ git.view.roots === 1 ? "root" : "roots" }}. No folder within the scan
        depth has a <code class="font-mono">.git</code>.
      </p>
      <RouterLink to="/settings" class="text-accent-text hover:underline"
        >Check scan depth</RouterLink
      >
    </EmptyState>

    <div v-else class="min-h-0 flex-1 overflow-auto">
      <div role="table" aria-label="Repositories" class="min-w-[1060px]">
        <div
          role="row"
          class="dd-git-cols sticky top-0 z-[2] grid h-[30px] items-center gap-2.5 border-b border-line bg-app px-4 text-[11.5px] text-muted"
        >
          <span v-for="c in columns" :key="c" role="columnheader">{{ c }}</span>
        </div>
        <div
          v-for="g in git.groups"
          :key="g.root"
          role="rowgroup"
          :aria-label="system.short(g.root)"
        >
          <div
            class="flex items-center gap-2 px-4 pt-3 pb-1 font-mono text-[11px] text-muted"
          >
            <IconFolderGit class="size-3.5" />
            {{ system.short(g.root) }}
            <span class="text-dim"
              >· {{ g.repos.length }}
              {{ g.repos.length === 1 ? "repo" : "repos" }}</span
            >
          </div>
          <RepoRow
            v-for="r in g.repos"
            :key="r.id"
            :repo="r"
            :compact="git.compact"
            :now="now"
            :write-enabled="!!git.view?.write_enabled"
          />
        </div>
        <p v-if="empty" class="px-4 py-12 text-center text-[12.5px] text-muted">
          {{
            git.query.trim()
              ? `No repository matches “${git.query.trim()}”.`
              : git.filter === "problems"
                ? "No repository needs you right now."
                : "Nothing matches this filter."
          }}
        </p>
      </div>
    </div>
  </div>
</template>
