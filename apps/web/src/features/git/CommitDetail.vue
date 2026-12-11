<script setup lang="ts">
import { computed, ref, watch } from "vue";

import { useClipboard } from "@vueuse/core";
import { toast } from "vue-sonner";

import { IconClose, IconCompare, IconCopy } from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitCommitDetail, GitDiff, GitRepo } from "@/api/types";
import { avatarHue, initials } from "@/utils/git";

import DiffView from "./DiffView.vue";
import FileStatList from "./FileStatList.vue";

/** The right-hand panel of History: one commit's message, people, parents and files. */
const props = defineProps<{ repo: GitRepo; sha: string }>();
const emit = defineEmits<{
  pick: [hash: string];
  compare: [hash: string];
  close: [];
}>();

const detail = ref<GitCommitDetail | null>(null);
const error = ref("");
const file = ref<string | null>(null);
const diff = ref<GitDiff | null>(null);
const diffLoading = ref(false);

watch(
  () => [props.repo.id, props.sha] as const,
  async ([id, sha]) => {
    file.value = null;
    diff.value = null;
    try {
      const d = await gitApi.show(id, sha);
      if (sha === props.sha) {
        detail.value = d;
        error.value = "";
      }
    } catch (e) {
      error.value = errorMessage(e);
    }
  },
  { immediate: true },
);

const totals = computed(() => {
  const f = detail.value?.files ?? [];
  return {
    add: f.reduce((n, x) => n + Math.max(0, x.added), 0),
    del: f.reduce((n, x) => n + Math.max(0, x.removed), 0),
  };
});

async function openFile(path: string) {
  if (file.value === path) {
    file.value = null;
    return;
  }
  file.value = path;
  diff.value = null;
  diffLoading.value = true;
  try {
    const d = await gitApi.diff(props.repo.id, "commit", path, {
      to: props.sha,
    });
    if (file.value === path) diff.value = d;
  } catch (e) {
    toast.error("Couldn’t read the diff", { description: errorMessage(e) });
  } finally {
    diffLoading.value = false;
  }
}

const { copy } = useClipboard({ legacy: true });
async function copyHash() {
  await copy(detail.value?.hash ?? props.sha);
  toast.success("Hash copied");
}
const date = (s: number) => new Date(s * 1000).toLocaleString();
</script>

<template>
  <aside
    aria-label="Commit details"
    class="flex h-full min-h-[320px] max-w-full min-w-0 flex-[1_1_380px] flex-col border-l border-line bg-sidebar"
  >
    <p
      v-if="error"
      class="m-4 rounded-md border border-danger-line bg-danger-bg p-3 text-[12.5px] text-err-fg"
    >
      {{ error }}
    </p>
    <div v-else-if="!detail" class="flex items-center gap-2 p-5 text-muted">
      <Spinner class="size-4" /> Reading…
    </div>
    <template v-else>
      <div class="flex flex-col gap-2 border-b border-line px-3.5 py-3">
        <div class="flex items-center gap-1.5">
          <span class="rounded bg-raised px-1.5 font-mono text-[12px]">{{
            detail.short
          }}</span>
          <button
            type="button"
            aria-label="Copy hash"
            title="Copy the full hash"
            class="grid size-[22px] place-items-center rounded text-muted hover:bg-hover hover:text-fg"
            @click="copyHash"
          >
            <IconCopy class="size-3.5" />
          </button>
          <button
            type="button"
            title="Compare this commit with HEAD"
            class="ml-1 flex h-[22px] items-center gap-1 rounded px-1.5 text-[11.5px] text-muted hover:bg-hover hover:text-fg"
            @click="emit('compare', detail.hash)"
          >
            <IconCompare class="size-3" /> Compare with HEAD
          </button>
          <button
            type="button"
            aria-label="Close details"
            class="ml-auto grid size-[22px] place-items-center rounded text-muted hover:bg-hover hover:text-fg"
            @click="emit('close')"
          >
            <IconClose class="size-3.5" />
          </button>
        </div>
        <h2 class="text-[14px] leading-snug font-semibold break-words">
          {{ detail.subject }}
        </h2>
        <p
          v-if="detail.body"
          class="max-h-[160px] overflow-auto text-[12.5px] break-words whitespace-pre-line text-fg/75"
        >
          {{ detail.body }}
        </p>
        <div class="dd-kv grid gap-x-2 gap-y-1 text-[12px]">
          <span class="text-muted">Author</span>
          <span class="flex min-w-0 items-center gap-1.5">
            <span
              class="dd-avatar grid size-[18px] shrink-0 place-items-center rounded-full text-[8.5px] font-semibold"
              :style="{ '--h': avatarHue(detail.author) }"
              >{{ initials(detail.author) }}</span
            >
            <span class="truncate" :title="detail.email">{{
              detail.author
            }}</span>
            <span class="shrink-0 text-muted">· {{ date(detail.time) }}</span>
          </span>
          <template
            v-if="
              detail.committer !== detail.author ||
              detail.commit_time !== detail.time
            "
          >
            <span class="text-muted">Committer</span>
            <span class="truncate"
              >{{ detail.committer }}
              <span class="text-muted"
                >· {{ date(detail.commit_time) }}</span
              ></span
            >
          </template>
          <span class="text-muted">{{
            detail.parents.length > 1 ? "Parents" : "Parent"
          }}</span>
          <span class="flex flex-wrap gap-2">
            <button
              v-for="p in detail.parents"
              :key="p"
              type="button"
              class="font-mono text-accent-text underline underline-offset-2 hover:text-fg"
              @click="emit('pick', p)"
            >
              {{ p.slice(0, 7) }}
            </button>
            <span v-if="!detail.parents.length" class="text-muted"
              >none (first commit)</span
            >
          </span>
        </div>
      </div>
      <div
        class="flex justify-between px-3.5 pt-2 pb-1 text-[11.5px] text-muted"
      >
        <span
          >{{ detail.files.length }}
          {{ detail.files.length === 1 ? "file" : "files" }} changed</span
        >
        <span class="font-mono"
          ><span class="text-ok-fg">+{{ totals.add }}</span>
          <span class="text-err-fg">−{{ totals.del }}</span></span
        >
      </div>
      <div class="min-h-0 flex-1 overflow-auto px-1.5 pb-3">
        <FileStatList :files="detail.files" :open="file" @open="openFile">
          <template #open="{ path }">
            <div
              class="mx-1 mt-0.5 mb-2 flex max-h-[420px] flex-col overflow-hidden rounded-md border border-line"
            >
              <DiffView v-if="diff && file === path" :diff="diff" compact />
              <div
                v-else-if="diffLoading"
                class="flex items-center gap-2 p-3 text-muted"
              >
                <Spinner class="size-3.5" /> Loading…
              </div>
            </div>
          </template>
        </FileStatList>
        <p
          v-if="!detail.files.length"
          class="p-4 text-center text-[12px] text-muted"
        >
          {{
            detail.parents.length > 1
              ? "A merge without its own changes."
              : "No file changes."
          }}
        </p>
      </div>
    </template>
  </aside>
</template>
