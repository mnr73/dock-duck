<script setup lang="ts">
import { computed, ref, watch } from "vue";

import { IconClose, IconCompare } from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitComparison, GitDiff, GitRepo } from "@/api/types";
import { shortAgo } from "@/utils/git";

import DiffView from "./DiffView.vue";
import FileStatList from "./FileStatList.vue";

/**
 * Compare two revisions: what `to` has that `from` does not (commits), and the files
 * changed since they split (against the merge base), each with its diff.
 */
const props = defineProps<{ repo: GitRepo; options: string[] }>();
const from = defineModel<string>("from", { required: true });
const to = defineModel<string>("to", { required: true });
const emit = defineEmits<{ pick: [hash: string]; close: [] }>();

const cmp = ref<GitComparison | null>(null);
const error = ref("");
const loading = ref(false);
const view = ref<"commits" | "files">("files");
const file = ref<string | null>(null);
const diff = ref<GitDiff | null>(null);

watch(
  [from, to, () => props.repo.id],
  async ([f, t]) => {
    file.value = null;
    if (!f || !t) return;
    loading.value = true;
    try {
      const c = await gitApi.compare(props.repo.id, f, t);
      if (f === from.value && t === to.value) {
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

async function openFile(path: string) {
  if (file.value === path) return void (file.value = null);
  file.value = path;
  diff.value = null;
  const c = cmp.value;
  if (!c?.merge_base) return;
  try {
    const d = await gitApi.diff(props.repo.id, "range", path, {
      from: c.merge_base,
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
      <span>Comparing</span>
      <input
        v-model.lazy="from"
        list="dd-cmp-refs"
        aria-label="Compare from"
        class="h-[26px] w-[170px] rounded-md border border-line-strong bg-app px-2 font-mono text-[12px] text-info-fg"
      />
      <button
        type="button"
        title="Swap the two sides"
        aria-label="Swap"
        class="grid size-6 place-items-center rounded text-muted hover:bg-hover hover:text-fg"
        @click="swap"
      >
        ⇄
      </button>
      <input
        v-model.lazy="to"
        list="dd-cmp-refs"
        aria-label="Compare to"
        class="h-[26px] w-[170px] rounded-md border border-line-strong bg-app px-2 font-mono text-[12px] text-info-fg"
      />
      <datalist id="dd-cmp-refs">
        <option v-for="o in options" :key="o" :value="o" />
      </datalist>
      <Spinner v-if="loading" class="size-3.5" />
      <span v-else-if="cmp" class="text-fg/80">
        <b>{{ label(to) }}</b> has {{ cmp.ahead }}
        {{ cmp.ahead === 1 ? "commit" : "commits" }} not in
        <b>{{ label(from) }}</b><template v-if="cmp.behind">
          ({{ cmp.behind }} the other way)</template
        >
        · {{ cmp.files.length }} files
        <span class="font-mono text-[11.5px]"
          ><span class="text-ok-fg">+{{ totals.add }}</span>
          <span class="text-err-fg">−{{ totals.del }}</span></span
        >
      </span>
      <span class="ml-auto flex gap-1.5">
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
      <p v-if="!cmp.merge_base" class="p-3 text-[12px] text-muted">
        These two share no history.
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
      <ul v-else>
        <li v-for="c in cmp.commits" :key="c.hash">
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
        <li v-if="!cmp.commits.length" class="p-3 text-[12px] text-muted">
          No commits.
        </li>
        <li
          v-if="cmp.ahead > cmp.commits.length"
          class="px-2 py-1 text-[11.5px] text-dim"
        >
          Showing the newest {{ cmp.commits.length }} of {{ cmp.ahead }}.
        </li>
      </ul>
    </div>
  </section>
</template>
