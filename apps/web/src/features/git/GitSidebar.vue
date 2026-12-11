<script setup lang="ts">
import { computed, nextTick, onMounted, useTemplateRef, watch } from "vue";

import { useRoute } from "vue-router";

import { IconClose, IconSearch } from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import { useGitStore } from "@/stores/git";
import { useSearchStore } from "@/stores/search";
import { useSystemStore } from "@/stores/system";
import {
  changeCount,
  groupByRoot,
  matchesRepo,
  repoTone,
  sortRepos,
} from "@/utils/git";

const git = useGitStore();
const search = useSearchStore();
const system = useSystemStore();
const route = useRoute();
const input = useTemplateRef<HTMLInputElement>("input");

// a repository page opened directly still needs the list for the sidebar
onMounted(() => {
  if (!git.loaded) void git.load();
});

// the `/` shortcut focuses the sidebar search of whichever workspace is open
watch(
  () => search.pendingFocus,
  async (want) => {
    if (!want) return;
    search.pendingFocus = false;
    await nextTick();
    input.value?.focus();
    input.value?.select();
  },
  { immediate: true },
);

/** the sidebar lists every repository by name, filtered only by its own search */
const groups = computed(() =>
  groupByRoot(
    sortRepos(
      git.repos.filter((r) => matchesRepo(r, git.query)),
      "name",
    ),
  ),
);
const current = computed(() =>
  typeof route.params.repo === "string" ? route.params.repo : "",
);

const DOT: Record<string, string> = {
  ok: "border-ok bg-ok",
  info: "border-info bg-info",
  warn: "border-warn bg-warn",
  err: "border-err bg-err",
  off: "border-dim bg-dim",
};
</script>

<template>
  <div class="px-3 pt-3 pb-2">
    <label class="relative block">
      <IconSearch
        class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-dim"
      />
      <input
        ref="input"
        v-model="git.query"
        type="search"
        aria-label="Search repositories and branches"
        placeholder="Search repositories, branches…"
        spellcheck="false"
        autocomplete="off"
        class="h-8 w-full rounded-md border border-line-strong bg-surface pr-8 pl-8 text-[12.5px] placeholder:text-dim"
        @keydown.esc="git.query = ''"
      />
      <button
        v-if="git.query"
        type="button"
        aria-label="Clear search"
        class="absolute top-1/2 right-1.5 grid size-5 -translate-y-1/2 place-items-center rounded text-muted hover:text-fg"
        @click="git.query = ''"
      >
        <IconClose class="size-3.5" />
      </button>
      <kbd
        v-else
        class="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 rounded border border-line-strong px-1 font-mono text-[10.5px] text-dim"
        >/</kbd
      >
    </label>
  </div>

  <div class="min-h-0 flex-1 overflow-y-auto pb-2">
    <p
      v-if="git.error"
      class="m-3 rounded-md border border-danger-line bg-danger-bg p-2 text-[12px] text-err-fg"
    >
      {{ git.error }}
    </p>
    <div v-else-if="!git.loaded" class="flex items-center gap-2 p-4 text-muted">
      <Spinner class="size-4" /> Reading…
    </div>
    <p v-else-if="!groups.length" class="px-4 py-3 text-[12.5px] text-muted">
      {{
        git.query
          ? "No repository matches."
          : "No repositories found under your roots."
      }}
    </p>
    <nav v-else aria-label="Repositories">
      <section v-for="g in groups" :key="g.root" class="mb-1">
        <h3
          class="flex items-center justify-between px-4 pt-2 pb-1 font-mono text-[11px] text-muted"
        >
          <span class="truncate">{{ system.short(g.root) }}</span>
          <span class="text-dim">{{ g.repos.length }}</span>
        </h3>
        <RouterLink
          v-for="r in g.repos"
          :key="r.id"
          :to="`/git/${r.id}`"
          :aria-current="current === r.id ? 'page' : undefined"
          class="mx-1.5 flex h-7 items-center gap-2 rounded-md px-2.5 text-[13px]"
          :class="
            current === r.id
              ? 'bg-raised text-fg'
              : 'text-fg/80 hover:bg-hover hover:text-fg'
          "
          :title="system.short(r.dir)"
        >
          <span
            class="size-[7px] shrink-0 rounded-full border"
            :class="
              repoTone(r) ? DOT[repoTone(r)!] : 'border-dim bg-transparent'
            "
            aria-hidden="true"
          />
          <span class="min-w-0 flex-1 truncate">{{ r.name }}</span>
          <span
            v-if="changeCount(r)"
            class="font-mono text-[11px]"
            :class="r.conflicts ? 'text-err-fg' : 'text-warn-fg'"
            :aria-label="`${changeCount(r)} changes`"
            >{{ changeCount(r) }}</span
          >
          <span v-else-if="r.behind" class="font-mono text-[11px] text-info-fg"
            >↓{{ r.behind }}</span
          >
          <span v-else-if="r.ahead" class="font-mono text-[11px] text-ok-fg"
            >↑{{ r.ahead }}</span
          >
        </RouterLink>
      </section>
    </nav>
  </div>
</template>
