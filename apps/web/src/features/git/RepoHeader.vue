<script setup lang="ts">
import { type Component, computed, ref } from "vue";

import { toast } from "vue-sonner";

import {
  IconBranch,
  IconCheck,
  IconChevronDown,
  IconGitFetch,
  IconGitPull,
  IconGitPush,
  IconSearch,
  IconSecret,
  IconTerminal,
} from "@/icons";

import Menu, { type MenuItem } from "@/components/ui/Menu.vue";
import Popover from "@/components/ui/Popover.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitBranch, GitRepo } from "@/api/types";
import { useGitStore } from "@/stores/git";
import { useGitOpsStore } from "@/stores/gitOps";
import { useSystemStore } from "@/stores/system";

const props = defineProps<{
  repo: GitRepo;
  branches: GitBranch[];
  writeEnabled: boolean;
}>();
const emit = defineEmits<{ changed: [repo: GitRepo]; reload: [] }>();

const ops = useGitOpsStore();
const busy = computed(() => ops.running(props.repo.id));

const system = useSystemStore();
const git = useGitStore();

const r = computed(() => props.repo);
const open = ref(false);
const find = ref("");
const saving = ref(false);

const baseTip = computed(() =>
  r.value.base
    ? `${r.value.base_behind} commits behind and ${r.value.base_ahead} ahead of ${r.value.base}`
    : "Nothing to compare with",
);
/** bar widths: the larger side fills, the other in proportion (at least a sliver) */
const widths = computed(() => {
  const m = Math.max(r.value.base_ahead, r.value.base_behind, 1);
  const w = (n: number) => (n ? Math.max(8, Math.round((n / m) * 36)) : 0);
  return { a: w(r.value.base_ahead), b: w(r.value.base_behind) };
});

const options = computed(() => {
  const q = find.value.trim().toLowerCase();
  return props.branches
    .filter(
      (b) =>
        b.name !== r.value.branch && (!q || b.name.toLowerCase().includes(q)),
    )
    .sort(
      (a, b) =>
        Number(a.remote) - Number(b.remote) || b.last.time - a.last.time,
    )
    .slice(0, 12);
});

async function pick(name: string) {
  saving.value = true;
  try {
    const row = await gitApi.setBase(r.value.id, name);
    git.upsert(row);
    emit("changed", row);
    open.value = false;
  } catch (e) {
    toast.error("Couldn’t change the comparison", {
      description: errorMessage(e),
    });
  } finally {
    saving.value = false;
  }
}

const progress = computed(() => r.value.progress);
const lockTip = " — turn on changes in Settings → Git";
const blocked = computed(() => r.value.problem === "not_owned");

type Act = {
  key: string;
  label: string;
  icon: Component;
  count: string;
  tip: string;
  disabled: string;
  run: () => void;
  more?: MenuItem[];
};
const upstreamName = computed(() => r.value.upstream?.split("/")[0] ?? "");
const writes = computed<Act[]>(() => {
  const off = !props.writeEnabled
    ? lockTip
    : blocked.value
      ? " — not your repository"
      : "";
  const detached = r.value.detached
    ? "HEAD is detached: check out a branch first"
    : "";
  const noUp =
    !r.value.upstream || r.value.upstream_gone
      ? "This branch has no upstream to pull from"
      : "";
  return [
    {
      key: "fetch",
      label: "Fetch",
      icon: IconGitFetch,
      count: "",
      tip: `git fetch --all --prune${off}`,
      disabled: off || (busy.value ? "Another git command is running" : ""),
      run: () => void ops.start(r.value.id, "fetch"),
    },
    {
      key: "pull",
      label: "Pull",
      icon: IconGitPull,
      count: r.value.behind ? `↓${r.value.behind}` : "",
      tip: `git pull --ff-only${off}`,
      disabled:
        off ||
        detached ||
        noUp ||
        (busy.value ? "Another git command is running" : ""),
      run: () => void ops.start(r.value.id, "pull"),
      more: [
        {
          label: "Pull with rebase (autostash)",
          onSelect: () => void ops.start(r.value.id, "pull", { rebase: true }),
        },
      ],
    },
    {
      key: "push",
      label: "Push",
      icon: IconGitPush,
      count: r.value.ahead ? `↑${r.value.ahead}` : "",
      tip: r.value.upstream
        ? `git push to ${r.value.upstream}${off}`
        : `First push: sets the upstream on the remote${off}`,
      disabled:
        off || detached || (busy.value ? "Another git command is running" : ""),
      run: () => void ops.start(r.value.id, "push"),
      more: [
        {
          label: "Push with tags (--follow-tags)",
          onSelect: () =>
            void ops.start(r.value.id, "push", { follow_tags: true }),
        },
        {
          label: "Force push (with lease)…",
          danger: true,
          onSelect: () => {
            if (
              window.confirm(
                `Force push ${r.value.branch}? Commits on ${r.value.upstream || "the remote"} that you do not have are replaced. --force-with-lease refuses if someone pushed since your last fetch.`,
              )
            )
              void ops.start(r.value.id, "push", { force: true });
          },
        },
      ],
    },
    {
      key: "term",
      label: "Terminal",
      icon: IconTerminal,
      count: "",
      tip: `A shell in ${system.short(r.value.dir)}${off}`,
      disabled: off,
      run: () => void ops.start(r.value.id, "shell"),
    },
  ];
});
void upstreamName.value;

const continuing = ref(false);
async function abort() {
  const p = progress.value;
  if (!p) return;
  if (
    !window.confirm(
      `Abort the ${p.kind}? Everything goes back to how it was before it started.`,
    )
  )
    return;
  continuing.value = true;
  try {
    await gitApi.abort(r.value.id);
    toast.success(`${p.kind[0]!.toUpperCase()}${p.kind.slice(1)} aborted`);
  } catch (e) {
    toast.error("Couldn’t abort", { description: errorMessage(e) });
  } finally {
    continuing.value = false;
    emit("reload");
  }
}
</script>

<template>
  <div>
    <div
      v-if="progress"
      role="status"
      class="flex flex-wrap items-center gap-x-3 gap-y-2 border-b px-4 py-[7px] text-[12.5px]"
      :class="
        r.conflicts ? 'border-err/40 bg-err/10' : 'border-warn/40 bg-warn/10'
      "
    >
      <span
        class="font-semibold"
        :class="r.conflicts ? 'text-err-fg' : 'text-warn-fg'"
      >
        <template v-if="progress.kind === 'rebase'">
          Rebasing
          <span class="font-mono">{{ progress.branch || "HEAD" }}</span>
          <template v-if="progress.onto">
            onto <span class="font-mono">{{ progress.onto }}</span></template
          >
          <template v-if="progress.step && progress.total">
            — {{ progress.step }} of {{ progress.total }}</template
          >
        </template>
        <template v-else>{{
          progress.kind === "am"
            ? "Applying patches"
            : `A ${progress.kind} is in progress`
        }}</template>
      </span>
      <span
        v-if="progress.step && progress.total"
        class="flex h-1 w-[90px] overflow-hidden rounded-sm bg-warn/20"
        aria-hidden="true"
      >
        <span
          class="bg-warn"
          :style="{
            width: `${Math.round((progress.step / progress.total) * 100)}%`,
          }"
        />
      </span>
      <span v-if="r.conflicts" class="text-fg/75">
        resolve {{ r.conflicts }}
        {{ r.conflicts === 1 ? "conflict" : "conflicts" }} to continue
      </span>
      <span v-if="writeEnabled" class="ml-auto flex gap-1.5">
        <button
          type="button"
          :disabled="continuing || r.conflicts > 0 || busy"
          :title="
            r.conflicts
              ? 'Resolve and stage every conflict first'
              : `git ${progress.kind} --continue`
          "
          class="h-[26px] rounded-md bg-accent px-2.5 text-[12px] font-semibold text-accent-fg disabled:bg-raised disabled:text-dim"
          @click="ops.start(r.id, 'continue')"
        >
          Continue
        </button>
        <button
          type="button"
          :disabled="continuing"
          class="h-[26px] rounded-md border border-line-strong px-2.5 text-[12px] hover:bg-hover"
          @click="abort"
        >
          Abort
        </button>
      </span>
      <span v-else class="ml-auto text-[11.5px] text-muted"
        >Turn on changes in Settings → Git to continue or abort.</span
      >
    </div>

    <header
      class="flex flex-wrap items-center gap-x-3.5 gap-y-2 border-b border-line px-4 py-2.5"
    >
      <div class="flex min-w-0 flex-wrap items-baseline gap-2">
        <RouterLink to="/git" class="text-[12.5px] text-muted hover:text-fg"
          >Git</RouterLink
        >
        <span class="text-dim">/</span>
        <h1 class="text-[15px] font-semibold">{{ r.name }}</h1>
        <span class="font-mono text-[11.5px] text-muted">{{
          system.short(r.dir)
        }}</span>
      </div>

      <span
        class="flex h-[26px] items-center gap-1.5 rounded-md border px-2 font-mono text-[12px]"
        :class="
          r.detached
            ? 'border-warn/40 bg-warn/10 text-warn-fg'
            : 'border-line-strong bg-surface'
        "
        :title="
          r.detached
            ? `HEAD is detached at ${r.head}`
            : 'Current branch (switching comes with the next Git update)'
        "
      >
        <IconBranch class="size-3.5 opacity-70" />
        {{ r.detached ? r.head : r.branch || "—" }}
      </span>

      <span
        v-if="r.upstream"
        class="font-mono text-[12px]"
        :title="
          r.upstream_gone
            ? `${r.upstream} no longer exists`
            : `↑${r.ahead} ↓${r.behind} vs ${r.upstream}`
        "
      >
        <span class="font-sans text-[11px] text-muted"
          >{{ r.upstream.split("/")[0] }}
        </span>
        <template v-if="r.upstream_gone"
          ><span class="text-warn-fg">gone</span></template
        >
        <template v-else
          ><span class="text-ok-fg">↑{{ r.ahead }}</span>
          <span class="text-info-fg">↓{{ r.behind }}</span></template
        >
      </span>
      <span v-else-if="r.branch" class="text-[11.5px] text-dim"
        >no upstream</span
      >

      <Popover
        v-if="r.base || branches.length"
        v-model:open="open"
        panel-class="w-[320px] p-1"
      >
        <template #trigger="{ toggle }">
          <button
            type="button"
            aria-haspopup="listbox"
            :aria-expanded="open"
            :title="baseTip"
            class="flex h-[26px] items-center gap-[7px] rounded-md border bg-surface px-2 text-[11.5px] text-muted hover:text-fg"
            :class="open ? 'border-accent' : 'border-line-strong'"
            @click="toggle"
          >
            vs <span class="font-mono text-fg">{{ r.base || "—" }}</span>
            <span
              class="grid w-[112px] items-center"
              style="grid-template-columns: minmax(0, 1fr) 1px minmax(0, 1fr)"
            >
              <span class="flex items-center justify-end gap-1 pr-[3px]">
                <span class="font-mono text-[11px] text-info-fg"
                  >↓{{ r.base_behind }}</span
                >
                <span
                  class="h-1.5 rounded-l-sm bg-info"
                  :style="{ width: `${widths.b}px` }"
                />
              </span>
              <span class="h-3.5 bg-line-strong" />
              <span class="flex items-center gap-1 pl-[3px]">
                <span
                  class="h-1.5 rounded-r-sm bg-ok"
                  :style="{ width: `${widths.a}px` }"
                />
                <span class="font-mono text-[11px] text-ok-fg"
                  >↑{{ r.base_ahead }}</span
                >
              </span>
            </span>
            <IconChevronDown class="size-3" />
          </button>
        </template>
        <div role="listbox" aria-label="Compare with branch">
          <div class="px-2 pt-1.5 pb-1 text-[11px] text-muted">
            Compare
            <span class="font-mono text-fg/85">{{ r.branch || r.head }}</span>
            with
          </div>
          <label
            class="mx-1 mb-1 flex h-[26px] items-center gap-1.5 rounded-[5px] border border-line-strong bg-app px-[7px] text-muted"
          >
            <IconSearch class="size-3" />
            <input
              v-model="find"
              aria-label="Find a branch"
              placeholder="Find a branch…"
              class="min-w-0 flex-1 bg-transparent text-[11.5px] text-fg"
            />
          </label>
          <button
            v-for="b in options"
            :key="b.name"
            type="button"
            role="option"
            :aria-selected="b.name === r.base"
            :disabled="saving"
            class="grid min-h-7 w-full items-center gap-2 rounded-[5px] px-2 text-left hover:bg-hover"
            style="grid-template-columns: 14px minmax(0, 1fr) auto"
            @click="pick(b.name)"
          >
            <IconCheck
              v-if="b.name === r.base"
              class="size-3 text-accent-text"
            />
            <span v-else />
            <span class="truncate font-mono text-[12px]"
              >{{ b.name }}
              <span v-if="b.remote" class="font-sans text-[10.5px] text-muted"
                >remote</span
              ></span
            >
            <span
              class="font-mono text-[11px] whitespace-nowrap"
              title="compared with the current base"
            >
              <span class="text-muted">{{ b.last.short }}</span>
            </span>
          </button>
          <p v-if="!options.length" class="px-2 py-2 text-[12px] text-muted">
            No other branch.
          </p>
          <div
            class="mt-1 flex items-center justify-between border-t border-line px-2 pt-1.5 pb-1 text-[11px] text-muted"
          >
            <span>Default: the repository’s main branch</span>
            <button
              type="button"
              class="text-accent-text hover:underline"
              :disabled="saving"
              @click="pick('')"
            >
              Reset
            </button>
          </div>
        </div>
      </Popover>

      <div class="ml-auto flex shrink-0 gap-1">
        <div v-for="w in writes" :key="w.key" class="flex">
          <button
            type="button"
            :disabled="!!w.disabled"
            :aria-label="w.label"
            :title="w.disabled || w.tip"
            class="flex h-7 items-center gap-1.5 border border-line-strong px-2 text-[12.5px] hover:bg-hover disabled:cursor-not-allowed disabled:border-dashed disabled:text-dim"
            :class="w.more && !w.disabled ? 'rounded-l-md' : 'rounded-md'"
            @click="w.run()"
          >
            <component :is="w.icon" class="size-3.5" />
            <span class="hidden 2xl:inline">{{ w.label }}</span>
            <span v-if="w.count" class="font-mono text-[11px]">{{
              w.count
            }}</span>
            <IconSecret v-if="!writeEnabled" class="size-3" />
          </button>
          <Menu v-if="w.more && !w.disabled" :items="w.more" align="end">
            <template #trigger="{ toggle, open: o }">
              <button
                type="button"
                :aria-label="`More ${w.label} options`"
                :aria-expanded="o"
                class="grid h-7 w-5 place-items-center rounded-r-md border border-l-0 border-line-strong text-muted hover:bg-hover hover:text-fg"
                @click="toggle"
              >
                <IconChevronDown class="size-3" />
              </button>
            </template>
          </Menu>
        </div>
      </div>
    </header>
  </div>
</template>
