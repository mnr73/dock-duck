<script setup lang="ts">
import { computed, ref, watch } from "vue";

import { IconClose, IconCompare, IconSwap } from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitComparison, GitDiff, GitRepo } from "@/api/types";
import { shortAgo } from "@/utils/git";

import DiffView from "./DiffView.vue";
import FileStatList from "./FileStatList.vue";

/**
 * Compare any two revisions (branches, tags, commits, HEAD): the commits each side
 * has that the other does not, and the files that differ, each with its diff. Files
 * are either what `to` changed since the two split (three dots, against the merge
 * base: "what would this branch bring") or the two trees as they are (two dots).
 */
const props = defineProps<{ repo: GitRepo; options: string[] }>();
const from = defineModel<string>("from", { required: true });
const to = defineModel<string>("to", { required: true });
const emit = defineEmits<{ pick: [hash: string]; close: [] }>();

const cmp = ref<GitComparison | null>(null);
const error = ref("");
const loading = ref(false);
const view = ref<"commits" | "files">("files");
// "since": against the merge base (what `to` brings); "direct": the two as they are
const fileMode = ref<"since" | "direct">("since");
const file = ref<string | null>(null);
const diff = ref<GitDiff | null>(null);

watch(
  [from, to, () => props.repo.id, fileMode],
  async ([f, t, , m]) => {
    file.value = null;
    if (!f || !t) return;
    loading.value = true;
    try {
      const c = await gitApi.compare(props.repo.id, f, t, m === "direct");
      if (f === from.value && t === to.value && m === fileMode.value) {
        cmp.value = c;
        error.value = "";
      }
    } catch (e) {
      cmp.value = null;
      error.value = errorMessage(e);
    } finally {
      loading.value = false;
    }
  },
  { immediate: true },
);

const totals = computed(() => {
  const fs = cmp.value?.files ?? [];
  return {
    add: fs.reduce((n, x) => n + Math.max(0, x.added), 0),
    del: fs.reduce((n, x) => n + Math.max(0, x.removed), 0),
  };
});
const label = (r: string) => (/^[0-9a-f]{40}$/.test(r) ? r.slice(0, 7) : r);
const sides = computed(() => {
  const c = cmp.value;
  if (!c) return [];
  return [
    { key: "to", name: label(to.value), list: c.commits, total: c.ahead },
    {
      key: "from",
      name: label(from.value),
      list: c.behind_commits ?? [],
      total: c.behind,
    },
  ];
});

async function openFile(path: string) {
  if (file.value === path) return void (file.value = null);
  file.value = path;
  diff.value = null;
  const c = cmp.value;
  const base = c?.direct ? from.value : c?.merge_base;
  if (!base) return;
  try {
    const d = await gitApi.diff(props.repo.id, "range", path, {
      from: base,
      to: to.value,
    });
    if (file.value === path) diff.value = d;
  } catch (e) {
    error.value = errorMessage(e);
  }
}
function swap() {
  [from.value, to.value] = [to.value, from.value];
}
const now = new Date();
</script>

<template>
  <section
    aria-label="Compare"
    class="flex max-h-[45vh] min-h-0 flex-col border-b border-info/30 bg-info/5"
  >
    <div
      class="flex flex-wrap items-center gap-x-2.5 gap-y-1.5 px-3 py-2 text-[12.5px]"
    >
      <IconCompare class="size-3.5 text-info-fg" />
      <span>Base</span>
      <input
        v-model.lazy="from"
        list="dd-cmp-refs"
        aria-label="Compare from"
        title="Base: what you compare against (a branch, tag, commit or HEAD)"
        class="h-[26px] w-[170px] rounded-md border border-line-strong bg-app px-2 font-mono text-[12px] text-info-fg"
      />
      <button
        type="button"
        title="Swap the two sides"
        aria-label="Swap"
        class="grid size-6 place-items-center rounded text-muted hover:bg-hover hover:text-fg"
        @click="swap"
      >
        <IconSwap class="size-3.5" />
      </button>
      <span>Target</span>
      <input
        v-model.lazy="to"
        list="dd-cmp-refs"
        aria-label="Compare to"
        title="Target: what you look at (a branch, tag, commit or HEAD)"
        class="h-[26px] w-[170px] rounded-md border border-line-strong bg-app px-2 font-mono text-[12px] text-info-fg"
      />
      <datalist id="dd-cmp-refs">
        <option v-for="o in options" :key="o" :value="o" />
      </datalist>
      <Spinner v-if="loading" class="size-3.5" />
      <span v-else-if="cmp" class="text-fg/80">
        <b>{{ label(to) }}</b> has {{ cmp.ahead }}
        {{ cmp.ahead === 1 ? "commit" : "commits" }} not in
        <b>{{ label(from) }}</b>, which has {{ cmp.behind }} not in
        <b>{{ label(to) }}</b>
        · {{ cmp.files.length }} {{ cmp.files.length === 1 ? "file" : "files" }}
        <span class="font-mono text-[11.5px]"
          ><span class="text-ok-fg">+{{ totals.add }}</span>
          <span class="text-err-fg">−{{ totals.del }}</span></span
        >
      </span>
      <span class="ml-auto flex gap-1.5">
        <div
          v-if="view === 'files'"
          role="radiogroup"
          aria-label="Files"
          class="flex rounded-[6px] border border-line-strong p-0.5"
        >
          <button
            v-for="o in [
              {
                id: 'since',
                label: 'Since split',
                tip: `What ${label(to)} changed since it split from ${label(from)} (three dots, like a pull request)`,
              },
              {
                id: 'direct',
                label: 'Direct',
                tip: `${label(from)} and ${label(to)} as they are now (two dots): changes on both sides`,
              },
            ] as const"
            :key="o.id"
            type="button"
            role="radio"
            :title="o.tip"
            :aria-checked="fileMode === o.id"
            class="h-5 rounded px-2 text-[11.5px]"
            :class="
              fileMode === o.id
                ? 'bg-raised text-fg'
                : 'text-muted hover:text-fg'
            "
            @click="fileMode = o.id"
          >
            {{ o.label }}
          </button>
        </div>
        <div
          role="radiogroup"
          aria-label="Show"
          class="flex rounded-[6px] border border-line-strong p-0.5"
        >
          <button
            v-for="o in ['files', 'commits'] as const"
            :key="o"
            type="button"
            role="radio"
            :aria-checked="view === o"
            class="h-5 rounded px-2 text-[11.5px] capitalize"
            :class="
              view === o ? 'bg-raised text-fg' : 'text-muted hover:text-fg'
            "
            @click="view = o"
          >
            {{ o }}
          </button>
        </div>
        <button
          type="button"
          aria-label="Exit compare"
          class="grid size-6 place-items-center rounded text-muted hover:bg-hover hover:text-fg"
          @click="emit('close')"
        >
          <IconClose class="size-3.5" />
        </button>
      </span>
    </div>
    <p
      v-if="error"
      class="mx-3 mb-2 rounded-md border border-danger-line bg-danger-bg p-2 text-[12px] text-err-fg"
    >
      {{ error }}
    </p>
    <div v-else-if="cmp" class="min-h-0 overflow-auto px-2 pb-2">
      <p
        v-if="!cmp.merge_base && !cmp.direct && view === 'files'"
        class="p-3 text-[12px] text-muted"
      >
        These two share no history: switch to <b>Direct</b> to see how they
        differ.
      </p>
      <template v-else-if="view === 'files'">
        <FileStatList :files="cmp.files" :open="file" @open="openFile">
          <template #open="{ path }">
            <div
              class="mx-1 mt-0.5 mb-2 flex max-h-[360px] flex-col overflow-hidden rounded-md border border-line bg-app"
            >
              <DiffView v-if="diff && file === path" :diff="diff" compact />
              <div v-else class="flex items-center gap-2 p-3 text-muted">
                <Spinner class="size-3.5" /> Loading…
              </div>
            </div>
          </template>
        </FileStatList>
        <p v-if="!cmp.files.length" class="p-3 text-[12px] text-muted">
          No file differs.
        </p>
      </template>
      <div v-else-if="view === 'commits'" class="flex flex-col gap-2">
        <div v-for="side in sides" :key="side.key">
          <h4
            class="flex items-center gap-1.5 px-2 pt-1 pb-0.5 text-[11.5px] font-semibold text-muted"
          >
            Only in <span class="font-mono text-info-fg">{{ side.name }}</span>
            <span class="font-mono font-normal">{{ side.total }}</span>
          </h4>
          <ul>
            <li v-for="c in side.list" :key="c.hash">
              <button
                type="button"
                class="flex h-7 w-full items-center gap-2.5 rounded px-2 text-left text-[12.5px] hover:bg-hover/60"
                @click="emit('pick', c.hash)"
              >
                <span class="font-mono text-[11.5px] text-muted">{{
                  c.short
                }}</span>
                <span class="min-w-0 flex-1 truncate">{{ c.subject }}</span>
                <span class="shrink-0 text-[11.5px] text-muted"
                  >{{ c.author }} · {{ shortAgo(c.time, now) }}</span
                >
              </button>
            </li>
            <li v-if="!side.list.length" class="px-2 py-1 text-[12px] text-dim">
              None.
            </li>
            <li
              v-if="side.total > side.list.length"
              class="px-2 py-1 text-[11.5px] text-dim"
            >
              Showing the newest {{ side.list.length }} of {{ side.total }}.
            </li>
          </ul>
        </div>
      </div>
    </div>
  </section>
</template>
