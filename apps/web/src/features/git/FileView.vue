<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue";

import type { Language } from "@codemirror/language";
import { useStorage } from "@vueuse/core";

import { IconBlame, IconFileHistory } from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitBlame, GitDiff, GitFileHistory, GitRepo } from "@/api/types";
import { avatarHue, initials, shortAgo } from "@/utils/git";
import {
  ageScale,
  blameBlocks,
  isUncommitted,
  splitPath,
} from "@/utils/reading";
import { type Token, languageFor, tokenize } from "@/utils/syntax";

import DiffView from "./DiffView.vue";

/**
 * One file read the GitLens way: Blame (who last changed each line, how old it is,
 * the commit on hover) or History (every commit that touched it, through renames,
 * each with its diff). Reads the committed file only.
 */
const props = defineProps<{
  repo: GitRepo;
  path: string;
  /** a revision to read at ("" = HEAD) */
  rev?: string;
  /** a line to scroll to and highlight (from a diff) */
  line?: number;
}>();
const emit = defineEmits<{
  /** open a commit in History */
  commit: [hash: string];
  /** read the file at another revision (from a history row) */
  rev: [rev: string, path: string];
}>();

const mode = useStorage<"blame" | "history">("dockduck.git.fileMode", "blame");
const now = new Date();

// ---- blame ----
const blame = ref<GitBlame | null>(null);
const blameErr = ref("");
const blameLoading = ref(false);
async function loadBlame() {
  blameLoading.value = true;
  blameErr.value = "";
  try {
    blame.value = await gitApi.blame(props.repo.id, props.path, props.rev);
  } catch (e) {
    blame.value = null;
    blameErr.value = errorMessage(e);
  } finally {
    blameLoading.value = false;
  }
}
const blocks = computed(() => (blame.value ? blameBlocks(blame.value) : []));

// syntax colours for the whole file (one parse); plain until the parser is loaded
const lang = shallowRef<Language | null>(null);
watch(
  () => props.path,
  async (p) => {
    lang.value = null;
    const l = await languageFor(p);
    if (p === props.path) lang.value = l;
  },
  { immediate: true },
);
const coloured = computed<Token[][]>(() => {
  const b = blame.value;
  if (!b || !lang.value || b.lines.length > 20000) return [];
  return tokenize(b.lines.map((l) => l.text).join("\n"), lang.value);
});
const age = computed(() => (blame.value ? ageScale(blame.value) : () => 0));
/** first line of each block -> the block (the gutter label shows once per block) */
const blockAt = computed(() => new Map(blocks.value.map((b) => [b.start, b])));
const hovered = ref<string | null>(null);
const people = computed(() => {
  const m = new Map<string, { name: string; lines: number }>();
  for (const l of blame.value?.lines ?? []) {
    const c = blame.value!.commits[l.hash];
    const k = c?.author || "?";
    const e = m.get(k) ?? { name: k, lines: 0 };
    e.lines++;
    m.set(k, e);
  }
  return [...m.values()].sort((a, b) => b.lines - a.lines);
});

// ---- history ----
const hist = ref<GitFileHistory | null>(null);
const histErr = ref("");
const histLoading = ref(false);
const openHash = ref<string | null>(null);
const diff = ref<GitDiff | null>(null);
async function loadHistory(more = false) {
  histLoading.value = true;
  histErr.value = "";
  try {
    const page = await gitApi.fileLog(props.repo.id, props.path, {
      rev: props.rev,
      skip: more ? (hist.value?.commits.length ?? 0) : 0,
      limit: 100,
    });
    hist.value =
      more && hist.value
        ? { commits: [...hist.value.commits, ...page.commits], more: page.more }
        : page;
  } catch (e) {
    histErr.value = errorMessage(e);
  } finally {
    histLoading.value = false;
  }
}
async function toggleDiff(hash: string, path: string) {
  if (openHash.value === hash) {
    openHash.value = null;
    return;
  }
  openHash.value = hash;
  diff.value = null;
  try {
    diff.value = await gitApi.diff(props.repo.id, "commit", path, { to: hash });
  } catch (e) {
    histErr.value = errorMessage(e);
  }
}

const scroller = ref<HTMLElement | null>(null);
watch(
  () => [props.repo.id, props.path, props.rev, mode.value] as const,
  async ([, , , m], old) => {
    const fileChanged =
      !old ||
      old[0] !== props.repo.id ||
      old[1] !== props.path ||
      old[2] !== props.rev;
    if (fileChanged) {
      blame.value = null;
      hist.value = null;
      openHash.value = null;
    }
    if (m === "blame" && !blame.value) await loadBlame();
    if (m === "history" && !hist.value) await loadHistory();
    if (m === "blame" && props.line) scrollToLine(props.line);
  },
  { immediate: true },
);
function scrollToLine(n: number) {
  requestAnimationFrame(() => {
    const el = scroller.value?.querySelector<HTMLElement>(`[data-line="${n}"]`);
    el?.scrollIntoView({ block: "center" });
  });
}
watch(
  () => props.line,
  (n) => n && mode.value === "blame" && scrollToLine(n),
);

const name = computed(() => splitPath(props.path));
function blameAt(hash: string, path: string) {
  mode.value = "blame";
  emit("rev", hash, path);
}
const date = (t: number) => new Date(t * 1000).toLocaleString();
</script>

<template>
  <section
    class="flex h-full min-h-0 min-w-0 flex-1 flex-col"
    :aria-label="`File ${path}`"
  >
    <header
      class="flex flex-wrap items-center gap-2 border-b border-line px-3 py-2"
    >
      <span class="min-w-0 truncate font-mono text-[12.5px]" :title="path"
        ><span class="text-muted">{{ name.dir }}</span
        ><span class="font-semibold">{{ name.name }}</span></span
      >
      <span
        v-if="rev"
        class="rounded bg-raised px-1.5 font-mono text-[11px] text-muted"
        title="Read at this revision"
        >@ {{ rev.length === 40 ? rev.slice(0, 7) : rev }}</span
      >
      <div
        role="tablist"
        aria-label="View"
        class="ml-auto flex rounded-md border border-line-strong p-0.5"
      >
        <button
          v-for="m in [
            { id: 'blame' as const, label: 'Blame', icon: IconBlame },
            { id: 'history' as const, label: 'History', icon: IconFileHistory },
          ]"
          :key="m.id"
          type="button"
          role="tab"
          :aria-selected="mode === m.id"
          class="flex h-6 items-center gap-1.5 rounded px-2 text-[12px]"
          :class="
            mode === m.id
              ? 'bg-raised font-semibold text-fg'
              : 'text-muted hover:text-fg'
          "
          @click="mode = m.id"
        >
          <component :is="m.icon" class="size-3.5" /> {{ m.label }}
        </button>
      </div>
    </header>

    <!-- blame -->
    <template v-if="mode === 'blame'">
      <div
        v-if="blameLoading && !blame"
        class="flex items-center gap-2 p-5 text-muted"
      >
        <Spinner class="size-4" /> Reading…
      </div>
      <p
        v-else-if="blameErr"
        class="m-4 rounded-md border border-danger-line bg-danger-bg p-3 text-[12.5px] text-err-fg"
      >
        {{ blameErr }}
      </p>
      <p v-else-if="blame?.binary" class="p-6 text-center text-muted">
        A binary file has no lines to blame.
      </p>
      <template v-else-if="blame">
        <div
          class="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line px-3 py-1.5 text-[11.5px] text-muted"
        >
          <span
            >{{ blame.lines.length.toLocaleString() }} lines ·
            {{ blocks.length }} blocks ·
            {{ Object.keys(blame.commits).length }} commits</span
          >
          <span
            v-for="p in people.slice(0, 4)"
            :key="p.name"
            class="flex items-center gap-1"
          >
            <span
              class="dd-avatar grid size-4 place-items-center rounded-full text-[8px] font-bold"
              :style="{ '--h': avatarHue(p.name) }"
              >{{ initials(p.name) }}</span
            >
            {{ p.name }}
            <span class="font-mono"
              >{{ Math.round((p.lines / blame.lines.length) * 100) }}%</span
            >
          </span>
          <span
            class="ml-auto flex items-center gap-1"
            title="Age of the last change: newest to oldest in this file"
          >
            new
            <span
              v-for="a in 10"
              :key="a"
              class="dd-age h-2.5 w-3 rounded-[2px]"
              :class="`dd-age-${a - 1}`"
            />
            old
          </span>
        </div>
        <p
          v-if="blame.truncated"
          class="border-b border-line px-3 py-1 text-[11.5px] text-warn-fg"
        >
          Only the first {{ blame.lines.length.toLocaleString() }} lines are
          shown.
        </p>
        <div
          ref="scroller"
          class="min-h-0 flex-1 overflow-auto font-mono text-[12px] leading-[19px]"
          role="table"
          aria-label="Blame"
        >
          <div
            v-for="(l, i) in blame.lines"
            :key="i"
            role="row"
            :data-line="i + 1"
            class="dd-blame-cols grid min-w-[640px]"
            :class="[
              hovered === l.hash ? 'bg-hover' : '',
              line === i + 1 ? 'bg-accent-soft' : '',
              blockAt.has(i + 1) && i > 0 ? 'border-t border-line/60' : '',
            ]"
            @mouseenter="hovered = l.hash"
            @mouseleave="hovered = null"
          >
            <span role="cell" class="dd-age" :class="`dd-age-${age(l.hash)}`" />
            <span
              role="cell"
              class="flex min-w-0 items-center gap-1.5 border-r border-line/60 px-2 font-sans text-[11.5px]"
            >
              <template v-if="blockAt.has(i + 1)">
                <template v-if="isUncommitted(l.hash)">
                  <span class="text-warn-fg">Not committed yet</span>
                </template>
                <button
                  v-else
                  type="button"
                  class="flex min-w-0 flex-1 items-center gap-1.5 text-left hover:text-accent-text"
                  :title="`${l.hash.slice(0, 7)} ${blame.commits[l.hash]?.subject}\n${blame.commits[l.hash]?.author} · ${date(blame.commits[l.hash]?.time ?? 0)}${blame.commits[l.hash]?.path ? `\nthen named ${blame.commits[l.hash]?.path}` : ''}\nClick to open in History`"
                  @click="emit('commit', l.hash)"
                >
                  <span class="truncate text-fg/85">{{
                    blame.commits[l.hash]?.subject
                  }}</span>
                  <span class="ml-auto shrink-0 text-muted"
                    >{{ blame.commits[l.hash]?.author.split(" ")[0] }} ·
                    {{ shortAgo(blame.commits[l.hash]?.time ?? 0, now) }}</span
                  >
                </button>
              </template>
            </span>
            <span role="cell" class="pr-2 text-right text-dim select-none">{{
              i + 1
            }}</span>
            <span role="cell" class="pl-2 break-all whitespace-pre-wrap"
              ><template v-if="coloured[i]"
                ><span
                  v-for="(tk, ti) in coloured[i]"
                  :key="ti"
                  :class="tk.cls"
                  >{{ tk.text }}</span
                ></template
              ><template v-else>{{ l.text }}</template></span
            >
          </div>
        </div>
      </template>
    </template>

    <!-- history -->
    <template v-else>
      <div
        v-if="histLoading && !hist"
        class="flex items-center gap-2 p-5 text-muted"
      >
        <Spinner class="size-4" /> Reading…
      </div>
      <p
        v-else-if="histErr && !hist"
        class="m-4 rounded-md border border-danger-line bg-danger-bg p-3 text-[12.5px] text-err-fg"
      >
        {{ histErr }}
      </p>
      <div v-else-if="hist" class="min-h-0 flex-1 overflow-auto">
        <p v-if="!hist.commits.length" class="p-6 text-center text-muted">
          No commit touched this file.
        </p>
        <template v-for="c in hist.commits" :key="c.hash">
          <div
            class="dd-filelog-cols group/fl grid min-h-9 cursor-pointer items-center gap-3 border-b border-line/60 px-3 text-[12.5px] hover:bg-hover"
            :class="openHash === c.hash ? 'bg-hover' : ''"
            role="button"
            tabindex="0"
            :aria-expanded="openHash === c.hash"
            @click="toggleDiff(c.hash, c.path)"
            @keydown.enter="toggleDiff(c.hash, c.path)"
          >
            <span class="font-mono text-[11.5px] text-muted">{{
              c.short
            }}</span>
            <span class="flex min-w-0 flex-col">
              <span class="truncate">{{ c.subject }}</span>
              <span
                v-if="c.old_path"
                class="truncate font-mono text-[11px] text-info-fg"
                >renamed from {{ c.old_path }}</span
              >
              <span
                v-else-if="c.path !== path"
                class="truncate font-mono text-[11px] text-dim"
                >as {{ c.path }}</span
              >
            </span>
            <span class="flex min-w-0 items-center gap-1.5 text-muted">
              <span
                class="dd-avatar grid size-5 shrink-0 place-items-center rounded-full text-[9px] font-bold"
                :style="{ '--h': avatarHue(c.author) }"
                >{{ initials(c.author) }}</span
              >
              <span class="truncate">{{ c.author }}</span>
            </span>
            <span class="font-mono text-[11px] whitespace-nowrap">
              <template v-if="c.added < 0"
                ><span class="text-dim">binary</span></template
              >
              <template v-else
                ><span class="text-ok-fg">+{{ c.added }}</span>
                <span class="text-err-fg">−{{ c.removed }}</span></template
              >
            </span>
            <span
              class="text-right font-mono text-[11px] text-muted"
              :title="date(c.time)"
              >{{ shortAgo(c.time, now) }}</span
            >
          </div>
          <div v-if="openHash === c.hash" class="border-b border-line bg-app">
            <div class="flex gap-2 px-3 py-1.5 text-[11.5px]">
              <button
                type="button"
                class="text-accent-text hover:underline"
                @click="emit('commit', c.hash)"
              >
                Open in History
              </button>
              <button
                type="button"
                class="text-accent-text hover:underline"
                @click="blameAt(c.hash, c.path)"
              >
                Blame at this commit
              </button>
            </div>
            <div
              v-if="!diff"
              class="flex items-center gap-2 px-3 pb-3 text-muted"
            >
              <Spinner class="size-3.5" /> Reading…
            </div>
            <DiffView v-else :diff="diff" compact />
          </div>
        </template>
        <div v-if="hist.more" class="p-3 text-center">
          <button
            type="button"
            :disabled="histLoading"
            class="h-7 rounded-md border border-line-strong px-3 text-[12px] hover:bg-hover"
            @click="loadHistory(true)"
          >
            {{ histLoading ? "Reading…" : "Older commits" }}
          </button>
        </div>
      </div>
    </template>
  </section>
</template>
