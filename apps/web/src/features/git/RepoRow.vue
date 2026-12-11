<script setup lang="ts">
import { computed } from "vue";

import { useRouter } from "vue-router";

import {
  IconBranch,
  IconExternal,
  IconGitFetch,
  IconGitPull,
  IconGitPush,
  IconSecret,
  IconTerminal,
} from "@/icons";

import type { GitBranchSync, GitRepo } from "@/api/types";
import { useGitOpsStore } from "@/stores/gitOps";
import { useSystemStore } from "@/stores/system";
import {
  TONE_TEXT,
  avatarHue,
  badges,
  barParts,
  changeCount,
  changeSummary,
  initials,
  noUpstream,
  shortAgo,
} from "@/utils/git";

const props = defineProps<{
  repo: GitRepo;
  compact: boolean;
  now: Date;
  writeEnabled: boolean;
}>();

const system = useSystemStore();

const r = computed(() => props.repo);
const n = computed(() => changeCount(r.value));
const parts = computed(() => barParts(r.value));
const list = computed(() => badges(r.value));
const blocked = computed(() => r.value.problem === "not_owned");

const branchLabel = computed(() =>
  r.value.detached ? (r.value.head ?? "detached") : r.value.branch || "—",
);
const branchTip = computed(() => {
  if (r.value.detached) return `HEAD is detached at ${r.value.head}`;
  if (r.value.upstream_gone)
    return `${r.value.branch} → ${r.value.upstream} (gone on the remote)`;
  if (r.value.upstream) return `${r.value.branch} → ${r.value.upstream}`;
  return `${r.value.branch} (no upstream)`;
});
const syncTip = computed(() =>
  r.value.upstream
    ? `↑${r.value.ahead} ↓${r.value.behind} vs ${r.value.upstream}` +
      (r.value.base && r.value.base !== r.value.branch
        ? ` · ${r.value.base_behind} behind, ${r.value.base_ahead} ahead of ${r.value.base}`
        : "")
    : "No upstream branch",
);

/**
 * The hover actions. A command opens the repository page with its live output
 * (ssh may ask for a passphrase there).
 */
const ops = useGitOpsStore();
const router = useRouter();
async function runAction(key: string) {
  const op = (
    { fetch: "fetch", pull: "pull", push: "push", term: "shell" } as const
  )[key as "fetch"];
  if (!op || !props.writeEnabled || blocked.value) return;
  await router.push(`/git/${r.value.id}`);
  void ops.start(r.value.id, op);
}
const actions = computed(() => {
  const s = (k: number, w: string) => `${k} commit${k === 1 ? "" : "s"}${w}`;
  const off = blocked.value
    ? "Git refuses this repository: it is owned by another user"
    : !props.writeEnabled
      ? " — turn on changes in Settings → Git"
      : "";
  return [
    {
      key: "fetch",
      label: "Fetch",
      icon: IconGitFetch,
      tip: `Fetch from ${r.value.upstream?.split("/")[0] ?? "the remote"}`,
    },
    {
      key: "pull",
      label: "Pull",
      icon: IconGitPull,
      tip: r.value.behind ? `Pull ${s(r.value.behind, "")}` : "Pull",
    },
    {
      key: "push",
      label: "Push",
      icon: IconGitPush,
      tip: r.value.ahead
        ? `Push ${s(r.value.ahead, r.value.upstream ? ` to ${r.value.upstream}` : "")}`
        : "Push",
    },
    {
      key: "term",
      label: "Terminal",
      icon: IconTerminal,
      tip: `Terminal in ${system.short(r.value.dir)}`,
    },
  ].map((a) => ({ ...a, tip: blocked.value ? off : a.tip + off }));
});

const hue = computed(() => avatarHue(r.value.last?.author ?? ""));
const toPush = computed(() => r.value.branches_ahead ?? []);
const toPull = computed(() => r.value.branches_behind ?? []);
const syncList = (l: GitBranchSync[], k: "ahead" | "behind") =>
  l.map((b) => `${b.name}  ${k === "ahead" ? "↑" : "↓"}${b[k]}`).join("\n") +
  (l.length === 20 ? "\n…" : "");
/** the path below its root (the group header shows the root): "shiva/erp-back" */
const relPath = computed(() => {
  const root = r.value.root.replace(/\/$/, "");
  const rel = r.value.dir.startsWith(`${root}/`)
    ? r.value.dir.slice(root.length + 1)
    : system.short(r.value.dir);
  return rel;
});
</script>

<template>
  <div
    role="row"
    class="group/row dd-git-cols relative grid items-center gap-2.5 border-b border-line/60 px-4 focus-within:bg-hover/60 hover:bg-hover/50"
    :class="compact ? 'min-h-9' : 'min-h-[50px]'"
    :data-repo="r.id"
  >
    <span
      role="cell"
      class="flex min-w-0"
      :class="compact ? 'items-baseline gap-2' : 'flex-col gap-px'"
    >
      <RouterLink
        :to="`/git/${r.id}`"
        class="font-semibold whitespace-nowrap text-fg hover:text-accent-text focus-visible:text-accent-text"
        >{{ r.name }}</RouterLink
      >
      <span
        class="truncate font-mono text-[11px] text-dim"
        :title="system.short(r.dir)"
        >{{ relPath }}</span
      >
    </span>

    <span
      role="cell"
      class="flex min-w-0"
      :class="compact ? 'items-center gap-2.5' : 'flex-col items-start'"
    >
      <span
        :title="branchTip"
        class="inline-flex h-[22px] max-w-full min-w-0 items-center gap-1.5 rounded-[5px] border px-[7px] font-mono text-[11.5px]"
        :class="
          r.detached
            ? 'border-warn/40 bg-warn/10 text-warn-fg'
            : 'border-line bg-raised text-fg/85'
        "
      >
        <IconBranch class="size-3 shrink-0 opacity-70" />
        <span class="truncate">{{ branchLabel }}</span>
      </span>
      <span
        v-if="r.branches > 1 || toPush.length || toPull.length"
        class="flex shrink-0 items-center gap-2 font-mono text-[11px] leading-none"
        :class="compact ? '' : 'mt-1'"
      >
        <span
          v-if="r.branches > 1"
          class="flex items-center gap-0.5 text-muted"
          :title="`${r.branches} local branches${r.branches_local_only ? ` · ${r.branches_local_only} never pushed` : ''}`"
          :aria-label="`${r.branches} local branches`"
          ><IconBranch class="size-3" />{{ r.branches }}</span
        >
        <span
          v-if="toPush.length"
          class="flex items-center gap-0.5 text-ok-fg"
          :title="`${toPush.length} ${toPush.length === 1 ? 'branch has' : 'branches have'} commits to push:\n${syncList(toPush, 'ahead')}`"
          :aria-label="`${toPush.length} branches with commits to push`"
          ><IconGitPush class="size-3" />{{ toPush.length }}</span
        >
        <span
          v-if="toPull.length"
          class="flex items-center gap-0.5 text-info-fg"
          :title="`${toPull.length} ${toPull.length === 1 ? 'branch has' : 'branches have'} commits to pull:\n${syncList(toPull, 'behind')}`"
          :aria-label="`${toPull.length} branches with commits to pull`"
          ><IconGitPull class="size-3" />{{ toPull.length }}</span
        >
      </span>
    </span>

    <span
      role="cell"
      :title="syncTip"
      class="font-mono text-[11.5px] whitespace-nowrap"
    >
      <template v-if="r.ahead || r.behind">
        <span v-if="r.ahead" class="text-ok-fg">↑{{ r.ahead }}</span>
        <span v-if="r.ahead && r.behind"> </span>
        <span v-if="r.behind" class="text-info-fg">↓{{ r.behind }}</span>
      </template>
      <span v-else-if="noUpstream(r)" class="text-[11px] text-dim"
        >no upstream</span
      >
      <span v-else-if="r.upstream && !r.upstream_gone" class="text-dim">✓</span>
      <span v-else class="text-dim">—</span>
    </span>

    <span
      role="cell"
      :title="changeSummary(r)"
      class="flex items-center gap-[7px]"
    >
      <template v-if="n">
        <span
          class="flex h-1.5 w-[54px] overflow-hidden rounded-[3px] bg-line"
          aria-hidden="true"
        >
          <span class="bg-ok" :style="{ width: `${parts.staged}%` }" />
          <span class="bg-warn" :style="{ width: `${parts.modified}%` }" />
          <span class="bg-dim" :style="{ width: `${parts.untracked}%` }" />
          <span class="bg-err" :style="{ width: `${parts.conflicts}%` }" />
        </span>
        <span
          class="font-mono text-[11px]"
          :class="r.conflicts ? 'text-err-fg' : 'text-warn-fg'"
          >{{ n }}</span
        >
        <span class="sr-only">{{ changeSummary(r) }}</span>
      </template>
      <span v-else class="text-dim" aria-label="Working tree clean">—</span>
    </span>

    <span role="cell" class="flex min-w-0 items-center gap-2">
      <template v-if="r.last">
        <span
          :title="`${r.last.author} <${r.last.email}>`"
          class="dd-avatar grid size-5 shrink-0 place-items-center rounded-full text-[9.5px] font-semibold"
          :style="{ '--h': hue }"
          >{{ initials(r.last.author) }}</span
        >
        <span
          class="min-w-0 flex-1 truncate text-fg/80"
          :title="r.last.subject"
          >{{ r.last.subject }}</span
        >
        <span
          class="font-mono text-[11px] whitespace-nowrap text-muted"
          :title="new Date(r.last.time * 1000).toLocaleString()"
          >{{ shortAgo(r.last.time, now) }}</span
        >
      </template>
      <span v-else-if="!r.problem" class="pl-7 text-[12px] text-dim"
        >No commits yet</span
      >
    </span>

    <span role="cell" class="flex flex-wrap gap-1">
      <span
        v-for="b in list"
        :key="b.label"
        :title="b.title"
        class="inline-flex h-5 items-center rounded border px-1.5 font-mono text-[10.5px] font-medium whitespace-nowrap"
        :class="[
          TONE_TEXT[b.tone],
          {
            err: 'border-err/40 bg-err/10',
            warn: 'border-warn/40 bg-warn/10',
            off: 'border-line bg-raised',
            ok: 'border-ok/40 bg-ok/10',
            info: 'border-info/40 bg-info/10',
          }[b.tone],
        ]"
        >{{ b.label }}</span
      >
    </span>

    <span
      role="cell"
      class="flex justify-end gap-0.5 opacity-0 transition-opacity duration-100 group-focus-within/row:opacity-100 group-hover/row:opacity-100"
    >
      <RouterLink
        :to="`/git/${r.id}`"
        :aria-label="`Open ${r.name}`"
        title="Open repository"
        class="grid size-[26px] place-items-center rounded-[5px] text-muted hover:bg-raised hover:text-fg"
      >
        <IconExternal class="size-[15px]" />
      </RouterLink>
      <button
        v-for="a in actions"
        :key="a.key"
        type="button"
        :disabled="!writeEnabled || blocked"
        :aria-label="a.label"
        :title="a.tip"
        class="relative grid size-[26px] place-items-center rounded-[5px] text-muted hover:bg-raised hover:text-fg disabled:cursor-not-allowed disabled:text-dim/70 disabled:hover:bg-transparent"
        @click.stop="runAction(a.key)"
      >
        <component :is="a.icon" class="size-[15px]" />
        <IconSecret
          v-if="!writeEnabled && !blocked"
          class="absolute right-0.5 bottom-0.5 size-2.5"
        />
      </button>
    </span>
  </div>
</template>
