<script setup lang="ts">
import { computed, ref } from "vue";

import { toast } from "vue-sonner";

import { IconAdd, IconMore, IconSearch, IconTag } from "@/icons";

import Btn from "@/components/ui/Btn.vue";
import Menu, { type MenuItem } from "@/components/ui/Menu.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitRemote, GitRepo, GitRepoDetail, GitTag } from "@/api/types";
import { useGitOpsStore } from "@/stores/gitOps";
import { shortAgo } from "@/utils/git";

/**
 * Tags: create one at HEAD (annotated with a message, or lightweight), push one,
 * push the branch with its tags, delete locally or on the remote. Deleting asks for
 * the name typed back; pushing and deleting on the remote run as live sessions.
 */
const props = defineProps<{
  repo: GitRepo;
  tags: GitTag[];
  remotes: GitRemote[];
  writeEnabled: boolean;
}>();
const emit = defineEmits<{
  updated: [d: GitRepoDetail];
  commit: [hash: string];
  compare: [rev: string];
}>();

const ops = useGitOpsStore();
const now = new Date();
const find = ref("");
const busy = ref(false);
const lockTip = "Turn on changes in Settings → Git";
const noRemote = computed(() => !props.remotes.length);

const list = computed(() => {
  const f = find.value.trim().toLowerCase();
  return f
    ? props.tags.filter(
        (t) =>
          t.name.toLowerCase().includes(f) ||
          t.subject.toLowerCase().includes(f),
      )
    : props.tags;
});

// ---- new tag ----
const creating = ref(false);
const newName = ref("");
const newMessage = ref("");
const annotated = ref(true);
async function create() {
  const name = newName.value.trim();
  if (!name || busy.value) return;
  busy.value = true;
  try {
    emit(
      "updated",
      await gitApi.createTag(
        props.repo.id,
        name,
        "",
        annotated.value ? newMessage.value.trim() || name : "",
      ),
    );
    toast.success(`Tagged ${props.repo.branch || "HEAD"} as ${name}`);
    creating.value = false;
    newName.value = "";
    newMessage.value = "";
  } catch (e) {
    toast.error("Couldn’t create the tag", { description: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}

// ---- delete ----
const deleting = ref<string | null>(null);
const typed = ref("");
async function remove(name: string) {
  if (typed.value !== name || busy.value) return;
  busy.value = true;
  try {
    emit("updated", await gitApi.deleteTag(props.repo.id, name, typed.value));
    toast.success(`Deleted the tag ${name}`, {
      description: "Only here: a pushed tag stays on the remote.",
    });
    deleting.value = null;
  } catch (e) {
    toast.error("Couldn’t delete the tag", { description: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}

function menu(t: GitTag): MenuItem[] {
  const off = !props.writeEnabled;
  return [
    {
      label: "Push this tag",
      disabled: off || noRemote.value,
      hint: off ? lockTip : noRemote.value ? "No remote" : undefined,
      onSelect: () =>
        void ops.start(props.repo.id, "push-tag", { tag: t.name }),
    },
    {
      label: `Compare with ${props.repo.branch || "HEAD"}`,
      onSelect: () => emit("compare", t.name),
    },
    {
      label: "Open in History",
      onSelect: () => emit("commit", t.hash),
    },
    {
      label: "Delete…",
      separator: true,
      danger: true,
      disabled: off,
      hint: off ? lockTip : undefined,
      onSelect: () => {
        deleting.value = t.name;
        typed.value = "";
      },
    },
    {
      label: "Delete on the remote…",
      danger: true,
      disabled: off || noRemote.value,
      hint: off ? lockTip : noRemote.value ? "No remote" : undefined,
      onSelect: () => {
        if (
          window.confirm(
            `Delete the tag ${t.name} on the remote? Others who fetched it keep their copy; the local tag stays.`,
          )
        )
          void ops.start(props.repo.id, "delete-remote-tag", { tag: t.name });
      },
    },
  ];
}
const date = (t: number) => new Date(t * 1000).toLocaleString();
</script>

<template>
  <section aria-label="Tags" class="flex max-w-[1000px] flex-col gap-3 p-4">
    <div class="flex flex-wrap items-center gap-2">
      <label
        class="flex h-7 max-w-[300px] min-w-[180px] flex-1 items-center gap-1.5 rounded-md border border-line-strong bg-app px-2 text-muted focus-within:border-accent"
      >
        <IconSearch class="size-3.5" />
        <input
          v-model="find"
          aria-label="Filter tags"
          placeholder="Filter tags"
          class="min-w-0 flex-1 bg-transparent text-[12.5px] text-fg outline-none"
        />
      </label>
      <span class="ml-auto flex gap-1.5">
        <Btn
          size="sm"
          :disabled="!writeEnabled || noRemote"
          :title="
            !writeEnabled
              ? lockTip
              : noRemote
                ? 'No remote'
                : 'git push --follow-tags: the branch and the annotated tags of the commits it pushes'
          "
          @click="ops.start(repo.id, 'push', { follow_tags: true })"
          >Push with tags</Btn
        >
        <Btn
          size="sm"
          variant="primary"
          :disabled="!writeEnabled"
          :title="writeEnabled ? '' : lockTip"
          @click="creating = !creating"
          ><IconAdd class="size-3.5" /> New tag</Btn
        >
      </span>
    </div>

    <form
      v-if="creating"
      aria-label="New tag"
      class="flex flex-col gap-2 rounded-lg border border-line bg-raised/40 p-3"
      @submit.prevent="create"
    >
      <p class="text-[12px] text-muted">
        At <b class="font-mono">{{ repo.branch || "HEAD" }}</b> ({{
          repo.head?.slice(0, 7)
        }}). To tag another commit, use its menu in History.
      </p>
      <div class="flex flex-wrap items-center gap-2">
        <input
          v-model="newName"
          aria-label="Tag name"
          placeholder="v1.2.0"
          class="h-8 w-[200px] rounded-md border border-line-strong bg-app px-2.5 font-mono text-[13px]"
          data-autofocus
        />
        <label class="flex items-center gap-1.5 text-[12.5px]">
          <input
            v-model="annotated"
            type="checkbox"
            class="accent-[var(--dd-accent)]"
          />
          Annotated
        </label>
        <input
          v-if="annotated"
          v-model="newMessage"
          aria-label="Tag message"
          placeholder="Message (default: the name)"
          maxlength="2000"
          class="h-8 min-w-[200px] flex-1 rounded-md border border-line-strong bg-app px-2.5 text-[13px]"
        />
      </div>
      <p class="text-[11.5px] text-dim">
        {{
          annotated
            ? "Annotated tags carry who and when, and are what “Push with tags” sends."
            : "A lightweight tag is just a name for the commit; push it on its own."
        }}
      </p>
      <span class="flex justify-end gap-1.5">
        <Btn size="sm" variant="ghost" @click="creating = false">Cancel</Btn>
        <Btn
          size="sm"
          variant="primary"
          type="submit"
          :disabled="!newName.trim() || busy"
          >Create tag</Btn
        >
      </span>
    </form>

    <div class="rounded-lg border border-line">
      <p
        v-if="!list.length"
        class="px-3 py-6 text-center text-[12.5px] text-muted"
      >
        {{ find ? "Nothing matches." : "No tags yet." }}
      </p>
      <template v-for="t in list" :key="t.name">
        <div
          class="group/tag flex items-center gap-3 border-b border-line/60 px-3 py-1.5 text-[12.5px] last:border-b-0"
        >
          <IconTag class="size-3.5 shrink-0 text-warn-fg" />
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
          <Menu :items="menu(t)" align="end">
            <template #trigger="{ toggle, open: o }">
              <button
                type="button"
                :aria-label="`More actions for ${t.name}`"
                :aria-expanded="o"
                class="grid size-6 place-items-center rounded text-muted hover:bg-hover hover:text-fg"
                @click="toggle"
              >
                <IconMore class="size-3.5" />
              </button>
            </template>
          </Menu>
        </div>
        <div
          v-if="deleting === t.name"
          role="alertdialog"
          aria-label="Delete tag"
          class="flex flex-wrap items-center gap-2 border-b border-err/30 bg-err/10 px-3 py-2 text-[12.5px]"
        >
          <span
            >Type <b class="font-mono">{{ t.name }}</b> to delete it here.</span
          >
          <input
            v-model="typed"
            aria-label="Type the tag name"
            :placeholder="t.name"
            class="h-[26px] w-[180px] rounded-md border border-err/40 bg-app px-2 font-mono text-[12px]"
            @keydown.enter="remove(t.name)"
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
            :disabled="typed !== t.name || busy"
            class="h-[26px] rounded-md bg-err px-2.5 text-[12px] font-semibold text-white disabled:opacity-40"
            @click="remove(t.name)"
          >
            Delete tag
          </button>
        </div>
      </template>
    </div>
  </section>
</template>
