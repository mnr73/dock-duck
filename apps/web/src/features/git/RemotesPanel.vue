<script setup lang="ts">
import { computed, ref } from "vue";

import { toast } from "vue-sonner";

import { IconAdd, IconMore } from "@/icons";

import Btn from "@/components/ui/Btn.vue";
import Menu, { type MenuItem } from "@/components/ui/Menu.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitRemote, GitRepo, GitRepoDetail } from "@/api/types";
import { useGitOpsStore } from "@/stores/gitOps";

/**
 * Remotes: add one, edit its URL (and a separate push URL: pull from one place,
 * push to another), rename, remove (the name typed back). When a
 * url.<base>.insteadOf rule in a git config makes git use another URL than the one
 * stored, both are shown: that is how an ssh remote ends up used as https.
 */
const props = defineProps<{
  repo: GitRepo;
  remotes: GitRemote[];
  writeEnabled: boolean;
}>();
const emit = defineEmits<{ updated: [d: GitRepoDetail] }>();

const ops = useGitOpsStore();
const busy = ref(false);
const lockTip = "Turn on changes in Settings → Git";

// ---- the form (add or edit) ----
const editing = ref<string | null>(null); // a remote's name, or "" for a new one
const name = ref("");
const url = ref("");
const push = ref("");
const separatePush = ref(false);
function openAdd() {
  editing.value = "";
  name.value = props.remotes.length ? "" : "origin";
  url.value = "";
  push.value = "";
  separatePush.value = false;
}
function openEdit(r: GitRemote) {
  editing.value = r.name;
  name.value = r.name;
  // start from what is stored, not from what a rewrite rule turned it into
  url.value = r.stored_url || r.url;
  const p = r.stored_push || r.push || "";
  push.value = p;
  separatePush.value = !!p && p !== url.value;
}
const masked = computed(
  () => url.value.includes("***") || push.value.includes("***"),
);
async function save() {
  if (busy.value || editing.value === null) return;
  busy.value = true;
  const p = separatePush.value ? push.value.trim() : "";
  try {
    const d =
      editing.value === ""
        ? await gitApi.addRemote(
            props.repo.id,
            name.value.trim(),
            url.value.trim(),
            p,
          )
        : await gitApi.editRemote(props.repo.id, editing.value, {
            new_name: name.value.trim(),
            url: url.value.trim(),
            push: p,
          });
    emit("updated", d);
    toast.success(
      editing.value === "" ? `Added ${name.value}` : `Saved ${name.value}`,
    );
    editing.value = null;
  } catch (e) {
    toast.error("Couldn’t save the remote", { description: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}

// ---- remove ----
const removing = ref<string | null>(null);
const typed = ref("");
async function remove(n: string) {
  if (typed.value !== n || busy.value) return;
  busy.value = true;
  try {
    emit("updated", await gitApi.removeRemote(props.repo.id, n, typed.value));
    toast.success(`Removed ${n}`, {
      description:
        "Its remote-tracking branches are gone too; the remote itself is untouched.",
    });
    removing.value = null;
  } catch (e) {
    toast.error("Couldn’t remove the remote", { description: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}

function menu(r: GitRemote): MenuItem[] {
  const off = !props.writeEnabled;
  return [
    {
      label: "Edit…",
      disabled: off,
      hint: off ? lockTip : undefined,
      onSelect: () => openEdit(r),
    },
    {
      label: "Fetch",
      disabled: off,
      hint: off ? lockTip : undefined,
      onSelect: () =>
        void ops.start(props.repo.id, "fetch", { remote: r.name }),
    },
    {
      label: "Remove…",
      separator: true,
      danger: true,
      disabled: off,
      hint: off ? lockTip : undefined,
      onSelect: () => {
        removing.value = r.name;
        typed.value = "";
      },
    },
  ];
}
const kind = (u: string) =>
  /^https?:\/\//.test(u)
    ? "https"
    : u.startsWith("/") || u.startsWith("file:")
      ? "local"
      : "ssh";
</script>

<template>
  <section aria-label="Remotes" class="flex max-w-[960px] flex-col gap-3 p-4">
    <div class="flex items-center gap-2">
      <p class="text-[12px] text-dim">
        A password or token in a URL is shown as ***.
      </p>
      <Btn
        size="sm"
        variant="primary"
        class="ml-auto"
        :disabled="!writeEnabled || editing !== null"
        :title="writeEnabled ? '' : lockTip"
        @click="openAdd"
        ><IconAdd class="size-3.5" /> Add remote</Btn
      >
    </div>

    <form
      v-if="editing !== null"
      :aria-label="editing ? `Edit ${editing}` : 'New remote'"
      class="flex flex-col gap-2.5 rounded-lg border border-line bg-raised/40 p-3"
      @submit.prevent="save"
    >
      <h3 class="text-[13px] font-semibold">
        {{ editing ? `Edit ${editing}` : "New remote" }}
      </h3>
      <label class="flex flex-col gap-1">
        <span class="text-[12px] font-semibold text-muted">Name</span>
        <input
          v-model="name"
          aria-label="Remote name"
          placeholder="origin"
          class="h-8 w-[220px] rounded-md border border-line-strong bg-app px-2.5 font-mono text-[13px]"
          data-autofocus
        />
      </label>
      <label class="flex flex-col gap-1">
        <span class="text-[12px] font-semibold text-muted"
          >URL
          <span class="font-normal">{{
            separatePush ? "(fetch and pull)" : "(fetch, pull and push)"
          }}</span></span
        >
        <input
          v-model="url"
          aria-label="Remote URL"
          placeholder="git@github.com:you/repo.git"
          class="h-8 rounded-md border border-line-strong bg-app px-2.5 font-mono text-[12.5px]"
        />
      </label>
      <label class="flex items-center gap-2 text-[12.5px]">
        <input
          v-model="separatePush"
          type="checkbox"
          class="accent-[var(--dd-accent)]"
        />
        Push somewhere else
        <span class="text-[11.5px] text-dim"
          >(remote.{{ name || "…" }}.pushurl: pull from the URL above, push
          here)</span
        >
      </label>
      <label v-if="separatePush" class="flex flex-col gap-1">
        <span class="text-[12px] font-semibold text-muted">Push URL</span>
        <input
          v-model="push"
          aria-label="Push URL"
          placeholder="ssh://git@git.example.com:2424/you/repo.git"
          class="h-8 rounded-md border border-line-strong bg-app px-2.5 font-mono text-[12.5px]"
        />
      </label>
      <p v-if="masked" class="text-[12px] text-warn-fg">
        This URL has a hidden password or token (***): type the whole URL again,
        or better, switch to ssh or a credential helper. A token in a URL is not
        accepted.
      </p>
      <p class="text-[11.5px] text-dim">
        ssh (<code class="font-mono">git@host:path</code>,
        <code class="font-mono">ssh://…</code>), https:// or a local path.
        Nothing is fetched until you press Fetch.
      </p>
      <span class="flex justify-end gap-1.5">
        <Btn size="sm" variant="ghost" @click="editing = null">Cancel</Btn>
        <Btn
          size="sm"
          variant="primary"
          type="submit"
          :disabled="
            busy ||
            !name.trim() ||
            !url.trim() ||
            (separatePush && !push.trim())
          "
          >{{ editing ? "Save" : "Add remote" }}</Btn
        >
      </span>
    </form>

    <p
      v-if="!remotes.length && editing === null"
      class="py-10 text-center text-muted"
    >
      No remotes.
    </p>
    <ul v-else-if="remotes.length" class="rounded-lg border border-line">
      <li
        v-for="rm in remotes"
        :key="rm.name"
        class="border-b border-line/60 last:border-b-0"
      >
        <div class="flex items-start gap-3 px-3 py-2">
          <span class="mt-0.5 font-mono text-[12.5px] font-semibold">{{
            rm.name
          }}</span>
          <div class="flex min-w-0 flex-1 flex-col gap-1 text-[12px]">
            <div class="flex min-w-0 items-baseline gap-2">
              <span class="w-11 shrink-0 text-[11px] text-dim">{{
                rm.push ? "fetch" : "url"
              }}</span>
              <span
                class="rounded border border-line px-1 text-[10.5px] text-muted"
                >{{ kind(rm.url) }}</span
              >
              <span
                class="min-w-0 truncate font-mono text-muted"
                :title="rm.url"
                >{{ rm.url }}</span
              >
            </div>
            <p
              v-if="rm.stored_url"
              class="ml-[52px] text-[11.5px] text-warn-fg"
            >
              Stored as
              <code class="font-mono">{{ rm.stored_url }}</code>; a
              <code class="font-mono">url.*.insteadOf</code> rule in your git
              config makes git use the URL above.
            </p>
            <div v-if="rm.push" class="flex min-w-0 items-baseline gap-2">
              <span class="w-11 shrink-0 text-[11px] text-dim">push</span>
              <span
                class="rounded border border-line px-1 text-[10.5px] text-muted"
                >{{ kind(rm.push) }}</span
              >
              <span
                class="min-w-0 truncate font-mono text-muted"
                :title="rm.push"
                >{{ rm.push }}</span
              >
            </div>
            <p
              v-if="rm.stored_push"
              class="ml-[52px] text-[11.5px] text-warn-fg"
            >
              Push stored as
              <code class="font-mono">{{ rm.stored_push }}</code>; a
              <code class="font-mono">url.*.pushInsteadOf</code> or
              <code class="font-mono">insteadOf</code> rule rewrites it.
            </p>
          </div>
          <Menu :items="menu(rm)" align="end">
            <template #trigger="{ toggle, open: o }">
              <button
                type="button"
                :aria-label="`More actions for ${rm.name}`"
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
          v-if="removing === rm.name"
          role="alertdialog"
          aria-label="Remove remote"
          class="flex flex-wrap items-center gap-2 border-t border-err/30 bg-err/10 px-3 py-2 text-[12.5px]"
        >
          <span
            >Type <b class="font-mono">{{ rm.name }}</b> to remove it (and its
            remote-tracking branches) from this repository.</span
          >
          <input
            v-model="typed"
            aria-label="Type the remote name"
            :placeholder="rm.name"
            class="h-[26px] w-[160px] rounded-md border border-err/40 bg-app px-2 font-mono text-[12px]"
            @keydown.enter="remove(rm.name)"
          />
          <button
            type="button"
            class="h-[26px] rounded-md px-2 text-[12px] text-muted hover:text-fg"
            @click="removing = null"
          >
            Cancel
          </button>
          <button
            type="button"
            :disabled="typed !== rm.name || busy"
            class="h-[26px] rounded-md bg-err px-2.5 text-[12px] font-semibold text-white disabled:opacity-40"
            @click="remove(rm.name)"
          >
            Remove remote
          </button>
        </div>
      </li>
    </ul>
  </section>
</template>
