<script setup lang="ts">
import { computed, watch } from "vue";

import { IconClose, IconTerminal } from "@/icons";

import TerminalView from "@/features/terminal/TerminalView.vue";

import type { GitRepo, TerminalInfo } from "@/api/types";
import { useGitOpsStore } from "@/stores/gitOps";

/**
 * The live panel under a repository: one tab per git command or shell, with the
 * real terminal output. ssh asks for a passphrase, a host key or a token right in
 * it (the session is a terminal); nothing typed there is stored.
 */
const props = defineProps<{ repo: GitRepo }>();
const emit = defineEmits<{ finished: [] }>();

const ops = useGitOpsStore();
const tabs = computed(() => ops.of(props.repo.id));
const current = computed(() => {
  const want = ops.selected[props.repo.id];
  return tabs.value.find((t) => t.id === want) ?? tabs.value.at(-1);
});

function stateOf(t: TerminalInfo): "running" | "ok" | "failed" {
  const code = ops.exits[t.id];
  if (code === undefined)
    return t.state === "running" ? "running" : t.exit_code ? "failed" : "ok";
  return code === 0 ? "ok" : "failed";
}
function tip(t: TerminalInfo): string {
  const st = stateOf(t);
  return `${t.title}: ${st === "running" ? "running" : st === "ok" ? "done" : "failed"}`;
}
const dot = (t: TerminalInfo) =>
  ({ running: "bg-ok animate-pulse", ok: "bg-dim", failed: "bg-err" })[
    stateOf(t)
  ];

function onState(t: TerminalInfo, state: string, code: number | null) {
  if (state !== "exited" || ops.exits[t.id] !== undefined) return;
  ops.markExited(t.id, code);
  // the repository changed (or might have): read it again
  emit("finished");
}
function select(id: string) {
  ops.selected = { ...ops.selected, [props.repo.id]: id };
}
function close(t: TerminalInfo) {
  if (
    stateOf(t) === "running" &&
    !window.confirm(
      t.tool === "shell"
        ? "Close this terminal? Whatever runs in it is stopped."
        : `Stop “${t.title}”? git is interrupted; a fetch or pull is safe to stop, a push may or may not have reached the remote.`,
    )
  )
    return;
  void ops.close(props.repo.id, t.id);
}
watch(
  () => props.repo.id,
  (id) => void ops.load(id),
  { immediate: true },
);
</script>

<template>
  <section
    v-if="ops.open[repo.id] && tabs.length"
    aria-label="Git operations and terminal"
    class="flex h-[260px] shrink-0 flex-col border-t border-line bg-term"
  >
    <div
      role="tablist"
      aria-label="Running operations"
      class="flex items-center gap-0.5 overflow-x-auto border-b border-term-line px-1.5"
    >
      <button
        v-for="t in tabs"
        :key="t.id"
        type="button"
        role="tab"
        :aria-selected="current?.id === t.id"
        class="group flex h-8 shrink-0 items-center gap-2 rounded-t px-2.5 font-mono text-[11.5px]"
        :class="
          current?.id === t.id
            ? 'bg-black/50 text-term-fg shadow-[inset_0_-2px_0_var(--color-accent)]'
            : 'text-term-fg/60 hover:text-term-fg'
        "
        :title="tip(t)"
        @click="select(t.id)"
      >
        <IconTerminal v-if="t.tool === 'shell'" class="size-3.5" />
        <span v-else class="size-1.5 rounded-full" :class="dot(t)" />
        {{ t.title }}
        <span v-if="stateOf(t) === 'failed'" class="text-err-fg"
          >exit {{ ops.exits[t.id] ?? t.exit_code }}</span
        >
        <span
          role="button"
          tabindex="0"
          :aria-label="`Close ${t.title}`"
          class="grid size-4 place-items-center rounded opacity-70 hover:bg-white/15 hover:opacity-100"
          @click.stop="close(t)"
          @keydown.enter.stop="close(t)"
          ><IconClose class="size-3"
        /></span>
      </button>
      <button
        type="button"
        aria-label="Hide the panel"
        title="Hide (the commands keep running)"
        class="ml-auto h-6 shrink-0 rounded px-2 text-[11.5px] text-term-fg/60 hover:bg-white/10 hover:text-term-fg"
        @click="ops.open = { ...ops.open, [repo.id]: false }"
      >
        Hide
      </button>
    </div>
    <p
      v-if="current?.tool === 'shell'"
      role="note"
      class="border-b border-term-line px-3 py-1 text-[11.5px] text-warn-fg"
    >
      A shell on this machine, as the DockDuck user, in {{ repo.name }}.
    </p>
    <div class="relative flex min-h-0 flex-1 flex-col">
      <TerminalView
        v-for="t in tabs"
        :id="t.id"
        :key="t.id"
        :active="current?.id === t.id"
        :font-size="12"
        bare
        @state="(s, c) => onState(t, s, c)"
        @close="close(t)"
      />
    </div>
  </section>
</template>
