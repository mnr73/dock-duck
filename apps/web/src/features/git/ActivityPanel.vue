<script setup lang="ts">
import { computed, ref, watch } from "vue";

import { useStorage } from "@vueuse/core";

import { IconTag } from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitActivity, GitRepo, GitTag } from "@/api/types";
import { avatarHue, initials, shortAgo } from "@/utils/git";
import { WEEKDAYS, weekLabel } from "@/utils/reading";

/**
 * The Activity tab: commits per week of the current branch, who made them, when in
 * the week and day they happen, and the tags (releases) of the repository.
 */
const props = defineProps<{ repo: GitRepo; tags: GitTag[] }>();
const emit = defineEmits<{ commit: [hash: string] }>();

const RANGES = [
  { weeks: 12, label: "3 months" },
  { weeks: 26, label: "6 months" },
  { weeks: 52, label: "1 year" },
  { weeks: 156, label: "3 years" },
];
const weeks = useStorage("dockduck.git.activityWeeks", 52);
const a = ref<GitActivity | null>(null);
const error = ref("");
const loading = ref(false);
const now = new Date();

async function load() {
  loading.value = true;
  error.value = "";
  try {
    a.value = await gitApi.activity(props.repo.id, weeks.value);
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    loading.value = false;
  }
}
watch(
  () => [props.repo.id, props.repo.head, weeks.value] as const,
  () => void load(),
  { immediate: true },
);

const peak = computed(() => Math.max(1, ...(a.value?.weeks ?? [])));
const active = computed(() => a.value?.weeks.filter((n) => n > 0).length ?? 0);
/** a label every few bars, so they never overlap */
const every = computed(() => Math.ceil((a.value?.weeks.length ?? 1) / 8));
const topDay = computed(() => Math.max(1, ...(a.value?.weekdays ?? [])));
const topHour = computed(() => Math.max(1, ...(a.value?.hours ?? [])));
const hovered = ref<number | null>(null);
const showAllTags = ref(false);
const tagList = computed(() =>
  showAllTags.value ? props.tags : props.tags.slice(0, 15),
);
const date = (t: number) => new Date(t * 1000).toLocaleDateString();
</script>

<template>
  <section class="max-w-[1100px] p-4">
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <h2 class="text-[13px] font-semibold">
        Activity on
        <span class="font-mono">{{
          repo.detached ? "HEAD" : repo.branch
        }}</span>
      </h2>
      <span class="text-[11.5px] text-muted">merges left out</span>
      <div
        role="radiogroup"
        aria-label="Period"
        class="ml-auto flex rounded-md border border-line-strong p-0.5"
      >
        <button
          v-for="r in RANGES"
          :key="r.weeks"
          type="button"
          role="radio"
          :aria-checked="weeks === r.weeks"
          class="h-6 rounded px-2 text-[12px]"
          :class="
            weeks === r.weeks
              ? 'bg-raised font-semibold'
              : 'text-muted hover:text-fg'
          "
          @click="weeks = r.weeks"
        >
          {{ r.label }}
        </button>
      </div>
    </div>

    <div v-if="loading && !a" class="flex items-center gap-2 p-5 text-muted">
      <Spinner class="size-4" /> Reading…
    </div>
    <p
      v-else-if="error"
      class="rounded-md border border-danger-line bg-danger-bg p-3 text-[12.5px] text-err-fg"
    >
      {{ error }}
    </p>
    <template v-else-if="a">
      <div class="mb-4 grid grid-cols-2 gap-2 sm:grid-cols-4">
        <div
          v-for="s in [
            { k: 'Commits', v: a.total.toLocaleString() },
            { k: 'People', v: a.contributors.length },
            { k: 'Active weeks', v: `${active} of ${a.weeks.length}` },
            {
              k: 'Per active week',
              v: active ? (a.total / active).toFixed(1) : '0',
            },
          ]"
          :key="s.k"
          class="rounded-lg border border-line px-3 py-2"
        >
          <div class="text-[11px] text-muted">{{ s.k }}</div>
          <div class="font-mono text-[17px] font-semibold">{{ s.v }}</div>
        </div>
      </div>

      <figure
        class="mb-5 rounded-lg border border-line p-3"
        aria-label="Commits per week"
      >
        <figcaption class="mb-2 flex text-[11.5px] text-muted">
          Commits per week
          <span v-if="hovered !== null" class="ml-auto font-mono text-fg"
            >week of {{ weekLabel(a.since, hovered) }}:
            {{ a.weeks[hovered] }}</span
          >
        </figcaption>
        <div
          class="flex h-[120px] items-end gap-px"
          @mouseleave="hovered = null"
        >
          <div
            v-for="(n, i) in a.weeks"
            :key="i"
            class="flex h-full min-w-0 flex-1 items-end"
            :title="`${weekLabel(a.since, i)}: ${n} commit${n === 1 ? '' : 's'}`"
            @mouseenter="hovered = i"
          >
            <div
              class="w-full rounded-t-[2px]"
              :class="[
                n ? 'bg-accent' : 'bg-line',
                hovered === i ? 'opacity-100' : 'opacity-80',
              ]"
              :style="{
                height: n ? `${Math.max(4, (n / peak) * 100)}%` : '2px',
              }"
            />
          </div>
        </div>
        <div class="mt-1 flex gap-px font-mono text-[10px] text-dim">
          <span
            v-for="(_, i) in a.weeks"
            :key="i"
            class="min-w-0 flex-1 overflow-visible whitespace-nowrap"
            >{{ i % every === 0 ? weekLabel(a.since, i) : "" }}</span
          >
        </div>
      </figure>

      <div
        class="mb-5 grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_320px]"
      >
        <div class="rounded-lg border border-line">
          <h3
            class="border-b border-line px-3 py-2 text-[12px] font-semibold text-muted"
          >
            Contributors
          </h3>
          <p
            v-if="!a.contributors.length"
            class="px-3 py-3 text-[12px] text-muted"
          >
            No commits in this period.
          </p>
          <ul>
            <li
              v-for="c in a.contributors.slice(0, 20)"
              :key="c.email || c.name"
              class="flex items-center gap-2.5 border-b border-line/60 px-3 py-1.5 last:border-b-0"
            >
              <span
                class="dd-avatar grid size-6 shrink-0 place-items-center rounded-full text-[10px] font-bold"
                :style="{ '--h': avatarHue(c.name) }"
                >{{ initials(c.name) }}</span
              >
              <span class="flex min-w-0 flex-col">
                <span class="truncate text-[12.5px]">{{ c.name }}</span>
                <span class="truncate text-[11px] text-dim">{{ c.email }}</span>
              </span>
              <span
                class="ml-auto h-1.5 w-[120px] overflow-hidden rounded-full bg-raised"
              >
                <span
                  class="block h-full bg-accent"
                  :style="{
                    width: `${(c.commits / (a.contributors[0]?.commits || 1)) * 100}%`,
                  }"
                />
              </span>
              <span class="w-12 text-right font-mono text-[12px]">{{
                c.commits
              }}</span>
              <span
                class="w-16 text-right font-mono text-[11px] text-muted"
                :title="`${date(c.first)} – ${date(c.last)}`"
                >{{ shortAgo(c.last, now) }}</span
              >
            </li>
          </ul>
          <p
            v-if="a.contributors.length > 20"
            class="px-3 py-1.5 text-[11px] text-dim"
          >
            and {{ a.contributors.length - 20 }} more
          </p>
        </div>
        <div class="flex flex-col gap-4">
          <div
            class="rounded-lg border border-line p-3"
            aria-label="Commits per weekday"
          >
            <h3 class="mb-2 text-[12px] font-semibold text-muted">
              By weekday
            </h3>
            <div
              v-for="(n, i) in a.weekdays"
              :key="i"
              class="flex items-center gap-2 text-[11.5px]"
            >
              <span class="w-8 text-muted">{{ WEEKDAYS[i] }}</span>
              <span class="h-2 flex-1 overflow-hidden rounded-full bg-raised">
                <span
                  class="block h-full bg-accent/80"
                  :style="{ width: `${(n / topDay) * 100}%` }"
                />
              </span>
              <span class="w-10 text-right font-mono">{{ n }}</span>
            </div>
          </div>
          <div
            class="rounded-lg border border-line p-3"
            aria-label="Commits per hour"
          >
            <h3 class="mb-2 text-[12px] font-semibold text-muted">
              By hour <span class="font-normal">(the author's clock)</span>
            </h3>
            <div class="flex h-[54px] items-end gap-px">
              <div
                v-for="(n, h) in a.hours"
                :key="h"
                class="flex-1 rounded-t-[1px]"
                :class="n ? 'bg-accent/80' : 'bg-line'"
                :style="{
                  height: n ? `${Math.max(6, (n / topHour) * 100)}%` : '2px',
                }"
                :title="`${String(h).padStart(2, '0')}:00 – ${n}`"
              />
            </div>
            <div
              class="mt-1 flex justify-between font-mono text-[10px] text-dim"
            >
              <span>00</span><span>06</span><span>12</span><span>18</span
              ><span>23</span>
            </div>
          </div>
        </div>
      </div>
      <p v-if="a.truncated" class="mb-3 text-[11.5px] text-warn-fg">
        Counted the newest 100,000 commits only.
      </p>
    </template>

    <div class="rounded-lg border border-line">
      <h3
        class="flex items-center gap-1.5 border-b border-line px-3 py-2 text-[12px] font-semibold text-muted"
      >
        <IconTag class="size-3.5" /> Tags
        <span class="font-mono font-normal">{{ tags.length }}</span>
      </h3>
      <p v-if="!tags.length" class="px-3 py-3 text-[12px] text-muted">
        No tags.
      </p>
      <ul>
        <li
          v-for="t in tagList"
          :key="t.name"
          class="flex items-center gap-3 border-b border-line/60 px-3 py-1.5 text-[12.5px] last:border-b-0"
        >
          <span
            class="rounded border border-warn/50 bg-warn/10 px-1.5 font-mono text-[11.5px] text-warn-fg"
            >{{ t.name }}</span
          >
          <span class="min-w-0 flex-1 truncate text-muted">{{
            t.subject
          }}</span>
          <button
            type="button"
            class="font-mono text-[11.5px] text-accent-text hover:underline"
            title="Open in History"
            @click="emit('commit', t.hash)"
          >
            {{ t.hash.slice(0, 7) }}
          </button>
          <span
            class="w-16 text-right font-mono text-[11px] text-muted"
            :title="date(t.time)"
            >{{ shortAgo(t.time, now) }}</span
          >
        </li>
      </ul>
      <button
        v-if="tags.length > 15 && !showAllTags"
        type="button"
        class="px-3 py-1.5 text-[12px] text-accent-text hover:underline"
        @click="showAllTags = true"
      >
        All {{ tags.length }} tags
      </button>
    </div>
  </section>
</template>
