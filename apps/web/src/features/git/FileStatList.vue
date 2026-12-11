<script setup lang="ts">
import type { GitFileStat } from "@/api/types";
import { splitPath } from "@/utils/diff";

/**
 * Changed files with +/− and a small bar, as in a commit or a comparison. A click
 * opens a file; the parent renders what opens below it in the `open` slot.
 */
const props = defineProps<{ files: GitFileStat[]; open?: string | null }>();
const emit = defineEmits<{ open: [path: string] }>();
defineSlots<{ open(p: { path: string }): unknown }>();

const PILL: Record<string, string> = {
  M: "bg-warn/15 text-warn-fg",
  A: "bg-ok/15 text-ok-fg",
  D: "bg-err/15 text-err-fg",
  R: "bg-info/15 text-info-fg",
  C: "bg-info/15 text-info-fg",
};
const max = () =>
  Math.max(
    1,
    ...props.files.map((f) => Math.max(0, f.added) + Math.max(0, f.removed)),
  );
const width = (n: number) => `${Math.round((Math.max(0, n) / max()) * 100)}%`;
</script>

<template>
  <ul>
    <li v-for="f in files" :key="f.path">
      <button
        type="button"
        :aria-expanded="open === f.path"
        class="flex min-h-7 w-full items-center gap-2 rounded px-2 text-left"
        :class="open === f.path ? 'bg-raised' : 'hover:bg-hover/60'"
        @click="emit('open', f.path)"
      >
        <span
          class="grid size-[18px] shrink-0 place-items-center rounded font-mono text-[10.5px] font-semibold"
          :class="PILL[f.status] ?? 'bg-raised text-muted'"
          >{{ f.status }}</span
        >
        <span
          class="min-w-0 flex-1 truncate text-[12px]"
          :title="f.orig ? `${f.orig} → ${f.path}` : f.path"
        >
          <span class="font-semibold">{{ splitPath(f.path).name }}</span>
          <span class="ml-1 font-mono text-[10.5px] text-dim">{{
            f.orig ? `← ${f.orig}` : splitPath(f.path).dir
          }}</span>
        </span>
        <span
          v-if="f.added < 0"
          class="shrink-0 font-mono text-[10.5px] text-muted"
          >binary</span
        >
        <template v-else>
          <span class="w-[62px] shrink-0 text-right font-mono text-[10.5px]"
            ><span class="text-ok-fg">+{{ f.added }}</span>
            <span class="text-err-fg">−{{ f.removed }}</span></span
          >
          <span
            class="flex h-1.5 w-[44px] shrink-0 overflow-hidden rounded-full bg-raised"
            aria-hidden="true"
          >
            <span class="bg-ok" :style="{ width: width(f.added) }" />
            <span class="bg-err" :style="{ width: width(f.removed) }" />
          </span>
        </template>
      </button>
      <slot v-if="open === f.path" name="open" :path="f.path" />
    </li>
  </ul>
</template>
