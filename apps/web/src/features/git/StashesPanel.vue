<script setup lang="ts">
import { ref } from "vue";

import { toast } from "vue-sonner";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitRepo, GitRepoDetail, GitStash } from "@/api/types";
import { shortAgo } from "@/utils/git";

/** Stashes: save the working tree, apply, pop, drop. */
const props = defineProps<{
  repo: GitRepo;
  stashes: GitStash[];
  writeEnabled: boolean;
  dirty: boolean;
}>();
const emit = defineEmits<{ updated: [d: GitRepoDetail] }>();

const now = new Date();
const busy = ref(false);
const message = ref("");
const untracked = ref(false);
const lockTip = "Turn on changes in Settings → Git";

async function act(f: () => Promise<GitRepoDetail>, ok: string, fail: string) {
  if (!props.writeEnabled || busy.value) return;
  busy.value = true;
  try {
    emit("updated", await f());
    toast.success(ok);
  } catch (e) {
    toast.error(fail, { description: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}
async function save() {
  await act(
    () => gitApi.stashSave(props.repo.id, message.value, untracked.value),
    "Stashed",
    "Couldn’t stash",
  );
  message.value = "";
}
function run(s: GitStash, action: "apply" | "pop" | "drop") {
  if (
    action === "drop" &&
    !window.confirm(
      `Drop stash@{${s.index}} “${s.message || "no message"}”? This cannot be undone.`,
    )
  )
    return;
  void act(
    () => gitApi.stashAction(props.repo.id, action, s.index, s.hash),
    action === "drop"
      ? "Stash dropped"
      : action === "pop"
        ? "Stash applied and removed"
        : "Stash applied",
    `Couldn’t ${action} the stash`,
  );
}
</script>

<template>
  <section class="max-w-[900px] p-4">
    <form class="mb-3 flex flex-wrap items-center gap-2" @submit.prevent="save">
      <input
        v-model="message"
        aria-label="Stash message"
        :disabled="!writeEnabled"
        placeholder="Message (optional)"
        class="h-7 w-[280px] rounded-md border border-line-strong bg-app px-2 text-[12.5px] focus:border-accent disabled:opacity-60"
      />
      <label class="flex items-center gap-1.5 text-[12px]">
        <input
          v-model="untracked"
          type="checkbox"
          :disabled="!writeEnabled"
          class="accent-[var(--color-accent)]"
        />
        Include untracked files
      </label>
      <button
        type="submit"
        :disabled="!writeEnabled || busy || !dirty"
        :title="
          !writeEnabled
            ? lockTip
            : !dirty
              ? 'Nothing to stash'
              : 'git stash push'
        "
        class="h-7 rounded-md border border-line-strong px-2.5 text-[12.5px] hover:bg-hover disabled:cursor-not-allowed disabled:text-dim"
      >
        Stash changes
      </button>
    </form>
    <p v-if="!stashes.length" class="py-10 text-center text-muted">
      No stashes.
    </p>
    <ul v-else class="rounded-lg border border-line">
      <li
        v-for="s in stashes"
        :key="s.hash"
        class="group/st flex min-h-10 items-center gap-3 border-b border-line/60 px-3 last:border-b-0"
      >
        <span class="font-mono text-[11.5px] text-muted"
          >stash@{{ "{" + s.index + "}" }}</span
        >
        <span class="min-w-0 flex-1 truncate">{{
          s.message || "(no message)"
        }}</span>
        <span class="font-mono text-[11px] whitespace-nowrap text-muted"
          >{{ s.files }} {{ s.files === 1 ? "file" : "files" }}</span
        >
        <span
          v-if="s.branch"
          class="font-mono text-[11px] whitespace-nowrap text-muted"
          >⎇ {{ s.branch }}</span
        >
        <span class="font-mono text-[11px] whitespace-nowrap text-dim">{{
          shortAgo(s.time, now)
        }}</span>
        <span
          v-if="writeEnabled"
          class="flex gap-1 opacity-0 group-focus-within/st:opacity-100 group-hover/st:opacity-100"
        >
          <button
            type="button"
            :disabled="busy"
            class="h-6 rounded border border-line-strong px-2 text-[11.5px] hover:bg-hover"
            @click="run(s, 'apply')"
          >
            Apply
          </button>
          <button
            type="button"
            :disabled="busy"
            class="h-6 rounded border border-line-strong px-2 text-[11.5px] hover:bg-hover"
            @click="run(s, 'pop')"
          >
            Pop
          </button>
          <button
            type="button"
            :disabled="busy"
            class="h-6 rounded px-2 text-[11.5px] text-err-fg hover:bg-err/10"
            @click="run(s, 'drop')"
          >
            Drop
          </button>
        </span>
      </li>
    </ul>
  </section>
</template>
