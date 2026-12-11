<script setup lang="ts">
import { computed, nextTick, ref } from "vue";

import { toast } from "vue-sonner";

import { IconMore, IconSearch } from "@/icons";

import Menu, { type MenuItem } from "@/components/ui/Menu.vue";

import { ApiError, errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitBranch, GitRepo, GitRepoDetail } from "@/api/types";
import { useGitOpsStore } from "@/stores/gitOps";
import { shortAgo } from "@/utils/git";

import MergeDialog from "./MergeDialog.vue";

/** Local and remote branches with checkout, create, rename, delete, merge and rebase. */
const props = defineProps<{
  repo: GitRepo;
  branches: GitBranch[];
  writeEnabled: boolean;
  dirty: boolean;
}>();
const emit = defineEmits<{
  updated: [d: GitRepoDetail];
  compare: [from: string, to: string];
}>();

const mergeOpen = ref(false);
const mergeFrom = ref("");

const ops = useGitOpsStore();
const now = new Date();
const find = ref("");
const busy = ref(false);
const lockTip = "Turn on changes in Settings → Git";

const match = (b: GitBranch) =>
  !find.value.trim() ||
  b.name.toLowerCase().includes(find.value.trim().toLowerCase());
const local = computed(() =>
  props.branches.filter((b) => !b.remote && match(b)),
);
const remote = computed(() =>
  props.branches.filter((b) => b.remote && match(b)),
);

async function act(
  f: () => Promise<GitRepoDetail>,
  ok: string,
  fail: string,
): Promise<boolean> {
  if (!props.writeEnabled || busy.value) return false;
  busy.value = true;
  try {
    emit("updated", await f());
    if (ok) toast.success(ok);
    return true;
  } catch (e) {
    toast.error(fail, { description: errorMessage(e) });
    return false;
  } finally {
    busy.value = false;
  }
}

// ---- checkout ----
const dirtyFor = ref<GitBranch | null>(null);
async function checkout(b: GitBranch) {
  if (props.dirty) {
    dirtyFor.value = b;
    return;
  }
  await doCheckout(b, {});
}
async function doCheckout(
  b: GitBranch,
  o: { stash?: boolean; carry?: boolean },
) {
  dirtyFor.value = null;
  if (!props.writeEnabled || busy.value) return;
  busy.value = true;
  try {
    emit("updated", await gitApi.checkout(props.repo.id, b.name, o));
    toast.success(
      `Switched to ${b.remote ? b.name.slice(b.name.indexOf("/") + 1) : b.name}`,
      {
        description: o.stash ? "Your changes are in the stash list" : undefined,
      },
    );
  } catch (e) {
    const code = e instanceof ApiError ? e.code : "";
    if (code === "dirty") dirtyFor.value = b;
    else
      toast.error("Couldn’t switch", {
        description:
          errorMessage(e) + (o.carry ? " Try “Stash them” instead." : ""),
      });
  } finally {
    busy.value = false;
  }
}

// ---- new branch ----
const showNew = ref(false);
const newName = ref("");
const newFrom = ref("");
const newCheckout = ref(true);
const nameInput = ref<HTMLInputElement | null>(null);
async function openNew(from = "") {
  showNew.value = true;
  newFrom.value = from;
  await nextTick();
  nameInput.value?.focus();
}
async function create() {
  const name = newName.value.trim();
  if (!name) return;
  if (
    await act(
      () =>
        gitApi.createBranch(
          props.repo.id,
          name,
          newFrom.value,
          newCheckout.value,
        ),
      `Created ${name}`,
      "Couldn’t create the branch",
    )
  ) {
    showNew.value = false;
    newName.value = "";
  }
}

// ---- rename / delete ----
const renaming = ref<string | null>(null);
const renameTo = ref("");
async function rename(b: GitBranch) {
  const to = renameTo.value.trim();
  if (!to || to === b.name) return void (renaming.value = null);
  if (
    await act(
      () => gitApi.renameBranch(props.repo.id, b.name, to),
      `Renamed to ${to}`,
      "Couldn’t rename",
    )
  )
    renaming.value = null;
}
const deleting = ref<string | null>(null);
const typed = ref("");
async function remove(b: GitBranch) {
  if (b.merged) {
    if (
      !window.confirm(
        `Delete ${b.name}? Its commits are merged, nothing is lost.`,
      )
    )
      return;
    await act(
      () => gitApi.deleteBranch(props.repo.id, b.name),
      `Deleted ${b.name}`,
      "Couldn’t delete",
    );
    return;
  }
  deleting.value = b.name;
  typed.value = "";
}
async function removeTyped(b: GitBranch) {
  if (typed.value !== b.name) return;
  if (
    await act(
      () => gitApi.deleteBranch(props.repo.id, b.name, typed.value),
      `Deleted ${b.name}`,
      "Couldn’t delete",
    )
  )
    deleting.value = null;
}

function menu(b: GitBranch): MenuItem[] {
  const cur = props.repo.branch;
  const items: MenuItem[] = [];
  if (!b.current)
    items.push(
      {
        label: `Merge into ${cur || "HEAD"}…`,
        disabled: props.dirty || !cur,
        hint: props.dirty ? "Commit or stash your changes first" : undefined,
        onSelect: () => {
          mergeFrom.value = b.name;
          mergeOpen.value = true;
        },
      },
      {
        label: `Rebase ${cur || "HEAD"} onto ${b.name}`,
        disabled: props.dirty || !cur,
        hint: props.dirty ? "Commit or stash your changes first" : undefined,
        onSelect: () => {
          if (
            window.confirm(
              `Rebase ${cur} onto ${b.name}? Your commits get new hashes; do not rebase commits others already pulled.`,
            )
          )
            void ops.start(props.repo.id, "rebase", { rev: b.name });
        },
      },
    );
  if (!b.current)
    items.push({
      label: `Compare with ${cur || "HEAD"}`,
      separator: true,
      onSelect: () => emit("compare", b.name, cur || "HEAD"),
    });
  items.push({
    label: "New branch from here…",
    onSelect: () => void openNew(b.name),
  });
  if (!b.remote) {
    items.push({
      label: "Rename…",
      separator: true,
      onSelect: () => {
        renaming.value = b.name;
        renameTo.value = b.name;
      },
    });
    if (!b.current)
      items.push({
        label: "Delete…",
        danger: true,
        onSelect: () => void remove(b),
      });
  }
  return items;
}
</script>

<template>
  <section class="max-w-[1080px] p-4">
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <label
        class="flex h-7 w-[260px] items-center gap-1.5 rounded-md border border-line-strong bg-app px-2 text-muted focus-within:border-accent"
      >
        <IconSearch class="size-3.5" />
        <input
          v-model="find"
          aria-label="Filter branches"
          :placeholder="`Filter ${branches.length} branches`"
          class="min-w-0 flex-1 bg-transparent text-[12px] text-fg"
        />
      </label>
      <button
        type="button"
        :disabled="!writeEnabled"
        :title="writeEnabled ? 'Create a branch' : lockTip"
        class="ml-auto h-7 rounded-md border border-line-strong px-2.5 text-[12.5px] hover:bg-hover disabled:cursor-not-allowed disabled:text-dim"
        @click="openNew()"
      >
        + New branch
      </button>
    </div>

    <form
      v-if="showNew"
      class="mb-3 flex flex-wrap items-end gap-2.5 rounded-lg border border-line bg-sidebar p-3"
      @submit.prevent="create"
      @keydown.escape="showNew = false"
    >
      <label class="flex flex-col gap-1 text-[11.5px] text-muted">
        Name
        <input
          ref="nameInput"
          v-model="newName"
          aria-label="New branch name"
          placeholder="fix/vat-rounding"
          class="h-7 w-[220px] rounded-md border border-line-strong bg-app px-2 font-mono text-[12.5px] text-fg focus:border-accent"
        />
      </label>
      <label class="flex flex-col gap-1 text-[11.5px] text-muted">
        From
        <input
          v-model="newFrom"
          list="dd-branch-from"
          aria-label="Start point"
          placeholder="HEAD"
          class="h-7 w-[200px] rounded-md border border-line-strong bg-app px-2 font-mono text-[12.5px] text-fg focus:border-accent"
        />
        <datalist id="dd-branch-from">
          <option v-for="b in branches" :key="b.name" :value="b.name" />
        </datalist>
      </label>
      <label class="flex h-7 items-center gap-1.5 text-[12px]">
        <input
          v-model="newCheckout"
          type="checkbox"
          class="accent-[var(--color-accent)]"
        />
        Check it out
      </label>
      <button
        type="submit"
        :disabled="!newName.trim() || busy"
        class="h-7 rounded-md bg-accent px-3 text-[12.5px] font-semibold text-accent-fg disabled:bg-raised disabled:text-dim"
      >
        Create
      </button>
      <button
        type="button"
        class="h-7 rounded-md px-2 text-[12.5px] text-muted hover:text-fg"
        @click="showNew = false"
      >
        Cancel
      </button>
    </form>

    <div
      v-if="dirtyFor"
      role="alertdialog"
      aria-label="Uncommitted changes"
      class="mb-3 flex flex-wrap items-center gap-2.5 rounded-lg border border-warn/40 bg-warn/10 px-3 py-2 text-[12.5px]"
    >
      <span
        >You have uncommitted changes. Switching to
        <b class="font-mono">{{ dirtyFor.name }}</b>:</span
      >
      <button
        type="button"
        class="h-[26px] rounded-md bg-accent px-2.5 text-[12px] font-semibold text-accent-fg"
        @click="doCheckout(dirtyFor, { stash: true })"
      >
        Stash them
      </button>
      <button
        type="button"
        title="git keeps them if they do not conflict with the other branch"
        class="h-[26px] rounded-md border border-line-strong px-2.5 text-[12px] hover:bg-hover"
        @click="doCheckout(dirtyFor, { carry: true })"
      >
        Take them along
      </button>
      <button
        type="button"
        class="h-[26px] rounded-md px-2 text-[12px] text-muted hover:text-fg"
        @click="dirtyFor = null"
      >
        Cancel
      </button>
    </div>

    <div
      v-for="list in [local, remote]"
      :key="list === local ? 'l' : 'r'"
      class="mb-5"
    >
      <h2 class="mb-1 text-[12px] font-semibold text-muted">
        {{ list === local ? "Local" : "Remote" }}
        <span class="font-mono font-normal">{{ list.length }}</span>
      </h2>
      <div
        class="rounded-lg border border-line"
        role="table"
        :aria-label="list === local ? 'Local branches' : 'Remote branches'"
      >
        <div
          role="row"
          class="dd-branch-cols grid h-7 items-center gap-3 border-b border-line px-3 text-[11px] text-muted"
        >
          <span role="columnheader">branch</span>
          <span role="columnheader">tracking</span>
          <span role="columnheader">sync</span>
          <span role="columnheader" :title="`behind · ahead of ${repo.base}`"
            >vs {{ repo.base || "base" }}</span
          >
          <span role="columnheader" class="text-right">updated</span>
          <span />
        </div>
        <template v-for="b in list" :key="b.name">
          <div
            role="row"
            class="group/br dd-branch-cols grid min-h-9 items-center gap-3 border-b border-line/60 px-3 last:border-b-0"
          >
            <span role="cell" class="flex min-w-0 items-center gap-2">
              <form
                v-if="renaming === b.name"
                class="flex flex-1 gap-1"
                @submit.prevent="rename(b)"
                @keydown.escape="renaming = null"
              >
                <input
                  v-model="renameTo"
                  aria-label="New name"
                  class="h-6 min-w-0 flex-1 rounded border border-accent bg-app px-1.5 font-mono text-[12px]"
                />
                <button
                  type="submit"
                  class="rounded px-1.5 text-[11.5px] text-accent-text"
                >
                  Save
                </button>
              </form>
              <template v-else>
                <span
                  class="truncate font-mono text-[12px]"
                  :class="b.current ? 'font-semibold text-fg' : ''"
                  >{{ b.name }}</span
                >
                <span
                  v-if="b.current"
                  class="rounded bg-accent-soft px-1 text-[10px] font-semibold text-accent-text"
                  >HEAD</span
                >
                <span
                  v-if="!b.merged && !b.current && !b.remote"
                  class="text-[10.5px] whitespace-nowrap text-warn-fg"
                  >not merged</span
                >
              </template>
            </span>
            <span role="cell" class="truncate font-mono text-[11px] text-muted">
              <template v-if="b.upstream"
                >→ {{ b.upstream
                }}<span v-if="b.upstream_gone" class="text-warn-fg">
                  (gone)</span
                ></template
              >
              <template v-else-if="!b.remote">no upstream</template>
            </span>
            <span role="cell" class="font-mono text-[11px]">
              <span v-if="b.ahead" class="text-ok-fg">↑{{ b.ahead }} </span>
              <span v-if="b.behind" class="text-info-fg">↓{{ b.behind }}</span>
              <span
                v-if="!b.ahead && !b.behind && b.upstream && !b.upstream_gone"
                class="text-dim"
                >✓</span
              >
            </span>
            <span role="cell" class="font-mono text-[11px]">
              <template v-if="repo.base && b.name !== repo.base"
                ><span :class="b.base_behind ? 'text-info-fg' : 'text-dim'"
                  >↓{{ b.base_behind }}</span
                >
                <span class="text-dim">·</span>
                <span :class="b.base_ahead ? 'text-ok-fg' : 'text-dim'"
                  >↑{{ b.base_ahead }}</span
                ></template
              >
              <span v-else-if="b.name === repo.base" class="text-dim"
                >base</span
              >
            </span>
            <span
              role="cell"
              class="text-right font-mono text-[11px] text-muted"
              >{{ shortAgo(b.last.time, now) }}</span
            >
            <span role="cell" class="flex justify-end gap-1">
              <template v-if="writeEnabled">
                <button
                  v-if="!b.current"
                  type="button"
                  :disabled="busy"
                  class="h-6 rounded border border-line-strong px-2 text-[11.5px] opacity-0 group-focus-within/br:opacity-100 group-hover/br:opacity-100 hover:bg-hover"
                  @click="checkout(b)"
                >
                  Checkout
                </button>
                <Menu :items="menu(b)" align="end">
                  <template #trigger="{ toggle, open: o }">
                    <button
                      type="button"
                      :aria-label="`More actions for ${b.name}`"
                      :aria-expanded="o"
                      class="grid size-6 place-items-center rounded text-muted hover:bg-hover hover:text-fg"
                      @click="toggle"
                    >
                      <IconMore class="size-3.5" />
                    </button>
                  </template>
                </Menu>
              </template>
            </span>
          </div>
          <div
            v-if="deleting === b.name"
            role="alertdialog"
            aria-label="Delete branch"
            class="flex flex-wrap items-center gap-2 border-b border-err/30 bg-err/10 px-3 py-2 text-[12.5px]"
          >
            <span
              ><b class="font-mono">{{ b.name }}</b> has commits that are not
              merged anywhere. Type its name to delete it.</span
            >
            <input
              v-model="typed"
              aria-label="Type the branch name"
              :placeholder="b.name"
              class="h-[26px] w-[200px] rounded-md border border-err/40 bg-app px-2 font-mono text-[12px]"
              @keydown.enter="removeTyped(b)"
            />
            <button
              type="button"
              class="h-[26px] rounded-md px-2 text-[12px] text-muted hover:text-fg"
              @click="deleting = null"
            >
              Cancel
            </button>
            <button
              type="button"
              :disabled="typed !== b.name || busy"
              class="h-[26px] rounded-md bg-err px-2.5 text-[12px] font-semibold text-white disabled:opacity-40"
              @click="removeTyped(b)"
            >
              Delete branch
            </button>
          </div>
        </template>
        <p v-if="!list.length" class="px-3 py-2 text-[12px] text-muted">
          {{ find ? "Nothing matches." : "None." }}
        </p>
      </div>
    </div>
    <MergeDialog v-model:open="mergeOpen" :repo="repo" :from="mergeFrom" />
  </section>
</template>
