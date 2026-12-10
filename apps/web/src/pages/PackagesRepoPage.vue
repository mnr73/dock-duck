<script setup lang="ts">
import { computed, nextTick, shallowRef, watch } from "vue";

import { useRoute } from "vue-router";

import { useIntervalFn } from "@vueuse/core";

import { IconBranch, IconPackages } from "@/icons";

import Btn from "@/components/ui/Btn.vue";
import EmptyState from "@/components/ui/EmptyState.vue";

import OutputTabs from "@/features/packages/OutputTabs.vue";
import PackagesDisabled from "@/features/packages/PackagesDisabled.vue";
import ScriptsList from "@/features/packages/ScriptsList.vue";

import { usePackageActions } from "@/composables/usePackageActions";
import { usePackagesStore } from "@/stores/packages";
import { useSystemStore } from "@/stores/system";
import { type ScriptRef, refKey, toolColor } from "@/utils/packages";

const route = useRoute();
const packages = usePackagesStore();
const system = useSystemStore();
const actions = usePackageActions();
// "12m ago" columns tick on their own
const now = shallowRef(new Date());
useIntervalFn(() => (now.value = new Date()), 5000);

const repo = computed(() =>
  packages.repos.find((r) => r.id === route.params.repo),
);

// the search and the links address one script: ?tool=&package=&script=
const focus = computed<ScriptRef | null>(() => {
  const { tool, package: pkg, script } = route.query;
  return repo.value && tool && pkg && script
    ? {
        repo: repo.value.id,
        pkg: String(pkg),
        tool: String(tool),
        script: String(script),
      }
    : null;
});

const detected = computed(() =>
  (repo.value?.packages ?? []).flatMap((u) =>
    u.tools.map((t) => ({
      key: `${u.id}/${t.id}`,
      file: u.rel === "." ? t.file : `${u.rel}/${t.file}`,
      label: t.info ? `${t.label} · ${t.info}` : t.label,
      id: t.id,
    })),
  ),
);

const scriptCount = computed(() => repo.value?.script_count ?? 0);
const runningHere = computed(
  () => packages.runningByRepo[repo.value?.id ?? ""] ?? 0,
);

// bring the linked script into view and put its output in front when it ran
watch(
  [focus, () => packages.loaded],
  async ([f]) => {
    if (!f) return;
    const s = packages.sessionFor(f);
    if (s) packages.select(f.repo, s.id);
    await nextTick();
    document
      .querySelector(`[data-script="${CSS.escape(refKey(f))}"]`)
      ?.scrollIntoView({ block: "center" });
  },
  { immediate: true },
);

function openOutput(r: ScriptRef) {
  const s = packages.sessionFor(r);
  if (s) packages.select(r.repo, s.id);
}

async function run(r: ScriptRef) {
  await actions.run(r);
}
</script>

<template>
  <PackagesDisabled v-if="packages.disabled" />
  <EmptyState
    v-else-if="packages.loaded && !repo"
    title="Repository not found"
    text="It may have been moved or deleted, or it is outside your roots. Rescan to refresh the list."
  >
    <template #icon><IconPackages class="size-5" /></template>
    <Btn @click="packages.rescan()">Rescan</Btn>
  </EmptyState>
  <div v-else-if="repo" class="flex h-full min-h-0 flex-col">
    <header
      class="flex shrink-0 flex-wrap items-start gap-x-4 gap-y-2 border-b border-line px-4 py-3"
    >
      <div class="flex min-w-0 flex-col gap-1.5">
        <div class="flex flex-wrap items-baseline gap-x-2.5">
          <h1 class="text-[16px] font-semibold tracking-tight">
            {{ repo.name }}
          </h1>
          <span class="font-mono text-[11.5px] text-muted">{{
            system.short(repo.dir)
          }}</span>
          <span
            v-if="repo.branch"
            class="flex items-center gap-1 font-mono text-[11.5px] text-muted"
            ><IconBranch class="size-3" />{{ repo.branch }}</span
          >
        </div>
        <div class="flex flex-wrap gap-1.5">
          <span
            v-for="d in detected"
            :key="d.key"
            class="inline-flex h-[22px] items-center gap-1.5 rounded-[5px] border border-line bg-surface px-2 font-mono text-[11px] text-muted"
          >
            <span
              class="size-1.5 rounded-[2px]"
              :style="{ background: toolColor(d.id) }"
            />{{ d.file }} <span class="text-dim">→</span>
            <span class="text-fg">{{ d.label }}</span>
          </span>
        </div>
      </div>
      <p class="ml-auto text-[12px] text-muted">
        {{ scriptCount }} {{ scriptCount === 1 ? "script" : "scripts" }}
        <template v-if="runningHere">
          · <span class="text-ok-fg">{{ runningHere }} running</span></template
        >
      </p>
    </header>

    <!-- side by side when there is room, stacked with an equal share when not (the
         output must never end up below the fold) -->
    <div class="@container flex min-h-0 flex-1">
      <div class="flex min-h-0 min-w-0 flex-1 flex-col @3xl:flex-row">
        <div
          class="min-h-[160px] min-w-0 flex-1 overflow-auto @3xl:flex-[3_1_0]"
        >
          <p
            v-if="!repo.packages.length"
            class="p-6 text-center text-[12.5px] text-muted"
          >
            Nothing runnable was found in this repository.
          </p>
          <ScriptsList
            :repo="repo"
            :focus="focus"
            :now="now"
            @run="run"
            @stop="actions.stopRef"
            @open="openOutput"
            @install="(pkg, tool) => actions.install(repo!.id, pkg, tool)"
          />
        </div>
        <div
          class="flex min-h-[220px] min-w-0 flex-1 flex-col border-t border-line @3xl:min-h-0 @3xl:flex-[2_1_0] @3xl:border-t-0"
        >
          <OutputTabs :repo="repo.id" :stop="(id) => actions.stop(id)" />
        </div>
      </div>
    </div>
  </div>
</template>
