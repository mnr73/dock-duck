<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue";

import { useRoute, useRouter } from "vue-router";

import { useIntervalFn, useWindowFocus, whenever } from "@vueuse/core";

import Spinner from "@/components/ui/Spinner.vue";

import ActivityPanel from "@/features/git/ActivityPanel.vue";
import BranchesPanel from "@/features/git/BranchesPanel.vue";
import ChangesPanel from "@/features/git/ChangesPanel.vue";
import FilesPanel from "@/features/git/FilesPanel.vue";
import HistoryPanel from "@/features/git/HistoryPanel.vue";
import OpsPanel from "@/features/git/OpsPanel.vue";
import RepoHeader from "@/features/git/RepoHeader.vue";
import StashesPanel from "@/features/git/StashesPanel.vue";
import TagsPanel from "@/features/git/TagsPanel.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitRepoDetail, GitWriteAnswer } from "@/api/types";
import { useGitStore } from "@/stores/git";
import { useGitOpsStore } from "@/stores/gitOps";
import { useSystemStore } from "@/stores/system";

const route = useRoute();
const router = useRouter();
const system = useSystemStore();
const git = useGitStore();
const ops = useGitOpsStore();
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

type Tab =
  | "changes"
  | "history"
  | "files"
  | "activity"
  | "branches"
  | "tags"
  | "stashes"
  | "remotes";
const TABS: Tab[] = [
  "changes",
  "history",
  "files",
  "activity",
  "branches",
  "tags",
  "stashes",
  "remotes",
];
// the tab lives in the URL (?tab=history): it survives a reload and can be linked
const tab = computed<Tab>({
  get: () => {
    const t = String(route.query.tab ?? "");
    return (TABS as string[]).includes(t) ? (t as Tab) : "changes";
  },
  set: (t) =>
    void router.replace({
      query: { tab: t === "changes" ? undefined : t },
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
  { id: "files" as const, label: "Files", n: null },
  { id: "activity" as const, label: "Activity", n: null },
  {
    id: "branches" as const,
    label: "Branches",
    n: d.value?.branches.filter((b) => !b.remote).length ?? 0,
  },
  { id: "tags" as const, label: "Tags", n: d.value?.tags.length ?? 0 },
  { id: "stashes" as const, label: "Stashes", n: d.value?.stashes.length ?? 0 },
  { id: "remotes" as const, label: "Remotes", n: d.value?.remotes.length ?? 0 },
]);

// the sidebar, the top tab and the Overview read the store: keep its row in step
function applyWrite(a: GitWriteAnswer) {
  if (!detail.value) return;
  detail.value = { ...detail.value, changes: a.changes, repo: a.repo };
  git.upsert(a.repo);
}

const dirty = computed(() => {
  const c = d.value?.changes;
  return !!c && c.staged.length + c.unstaged.length + c.conflicts.length > 0;
});
// Files tab state and History's focus commit live in the URL too
const q = (k: string) => String(route.query[k] ?? "");
const fileQ = computed(() => q("file"));
const revQ = computed(() => q("rev"));
const lineQ = computed(() => Number(q("line")) || 0);
function openFile(file: string, rev = "", line = 0) {
  void router.push({
    query: {
      tab: "files",
      file,
      ...(rev ? { rev } : {}),
      ...(line ? { line: String(line) } : {}),
    },
  });
}
function openCommit(hash: string) {
  void router.push({ query: { tab: "history", commit: hash } });
}
/** History with the compare bar open: from → to (to defaults to HEAD) */
function openCompare(from: string, to = "HEAD") {
  void router.push({ query: { tab: "history", cmp: from, to } });
}

function applyDetail(x: GitRepoDetail) {
  detail.value = x;
  git.upsert(x.repo);
}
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
        @reload="load"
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
        <button
          v-if="ops.of(d.repo.id).length && !ops.open[d.repo.id]"
          type="button"
          class="ml-auto flex items-center gap-1.5 self-center rounded px-2 py-1 font-mono text-[11px] text-muted hover:bg-hover hover:text-fg"
          title="Show the git commands and terminals of this repository"
          @click="ops.open = { ...ops.open, [d.repo.id]: true }"
        >
          <span
            class="size-1.5 rounded-full"
            :class="ops.running(d.repo.id) ? 'animate-pulse bg-ok' : 'bg-dim'"
          />
          {{ ops.of(d.repo.id).length }}
          {{ ops.of(d.repo.id).length === 1 ? "session" : "sessions" }}
        </button>
        <span
          class="self-center pr-2 font-mono text-[11px] text-dim"
          :class="
            ops.of(d.repo.id).length && !ops.open[d.repo.id] ? '' : 'ml-auto'
          "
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
          @blame="(path, rev, line) => openFile(path, rev, line)"
        />

        <HistoryPanel
          v-else-if="tab === 'history'"
          :repo="d.repo"
          :branches="d.branches"
          :tags="d.tags"
          :write-enabled="d.write_enabled"
          :focus="q('commit')"
          :cmp-from="q('cmp')"
          :cmp-to="q('to')"
          @updated="applyDetail"
          @blame="(path, rev, line) => openFile(path, rev, line)"
        />

        <FilesPanel
          v-else-if="tab === 'files'"
          :repo="d.repo"
          :file="fileQ"
          :rev="revQ"
          :line="lineQ"
          @open="openFile"
          @commit="openCommit"
        />

        <ActivityPanel
          v-else-if="tab === 'activity'"
          :repo="d.repo"
          :tags="d.tags"
          @commit="openCommit"
        />

        <BranchesPanel
          v-else-if="tab === 'branches'"
          :repo="d.repo"
          :branches="d.branches"
          :write-enabled="d.write_enabled"
          :dirty="dirty"
          @updated="applyDetail"
          @compare="openCompare"
        />

        <TagsPanel
          v-else-if="tab === 'tags'"
          :repo="d.repo"
          :tags="d.tags"
          :remotes="d.remotes"
          :write-enabled="d.write_enabled"
          @updated="applyDetail"
          @commit="openCommit"
          @compare="openCompare"
        />

        <StashesPanel
          v-else-if="tab === 'stashes'"
          :repo="d.repo"
          :stashes="d.stashes"
          :write-enabled="d.write_enabled"
          :dirty="changeTotal > 0"
          @updated="applyDetail"
        />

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
      <OpsPanel :repo="d.repo" @finished="load" />
    </template>
  </div>
</template>
