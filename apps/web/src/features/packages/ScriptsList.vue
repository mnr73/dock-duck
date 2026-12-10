<script setup lang="ts">
import { computed } from "vue";

import { IconDownload } from "@/icons";

import Btn from "@/components/ui/Btn.vue";

import type { PackageRepo } from "@/api/types";
import { usePackagesStore } from "@/stores/packages";
import {
  type ScriptRef,
  refKey,
  resultLabel,
  runBlock,
  sinceLabel,
  toolColor,
} from "@/utils/packages";

import RunButton from "./RunButton.vue";

const props = defineProps<{
  repo: PackageRepo;
  /** the row to highlight (from the search or a link) */
  focus?: ScriptRef | null;
  now: Date;
}>();
const emit = defineEmits<{
  run: [ref: ScriptRef];
  stop: [ref: ScriptRef];
  open: [ref: ScriptRef];
  install: [pkg: string, tool: string];
}>();

const packages = usePackagesStore();

// a monorepo shows each package under its own heading
const multi = computed(() => props.repo.packages.length > 1);

function meta(r: ScriptRef) {
  const s = packages.sessionFor(r);
  if (!s) return { text: "never run", cls: "text-dim" };
  if (s.state === "running")
    return {
      text: `● running ${sinceLabel(s.started, props.now)}`,
      cls: "text-ok-fg",
    };
  const l = resultLabel(s);
  return {
    text: `${l.text} · ${sinceLabel(s.started, props.now)} ago`,
    cls: { ok: "text-muted", err: "text-err-fg", warn: "text-warn-fg" }[l.tone],
  };
}
const rf = (pkg: string, tool: string, script: string): ScriptRef => ({
  repo: props.repo.id,
  pkg,
  tool,
  script,
});
const isFocus = (r: ScriptRef) =>
  !!props.focus && refKey(props.focus) === refKey(r);
</script>

<template>
  <div class="pb-4">
    <template v-for="u in repo.packages" :key="u.id">
      <div
        v-if="multi"
        class="px-4 pt-4 pb-0.5 font-mono text-[11.5px] text-muted"
      >
        {{ u.rel === "." ? "root" : u.rel }}
      </div>
      <section
        v-for="t in u.tools"
        :key="t.id"
        :aria-label="`${t.label} scripts`"
      >
        <div class="flex items-center gap-2 pr-5 pl-4 pt-3 pb-1.5">
          <span
            class="size-2 rounded-[2px]"
            :style="{ background: toolColor(t.id) }"
          />
          <span class="text-[12.5px] font-semibold">{{ t.label }}</span>
          <span class="font-mono text-[11px] text-muted">{{ t.file }}</span>
          <span v-if="t.info" class="font-mono text-[11px] text-dim">{{
            t.info
          }}</span>
          <span class="ml-auto flex items-center gap-2">
            <span
              v-if="!t.installed"
              class="rounded bg-warn/15 px-1.5 text-[11px] leading-[18px] text-warn-fg"
              >{{ t.bin }} not installed</span
            >
            <Btn
              v-if="t.install"
              size="sm"
              :disabled="!t.installed"
              :loading="packages.busy[`${repo.id}/${u.id}/${t.id}/install`]"
              :title="t.installed ? t.install : `${t.bin} is not installed`"
              @click="emit('install', u.id, t.id)"
            >
              <template #icon><IconDownload class="size-3.5" /></template>
              <span class="font-mono">{{ t.install }}</span>
            </Btn>
          </span>
        </div>

        <p
          v-if="t.problem"
          class="mx-3 mb-1 rounded-md border border-danger-line bg-danger-bg px-3 py-2 text-[12px] text-err-fg"
        >
          Couldn’t read {{ t.file }}: {{ t.problem }}
        </p>
        <p v-else-if="t.note" class="mx-4 mb-1 text-[11.5px] text-muted">
          {{ t.note }}
        </p>
        <p
          v-else-if="!t.scripts.length"
          class="mx-3 rounded-md border border-dashed border-line px-3 py-3 text-[12px] text-muted"
        >
          No scripts in {{ t.file }}.
        </p>

        <div
          v-if="t.scripts.length"
          role="table"
          :aria-label="`${t.label} scripts`"
          class="mx-3 overflow-hidden rounded-lg border border-line"
        >
          <div
            v-for="(s, i) in t.scripts"
            :key="s.name"
            role="row"
            class="grid min-h-9 grid-cols-[18px_minmax(110px,0.8fr)_minmax(140px,1.6fr)_150px_70px] items-center gap-2.5 py-1 pr-2 pl-3"
            :class="[
              i > 0 && 'border-t border-line',
              packages.isRunning(rf(u.id, t.id, s.name))
                ? 'bg-ok/10'
                : isFocus(rf(u.id, t.id, s.name))
                  ? 'bg-accent-soft'
                  : '',
            ]"
            :data-script="refKey(rf(u.id, t.id, s.name))"
          >
            <span
              role="cell"
              class="size-[7px] rounded-full border-[1.5px]"
              :class="
                packages.isRunning(rf(u.id, t.id, s.name))
                  ? 'border-ok bg-ok'
                  : packages.sessionFor(rf(u.id, t.id, s.name))?.exit_code
                    ? 'border-err bg-err'
                    : 'border-line-strong'
              "
            />
            <button
              type="button"
              role="cell"
              class="truncate text-left font-mono text-[12.5px] font-medium hover:underline"
              :disabled="!packages.sessionFor(rf(u.id, t.id, s.name))"
              @click="emit('open', rf(u.id, t.id, s.name))"
            >
              {{ s.label || s.name }}
            </button>
            <span
              role="cell"
              class="truncate font-mono text-[11.5px] text-muted"
              :title="s.command"
              >{{ s.command }}</span
            >
            <span
              role="cell"
              class="truncate text-[11.5px]"
              :class="meta(rf(u.id, t.id, s.name)).cls"
              >{{ meta(rf(u.id, t.id, s.name)).text }}</span
            >
            <span role="cell" class="flex justify-end">
              <RunButton
                :name="s.name"
                :running="packages.isRunning(rf(u.id, t.id, s.name))"
                :blocked="runBlock(t, s)"
                :busy="packages.busy[refKey(rf(u.id, t.id, s.name))]"
                @run="emit('run', rf(u.id, t.id, s.name))"
                @stop="emit('stop', rf(u.id, t.id, s.name))"
              />
            </span>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>
