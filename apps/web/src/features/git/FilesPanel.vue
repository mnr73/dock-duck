<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";

import { onKeyStroke, useStorage } from "@vueuse/core";

import { IconFileText, IconSearch } from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitFileList, GitRepo } from "@/api/types";
import { findFiles, splitPath } from "@/utils/reading";

import FileView from "./FileView.vue";

/**
 * The Files tab: every file of HEAD (or a revision) with a fuzzy finder, and the
 * chosen file's blame or history beside it. The file, revision and line live in
 * the URL (?file=&rev=&line=) so a diff or a link can open them.
 */
const props = defineProps<{
  repo: GitRepo;
  file: string;
  rev: string;
  line: number;
}>();
const emit = defineEmits<{
  open: [file: string, rev: string, line: number];
  commit: [hash: string];
}>();

const list = ref<GitFileList | null>(null);
const error = ref("");
const loading = ref(false);
const q = ref("");
const recent = useStorage<Record<string, string[]>>(
  "dockduck.git.recentFiles",
  {},
);
const input = ref<HTMLInputElement | null>(null);

async function load() {
  loading.value = true;
  error.value = "";
  try {
    list.value = await gitApi.files(props.repo.id, props.rev);
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    loading.value = false;
  }
}
watch(
  () => [props.repo.id, props.rev, props.repo.head] as const,
  () => void load(),
  { immediate: true },
);

const recentHere = computed(() =>
  (recent.value[props.repo.id] ?? []).filter((f) =>
    list.value?.files.includes(f),
  ),
);
const shown = computed(() => {
  if (!list.value) return [];
  if (!q.value.trim() && recentHere.value.length) {
    const rest = list.value.files.filter((f) => !recentHere.value.includes(f));
    return [...recentHere.value, ...rest].slice(0, 300);
  }
  return findFiles(list.value.files, q.value, 300);
});
const active = ref(0);
watch(q, () => (active.value = 0));

function open(f: string) {
  const r = (recent.value[props.repo.id] ?? []).filter((x) => x !== f);
  recent.value = { ...recent.value, [props.repo.id]: [f, ...r].slice(0, 8) };
  emit("open", f, props.rev, 0);
}
function onKey(e: KeyboardEvent) {
  if (e.key === "ArrowDown")
    active.value = Math.min(active.value + 1, shown.value.length - 1);
  else if (e.key === "ArrowUp") active.value = Math.max(active.value - 1, 0);
  else if (e.key === "Enter" && shown.value[active.value])
    open(shown.value[active.value]!);
  else return;
  e.preventDefault();
  void nextTick(() =>
    document
      .querySelector(`[data-file-idx="${active.value}"]`)
      ?.scrollIntoView({ block: "nearest" }),
  );
}
// "t" jumps to the finder, like GitHub's file finder
onKeyStroke("t", (e) => {
  const el = e.target as HTMLElement | null;
  if (el?.closest("input,textarea,select,.cm-editor,.xterm,[contenteditable]"))
    return;
  e.preventDefault();
  input.value?.focus();
});

function mark(f: string): { dir: string; name: string } {
  return splitPath(f);
}
</script>

<template>
  <div class="flex h-full min-h-0">
    <aside
      aria-label="Files"
      class="flex w-[300px] shrink-0 flex-col border-r border-line bg-sidebar"
    >
      <label
        class="m-2 flex h-7 items-center gap-1.5 rounded-md border border-line-strong bg-app px-2 text-muted focus-within:border-accent"
      >
        <IconSearch class="size-3.5" />
        <input
          ref="input"
          v-model="q"
          aria-label="Find a file"
          :placeholder="
            list
              ? `Find among ${list.files.length.toLocaleString()} files (t)`
              : 'Find a file (t)'
          "
          class="min-w-0 flex-1 bg-transparent text-[12px] text-fg"
          @keydown="onKey"
        />
      </label>
      <div
        v-if="loading && !list"
        class="flex items-center gap-2 p-3 text-muted"
      >
        <Spinner class="size-3.5" /> Reading…
      </div>
      <p v-else-if="error" class="m-2 text-[12px] text-err-fg">{{ error }}</p>
      <ul
        v-else
        role="listbox"
        aria-label="Matching files"
        class="min-h-0 flex-1 overflow-auto pb-2"
      >
        <li
          v-if="!q.trim() && recentHere.length"
          class="px-3 pt-1 pb-0.5 text-[10.5px] font-semibold tracking-wide text-dim uppercase"
        >
          Recent
        </li>
        <li
          v-for="(f, i) in shown"
          :key="f"
          role="option"
          :data-file-idx="i"
          :aria-selected="f === file"
          :title="f"
          class="flex cursor-pointer items-center gap-1.5 px-3 py-[3px] font-mono text-[11.5px]"
          :class="[
            f === file
              ? 'bg-accent-soft text-fg'
              : i === active && q
                ? 'bg-hover'
                : 'hover:bg-hover',
            !q.trim() && recentHere.length && i === recentHere.length
              ? 'mt-1 border-t border-line pt-1'
              : '',
          ]"
          @click="open(f)"
        >
          <IconFileText class="size-3.5 shrink-0 text-dim" />
          <span class="flex min-w-0 items-baseline gap-2">
            <span class="shrink-0 font-medium">{{ mark(f).name }}</span>
            <span class="truncate text-[10.5px] text-muted">{{
              mark(f).dir.replace(/\/$/, "")
            }}</span>
          </span>
        </li>
        <li
          v-if="list && !shown.length"
          class="px-3 py-2 text-[12px] text-muted"
        >
          No file matches.
        </li>
        <li
          v-if="list && list.files.length > shown.length && shown.length >= 300"
          class="px-3 py-2 text-[11px] text-dim"
        >
          Showing the best 300; type to narrow.
        </li>
      </ul>
    </aside>
    <FileView
      v-if="file"
      :repo="repo"
      :path="file"
      :rev="rev"
      :line="line"
      @commit="(h) => emit('commit', h)"
      @rev="(r, p) => emit('open', p, r, 0)"
    />
    <div v-else class="grid flex-1 place-items-center text-center text-muted">
      <div>
        <IconFileText class="mx-auto mb-2 size-8 text-dim" />
        <p>Pick a file to see who changed each line and its history.</p>
        <p class="mt-1 text-[12px] text-dim">
          Press
          <kbd class="rounded border border-line-strong px-1 font-mono">t</kbd>
          to find one.
        </p>
      </div>
    </div>
  </div>
</template>
