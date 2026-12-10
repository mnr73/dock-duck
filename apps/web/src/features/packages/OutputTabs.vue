<script setup lang="ts">
import { computed, useTemplateRef } from "vue";

import { IconClose, IconCopy, IconFontLarger, IconFontSmaller } from "@/icons";

import IconBtn from "@/components/ui/IconBtn.vue";

import TerminalView from "@/features/terminal/TerminalView.vue";

import type { TerminalInfo } from "@/api/types";
import { usePackagesStore } from "@/stores/packages";
import { useTerminalsStore } from "@/stores/terminals";
import { resultLabel } from "@/utils/packages";

const props = defineProps<{ repo: string; stop: (id: string) => void }>();

const packages = usePackagesStore();
const terminals = useTerminalsStore();

const tabs = computed(() => packages.tabsOf(props.repo));
const currentId = computed(() => {
  const want = packages.selected[props.repo];
  return tabs.value.find((t) => t.id === want)?.id ?? tabs.value.at(-1)?.id;
});
const current = computed(() =>
  tabs.value.find((t) => t.id === currentId.value),
);
const views = useTemplateRef<InstanceType<typeof TerminalView>[]>("views");

const fontSize = computed({
  get: () => terminals.fontSize,
  set: (v: number) => (terminals.fontSize = Math.min(24, Math.max(9, v))),
});

function dot(s: TerminalInfo): string {
  if (s.state === "running") return "bg-ok";
  const t = resultLabel(s).tone;
  return t === "err" ? "bg-err" : t === "warn" ? "bg-warn" : "bg-dim";
}

function onState(id: string, state: string, code: number | null) {
  if (state === "exited") packages.markExited(id, code);
}

function copy() {
  const i = tabs.value.findIndex((t) => t.id === currentId.value);
  views.value?.[i]?.copy();
}

async function close(id: string) {
  const s = packages.sessions.find((x) => x.id === id);
  if (
    s?.state === "running" &&
    !window.confirm(
      "Close this tab? The script is still running, so closing the tab stops it and everything it started.",
    )
  )
    return;
  await packages.closeTab(id);
}

const state = computed(() => {
  const s = current.value;
  if (!s) return null;
  const l = resultLabel(s);
  return {
    text: s.state === "running" ? "● running" : l.text,
    cls: {
      ok: "text-[#8fe0a6]",
      err: "text-[#ff8f8f]",
      warn: "text-[#f2c672]",
    }[s.state === "running" ? "ok" : l.tone],
  };
});
</script>

<template>
  <section
    aria-label="Script output"
    class="flex min-h-0 min-w-0 flex-1 flex-col border-l border-line bg-term"
  >
    <div
      class="flex shrink-0 items-center border-b border-term-line bg-term text-term-fg"
    >
      <div
        role="tablist"
        aria-label="Output tabs"
        class="flex min-w-0 flex-1 overflow-x-auto"
      >
        <div
          v-for="s in tabs"
          :key="s.id"
          class="group flex h-[34px] shrink-0 items-center gap-1.5 border-r border-term-line pr-1 pl-3 font-mono text-[11.5px]"
          :class="
            s.id === currentId
              ? 'bg-term-line/60 text-term-fg shadow-[inset_0_2px_0_var(--dd-accent)]'
              : 'text-term-fg/60 hover:text-term-fg'
          "
        >
          <button
            type="button"
            role="tab"
            :aria-selected="s.id === currentId"
            class="flex items-center gap-1.5"
            :title="s.display"
            @click="packages.select(repo, s.id)"
          >
            <span class="size-1.5 rounded-full" :class="dot(s)" />
            {{ s.title || s.display }}
          </button>
          <button
            type="button"
            class="rounded p-0.5 text-term-fg/50 hover:bg-term-line hover:text-term-fg"
            :aria-label="`Close ${s.title || s.display}`"
            @click="close(s.id)"
          >
            <IconClose class="size-3" />
          </button>
        </div>
      </div>
      <template v-if="current">
        <IconBtn
          label="Smaller text"
          size="sm"
          class="text-term-fg/60 hover:bg-term-line"
          @click="fontSize--"
          ><IconFontSmaller class="size-3.5"
        /></IconBtn>
        <IconBtn
          label="Larger text"
          size="sm"
          class="text-term-fg/60 hover:bg-term-line"
          @click="fontSize++"
          ><IconFontLarger class="size-3.5"
        /></IconBtn>
        <IconBtn
          label="Copy selection"
          size="sm"
          class="mr-1 text-term-fg/60 hover:bg-term-line"
          @click="copy"
          ><IconCopy class="size-3.5"
        /></IconBtn>
      </template>
    </div>

    <div
      v-if="current"
      class="flex shrink-0 items-center gap-3 border-b border-term-line px-3 py-1.5 font-mono text-[11px] text-term-fg/60"
    >
      <span class="truncate text-term-fg" :title="current.dir"
        >$ {{ current.display }}</span
      >
      <span v-if="state" class="ml-auto whitespace-nowrap" :class="state.cls">{{
        state.text
      }}</span>
      <button
        v-if="current.state === 'running'"
        type="button"
        class="rounded border border-[#4a2020] bg-[#1a0e0e] px-2 py-px text-[#ff8f8f] hover:brightness-125"
        @click="stop(current.id)"
      >
        Stop
      </button>
    </div>

    <p
      v-if="!tabs.length"
      class="grid flex-1 place-items-center px-6 text-center text-[12.5px] text-term-fg/60"
    >
      Run a script and its output shows up here. It keeps running if you leave
      this page.
    </p>
    <div v-else class="flex min-h-0 flex-1 flex-col">
      <TerminalView
        v-for="s in tabs"
        :id="s.id"
        :key="s.id"
        ref="views"
        :active="s.id === currentId"
        :font-size="fontSize"
        @state="(st, c) => onState(s.id, st, c)"
        @close="close(s.id)"
      />
    </div>
  </section>
</template>
