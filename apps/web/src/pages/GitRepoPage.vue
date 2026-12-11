<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue";

import { useRoute, useRouter } from "vue-router";

import { useIntervalFn, useWindowFocus, whenever } from "@vueuse/core";

import Spinner from "@/components/ui/Spinner.vue";

import ChangesPanel from "@/features/git/ChangesPanel.vue";
import HistoryPanel from "@/features/git/HistoryPanel.vue";
import RepoHeader from "@/features/git/RepoHeader.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitRepoDetail, GitWriteAnswer } from "@/api/types";
import { useGitStore } from "@/stores/git";
import { useSystemStore } from "@/stores/system";
import { shortAgo } from "@/utils/git";

const route = useRoute();
const router = useRouter();
const system = useSystemStore();
const git = useGitStore();
const id = computed(() => String(route.params.repo ?? ""));

const detail = ref<GitRepoDetail | null>(null);
const error = ref("");
const loading = ref(false);
const now = shallowRef(new Date());

let again = false;
async function load() {
  if (!id.value) return;
  if (loading.value) {
    again = true; // a write finished while a refresh was running: read once more
    return;
  }
  loading.value = true;
  try {
    const d = await gitApi.repo(id.value);
    if (d.repo.id === id.value) {
      detail.value = d;
      git.upsert(d.repo);
    }
    error.value = "";
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    loading.value = false;
    now.value = new Date();
    if (again) {
      again = false;
      void load();
    }
  }
}
watch(
  id,
  () => {
    detail.value = null;
    void load();
  },
  { immediate: true },
);
useIntervalFn(() => {
  if (document.visibilityState === "visible") void load();
}, 15_000);
whenever(useWindowFocus(), () => void load());

type Tab = "changes" | "history" | "branches" | "stashes" | "remotes";
const TABS: Tab[] = ["changes", "history", "branches", "stashes", "remotes"];
// the tab lives in the URL (?tab=history): it survives a reload and can be linked
const tab = computed<Tab>({
  get: () => {
    const t = String(route.query.tab ?? "");
    return (TABS as string[]).includes(t) ? (t as Tab) : "changes";
  },
  set: (t) =>
    void router.replace({
      query: { ...route.query, tab: t === "changes" ? undefined : t },
    }),
});
const d = computed(() => detail.value);
const changeTotal = computed(() => {
  const c = d.value?.changes;
  return c
    ? c.staged.length +
        c.unstaged.length +
        c.untracked.length +
        c.conflicts.length
    : 0;
});
const tabs = computed(() => [
  { id: "changes" as const, label: "Changes", n: changeTotal.value },
  { id: "history" as const, label: "History", n: null },
  {
    id: "branches" as const,
    label: "Branches",
    n: d.value?.branches.filter((b) => !b.remote).length ?? 0,
  },
  { id: "stashes" as const, label: "Stashes", n: d.value?.stashes.length ?? 0 },
  { id: "remotes" as const, label: "Remotes", n: d.value?.remotes.length ?? 0 },
]);

// the sidebar, the top tab and the Overview read the store: keep its row in step
function applyWrite(a: GitWriteAnswer) {
  if (!detail.value) return;
  detail.value = { ...detail.value, changes: a.changes, repo: a.repo };
  git.upsert(a.repo);
}

const local = computed(() => d.value?.branches.filter((b) => !b.remote) ?? []);
const remote = computed(() => d.value?.branches.filter((b) => b.remote) ?? []);
</script>

<template>
  <div class="flex h-full min-h-0 flex-1 flex-col">
    <p
      v-if="error && !d"
      class="m-4 rounded-md border border-danger-line bg-danger-bg p-3 text-[12.5px] text-err-fg"
    >
      {{ error }}
    </p>
    <div v-else-if="!d" class="flex items-center gap-2 p-6 text-muted">
      <Spinner class="size-4" /> Reading…
    </div>
    <template v-else>
      <RepoHeader
        :repo="d.repo"
        :branches="d.branches"
        :write-enabled="d.write_enabled"
        @changed="
          (r) => {
            d!.repo = r;
            git.upsert(r);
          }
        "
      />
      <nav
        aria-label="Repository sections"
        class="flex overflow-x-auto border-b border-line px-2 text-[12.5px]"
      >
        <button
          v-for="t in tabs"
          :key="t.id"
          type="button"
          :aria-current="tab === t.id ? 'page' : undefined"
          class="px-2.5 py-[9px] whitespace-nowrap"
          :class="
            tab === t.id
              ? 'text-fg shadow-[inset_0_-2px_0_var(--color-accent)]'
              : 'text-muted hover:text-fg'
          "
          @click="tab = t.id"
        >
          {{ t.label }}
          <span
            v-if="t.n !== null"
            class="font-mono text-[11px]"
            :class="tab === t.id ? 'text-accent-text' : 'text-dim'"
            >{{ t.n }}</span
          >
        </button>
        <span
          class="ml-auto self-center pr-2 font-mono text-[11px] text-dim"
          title="Commits reachable from HEAD"
          >{{ d.commits.toLocaleString() }}
          {{ d.commits === 1 ? "commit" : "commits" }}</span
        >
      </nav>

      <div class="flex min-h-0 flex-1 flex-col overflow-auto">
        <ChangesPanel
          v-if="tab === 'changes'"
          :repo="d.repo"
          :changes="d.changes"
          :write-enabled="d.write_enabled"
          @updated="applyWrite"
          @reload="load"
        />

        <HistoryPanel
          v-else-if="tab === 'history'"
          :repo="d.repo"
          :branches="d.branches"
        />

        <section v-else-if="tab === 'branches'" class="max-w-[1000px] p-4">
          <div
            v-for="list in [local, remote]"
            :key="list === local ? 'l' : 'r'"
            class="mb-5"
          >
            <h2 class="mb-1 text-[12px] font-semibold text-muted">
              {{ list === local ? "Local" : "Remote" }}
              <span class="font-mono font-normal">{{ list.length }}</span>
            </h2>
            <div
              class="rounded-lg border border-line"
              role="table"
              :aria-label="
                list === local ? 'Local branches' : 'Remote branches'
              "
            >
              <div
                role="row"
                class="dd-branch-cols grid h-7 items-center gap-3 border-b border-line px-3 text-[11px] text-muted"
              >
                <span role="columnheader">branch</span>
                <span role="columnheader">tracking</span>
                <span role="columnheader">sync</span>
                <span
                  role="columnheader"
                  :title="`behind · ahead of ${d.repo.base}`"
                  >vs {{ d.repo.base || "base" }}</span
                >
                <span role="columnheader" class="text-right">updated</span>
              </div>
              <div
                v-for="b in list"
                :key="b.name"
                role="row"
                class="dd-branch-cols grid h-9 items-center gap-3 border-b border-line/60 px-3 last:border-b-0"
              >
                <span role="cell" class="flex min-w-0 items-center gap-2">
                  <span
                    class="truncate font-mono text-[12px]"
                    :class="b.current ? 'font-semibold text-fg' : ''"
                    >{{ b.name }}</span
                  >
                  <span
                    v-if="b.current"
                    class="rounded bg-accent-soft px-1 text-[10px] font-semibold text-accent-text"
                    >HEAD</span
                  >
                  <span
                    v-if="!b.merged && !b.current && !b.remote"
                    class="text-[10.5px] text-warn-fg"
                    >not merged</span
                  >
                </span>
                <span
                  role="cell"
                  class="truncate font-mono text-[11px] text-muted"
                >
                  <template v-if="b.upstream"
                    >→ {{ b.upstream
                    }}<span v-if="b.upstream_gone" class="text-warn-fg">
                      (gone)</span
                    ></template
                  >
                  <template v-else-if="!b.remote">no upstream</template>
                </span>
                <span role="cell" class="font-mono text-[11px]">
                  <span v-if="b.ahead" class="text-ok-fg">↑{{ b.ahead }} </span>
                  <span v-if="b.behind" class="text-info-fg"
                    >↓{{ b.behind }}</span
                  >
                  <span
                    v-if="
                      !b.ahead && !b.behind && b.upstream && !b.upstream_gone
                    "
                    class="text-dim"
                    >✓</span
                  >
                </span>
                <span
                  role="cell"
                  class="font-mono text-[11px]"
                  :title="`behind · ahead of ${d.repo.base}`"
                >
                  <template v-if="d.repo.base && b.name !== d.repo.base"
                    ><span :class="b.base_behind ? 'text-info-fg' : 'text-dim'"
                      >↓{{ b.base_behind }}</span
                    >
                    <span class="text-dim">·</span>
                    <span :class="b.base_ahead ? 'text-ok-fg' : 'text-dim'"
                      >↑{{ b.base_ahead }}</span
                    ></template
                  >
                  <span v-else-if="b.name === d.repo.base" class="text-dim"
                    >base</span
                  >
                </span>
                <span
                  role="cell"
                  class="text-right font-mono text-[11px] text-muted"
                  >{{ shortAgo(b.last.time, now) }}</span
                >
              </div>
              <p v-if="!list.length" class="px-3 py-2 text-[12px] text-muted">
                None.
              </p>
            </div>
          </div>
        </section>

        <section v-else-if="tab === 'stashes'" class="max-w-[900px] p-4">
          <p v-if="!d.stashes.length" class="py-10 text-center text-muted">
            No stashes.
          </p>
          <ul v-else class="rounded-lg border border-line">
            <li
              v-for="s in d.stashes"
              :key="s.hash"
              class="flex h-10 items-center gap-3 border-b border-line/60 px-3 last:border-b-0"
            >
              <span class="font-mono text-[11.5px] text-muted"
                >stash@{{ "{" + s.index + "}" }}</span
              >
              <span class="min-w-0 flex-1 truncate">{{
                s.message || "(no message)"
              }}</span>
              <span class="font-mono text-[11px] text-muted"
                >{{ s.files }} {{ s.files === 1 ? "file" : "files" }}</span
              >
              <span v-if="s.branch" class="font-mono text-[11px] text-muted"
                >⎇ {{ s.branch }}</span
              >
              <span class="font-mono text-[11px] text-dim">{{
                shortAgo(s.time, now)
              }}</span>
            </li>
          </ul>
        </section>

        <section v-else class="max-w-[900px] p-4">
          <p v-if="!d.remotes.length" class="py-10 text-center text-muted">
            No remotes.
          </p>
          <ul v-else class="rounded-lg border border-line">
            <li
              v-for="rm in d.remotes"
              :key="rm.name"
              class="flex min-h-10 flex-wrap items-center gap-x-3 border-b border-line/60 px-3 py-2 last:border-b-0"
            >
              <span class="font-mono text-[12px] font-semibold">{{
                rm.name
              }}</span>
              <span
                class="min-w-0 truncate font-mono text-[11.5px] text-muted"
                >{{ rm.url }}</span
              >
              <span v-if="rm.push" class="font-mono text-[11px] text-dim"
                >push: {{ rm.push }}</span
              >
            </li>
          </ul>
          <p class="mt-2 text-[12px] text-dim">
            A password or token in a URL is shown as ***.
          </p>
        </section>
      </div>
      <p class="sr-only" aria-live="polite">{{ system.short(d.repo.dir) }}</p>
    </template>
  </div>
</template>
