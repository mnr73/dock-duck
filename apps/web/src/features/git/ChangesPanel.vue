<script setup lang="ts">
import { computed, ref, watch } from "vue";

import { onKeyStroke, useStorage } from "@vueuse/core";
import { toast } from "vue-sonner";

import { IconCheck, IconClose, IconError, IconSecret, IconUndo } from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import TerminalView from "@/features/terminal/TerminalView.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type {
  GitChanges,
  GitDiff,
  GitDiffKind,
  GitFileChange,
  GitIdentity,
  GitRepo,
  GitWriteAnswer,
  TerminalInfo,
} from "@/api/types";
import { useTerminalsStore } from "@/stores/terminals";
import { splitPath } from "@/utils/diff";

import DiffView from "./DiffView.vue";

const props = defineProps<{
  repo: GitRepo;
  changes: GitChanges;
  writeEnabled: boolean;
}>();
const emit = defineEmits<{
  updated: [a: GitWriteAnswer];
  reload: [];
  /** "who changed this line": the committed file at a line */
  blame: [path: string, rev: string, line: number];
}>();

const terminals = useTerminalsStore();

type Section = "conflicts" | "staged" | "unstaged" | "untracked";
const KIND: Record<Section, GitDiffKind> = {
  conflicts: "unstaged",
  staged: "staged",
  unstaged: "unstaged",
  untracked: "untracked",
};
const sections = computed(() =>
  (
    [
      { id: "conflicts", title: "Conflicts", files: props.changes.conflicts },
      { id: "staged", title: "Staged", files: props.changes.staged },
      { id: "unstaged", title: "Changes", files: props.changes.unstaged },
      { id: "untracked", title: "Untracked", files: props.changes.untracked },
    ] as const
  ).filter((s) => s.files.length),
);

const STATUS: Record<GitFileChange["status"], [string, string]> = {
  M: ["modified", "bg-warn/15 text-warn-fg"],
  A: ["added", "bg-ok/15 text-ok-fg"],
  D: ["deleted", "bg-err/15 text-err-fg"],
  R: ["renamed", "bg-info/15 text-info-fg"],
  C: ["copied", "bg-info/15 text-info-fg"],
  T: ["type changed", "bg-warn/15 text-warn-fg"],
  U: ["conflict", "bg-err/20 text-err-fg"],
  "?": ["untracked", "bg-raised text-muted"],
};

// ---- selection and diff ----
const selected = ref<{ section: Section; path: string } | null>(null);
const diff = ref<GitDiff | null>(null);
const diffError = ref("");
const loadingDiff = ref(false);

function pickFirst() {
  const s = sections.value[0];
  selected.value = s ? { section: s.id, path: s.files[0]!.path } : null;
}
// keep the selection if the file is still in the same list, else move to its new place
watch(
  () => props.changes,
  () => {
    const sel = selected.value;
    if (sel) {
      const here = sections.value
        .find((s) => s.id === sel.section)
        ?.files.some((f) => f.path === sel.path);
      if (here) return void loadDiff();
      const moved = sections.value.find((s) =>
        s.files.some((f) => f.path === sel.path),
      );
      if (moved)
        return void (selected.value = { section: moved.id, path: sel.path });
    }
    pickFirst();
  },
  { immediate: true },
);
// immediate: the watcher above already picked a file before this one existed
watch(selected, () => void loadDiff(), { deep: true, immediate: true });

async function loadDiff() {
  const sel = selected.value;
  if (!sel) {
    diff.value = null;
    return;
  }
  loadingDiff.value = true;
  try {
    const d = await gitApi.diff(props.repo.id, KIND[sel.section], sel.path);
    if (
      selected.value?.path === sel.path &&
      selected.value.section === sel.section
    ) {
      diff.value = d;
      diffError.value = "";
    }
  } catch (e) {
    diffError.value = errorMessage(e);
  } finally {
    loadingDiff.value = false;
  }
}

// ---- writes ----
const busy = ref(false);
const lockTip = "Turn on changes in Settings → Git";

async function run(f: () => Promise<GitWriteAnswer>, failTitle: string) {
  if (!props.writeEnabled || busy.value) return;
  busy.value = true;
  try {
    emit("updated", await f());
  } catch (e) {
    toast.error(failTitle, { description: errorMessage(e) });
    emit("reload");
  } finally {
    busy.value = false;
  }
}

const stage = (paths: string[], all = false) =>
  run(() => gitApi.stage(props.repo.id, paths, all), "Couldn’t stage");
const unstage = (paths: string[], all = false) =>
  run(() => gitApi.unstage(props.repo.id, paths, all), "Couldn’t unstage");
function discard(files: GitFileChange[]) {
  const n = files.length;
  const untracked = files.filter((f) => f.status === "?").length;
  const what =
    n === 1
      ? untracked
        ? `Delete the new file “${files[0]!.path}”?`
        : `Discard the changes to “${files[0]!.path}”?`
      : `Discard the changes to ${n} files${untracked ? ` (${untracked} new ${untracked === 1 ? "file is" : "files are"} deleted)` : ""}?`;
  if (!window.confirm(`${what} This cannot be undone.`)) return;
  void run(
    () =>
      gitApi.discard(
        props.repo.id,
        files.map((f) => f.path),
      ),
    "Couldn’t discard",
  );
}
function hunk(index: number, action: "stage" | "unstage" | "discard") {
  const d = diff.value;
  if (!d) return;
  if (
    action === "discard" &&
    !window.confirm("Discard this hunk? This cannot be undone.")
  )
    return;
  void run(
    () => gitApi.hunk(props.repo.id, d.path, index, d.digest, action),
    action === "stage"
      ? "Couldn’t stage the hunk"
      : action === "unstage"
        ? "Couldn’t unstage the hunk"
        : "Couldn’t discard the hunk",
  );
}
const hunkActions = computed<("stage" | "unstage" | "discard")[]>(() => {
  if (!props.writeEnabled || !selected.value) return [];
  switch (selected.value.section) {
    case "staged":
      return ["unstage"];
    case "unstaged":
      return ["discard", "stage"];
    default:
      return [];
  }
});

// ---- commit ----
const draftKey = computed(() => `dockduck.git.draft.${props.repo.id}`);
const subject = useStorage(
  computed(() => `${draftKey.value}.subject`).value,
  "",
);
const body = useStorage(computed(() => `${draftKey.value}.body`).value, "");
const amend = ref(false);
const identity = ref<GitIdentity | null>(null);
const session = ref<TerminalInfo | null>(null);
const sessionState = ref<"idle" | "running" | "ok" | "failed">("idle");
const exitCode = ref<number | null>(null);

watch(
  () => props.repo.id,
  async (id) => {
    identity.value = null;
    try {
      identity.value = await gitApi.identity(id);
    } catch {
      /* shown as unknown */
    }
  },
  { immediate: true },
);

const staged = computed(() => props.changes.staged.length);
const conflicts = computed(() => props.changes.conflicts.length);
const subjectLen = computed(() => subject.value.length);
const message = computed(() =>
  [subject.value.trim(), body.value.trim()].filter(Boolean).join("\n\n"),
);
const canCommit = computed(
  () =>
    props.writeEnabled &&
    !busy.value &&
    sessionState.value !== "running" &&
    !conflicts.value &&
    (amend.value || (staged.value > 0 && subject.value.trim().length > 0)),
);
const commitLabel = computed(() =>
  amend.value
    ? "Amend last commit"
    : staged.value
      ? `Commit ${staged.value} ${staged.value === 1 ? "file" : "files"}`
      : "Commit",
);
const commitBlocked = computed(() => {
  if (!props.writeEnabled) return lockTip;
  if (conflicts.value) return "Resolve the conflicts first";
  if (!amend.value && !staged.value) return "Stage something first";
  if (!amend.value && !subject.value.trim()) return "Write a subject";
  return "";
});

async function commit() {
  if (!canCommit.value) return;
  busy.value = true;
  try {
    const s = await gitApi.commit(props.repo.id, message.value, amend.value, {
      cols: 90,
      rows: 12,
    });
    session.value = s;
    sessionState.value = "running";
    exitCode.value = null;
  } catch (e) {
    toast.error("Couldn’t start the commit", { description: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}
function onState(state: string, code: number | null) {
  if (state !== "exited") return;
  exitCode.value = code;
  sessionState.value = code === 0 ? "ok" : "failed";
  if (code === 0) {
    subject.value = "";
    body.value = "";
    amend.value = false;
    toast.success("Committed");
  }
  emit("reload");
}
function closeSession() {
  const s = session.value;
  session.value = null;
  sessionState.value = "idle";
  if (s) void terminals.close(s.id).catch(() => undefined);
}
onKeyStroke(
  "Enter",
  (e) => {
    if ((e.ctrlKey || e.metaKey) && canCommit.value) {
      e.preventDefault();
      void commit();
    }
  },
  { target: document },
);

defineExpose({
  select: (section: Section, path: string) =>
    (selected.value = { section, path }),
});

/** a file that is also staged has index lines that are not HEAD's: no blame there */
const canBlame = computed(() => {
  const s = selected.value;
  if (!s) return false;
  if (s.section === "staged") return true;
  return (
    s.section === "unstaged" &&
    !props.changes.staged.some((f) => f.path === s.path)
  );
});

/**
 * Only the committed side can be blamed: the "before" lines of a staged diff are
 * HEAD's; of an unstaged diff the index's, which for unchanged lines is HEAD's too.
 * A new line has no history yet.
 */
function blameLine(side: "old" | "new", n: number) {
  const s = selected.value;
  if (!s) return;
  if (side === "new") {
    toast.info("This line is not committed yet", {
      description:
        "Blame shows committed lines; pick a line on the left (before) side.",
    });
    return;
  }
  emit("blame", s.path, "HEAD", n);
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-wrap items-stretch">
    <!-- left: files and the commit box -->
    <div
      class="flex max-w-full min-w-[300px] flex-[1_1_330px] flex-col border-r border-line"
    >
      <div class="min-h-[200px] flex-1 overflow-auto pt-1 pb-2">
        <p v-if="!sections.length" class="px-4 py-10 text-center text-muted">
          Working tree clean.
        </p>
        <div v-for="s in sections" :key="s.id">
          <div
            class="flex items-center gap-2 px-3 pt-2.5 pb-1 text-[11.5px] font-semibold"
            :class="s.id === 'conflicts' ? 'text-err-fg' : 'text-muted'"
          >
            {{ s.title }} ({{ s.files.length }})
            <button
              v-if="s.id === 'staged'"
              type="button"
              class="ml-auto h-5 rounded px-1.5 text-[11px] font-medium text-muted hover:bg-hover hover:text-fg disabled:opacity-50"
              :disabled="!writeEnabled || busy"
              :title="writeEnabled ? 'Unstage everything' : lockTip"
              @click="unstage([], true)"
            >
              Unstage all
            </button>
            <template v-else-if="s.id !== 'conflicts'">
              <button
                type="button"
                class="ml-auto h-5 rounded px-1.5 text-[11px] font-medium text-muted hover:bg-hover hover:text-err-fg disabled:opacity-50"
                :disabled="!writeEnabled || busy"
                :title="
                  writeEnabled ? `Discard every file listed here` : lockTip
                "
                @click="discard([...s.files])"
              >
                Discard all
              </button>
              <button
                type="button"
                class="h-5 rounded px-1.5 text-[11px] font-medium text-muted hover:bg-hover hover:text-fg disabled:opacity-50"
                :disabled="!writeEnabled || busy"
                :title="writeEnabled ? 'Stage every file listed here' : lockTip"
                @click="stage(s.files.map((f) => f.path))"
              >
                Stage all
              </button>
            </template>
          </div>
          <div
            v-for="f in s.files"
            :key="s.id + f.path"
            class="group/file flex min-h-7 items-center gap-2 pr-2 pl-3"
            :class="
              selected?.section === s.id && selected.path === f.path
                ? 'bg-raised shadow-[inset_2px_0_0_var(--color-accent)]'
                : 'hover:bg-hover/60'
            "
          >
            <span
              :title="STATUS[f.status][0]"
              class="grid size-[18px] shrink-0 place-items-center rounded font-mono text-[10.5px] font-semibold"
              :class="STATUS[f.status][1]"
              >{{ f.status }}</span
            >
            <button
              type="button"
              class="flex min-w-0 flex-1 items-baseline gap-1.5 py-1 text-left"
              :aria-current="
                selected?.section === s.id && selected.path === f.path
                  ? 'true'
                  : undefined
              "
              @click="selected = { section: s.id, path: f.path }"
            >
              <span
                class="text-[12.5px] font-semibold whitespace-nowrap"
                :class="f.status === 'D' ? 'line-through' : ''"
                >{{ splitPath(f.path).name }}</span
              >
              <span class="truncate font-mono text-[11px] text-dim">{{
                f.orig ? `← ${f.orig}` : splitPath(f.path).dir
              }}</span>
            </button>
            <span
              v-if="writeEnabled"
              class="flex gap-px opacity-0 group-focus-within/file:opacity-100 group-hover/file:opacity-100"
            >
              <button
                v-if="s.id === 'unstaged' || s.id === 'untracked'"
                type="button"
                :aria-label="`Discard changes to ${f.path}`"
                title="Discard changes"
                :disabled="busy"
                class="grid size-[22px] place-items-center rounded text-muted hover:bg-err/15 hover:text-err-fg"
                @click="discard([f])"
              >
                <IconUndo class="size-3.5" />
              </button>
              <button
                type="button"
                :aria-label="`${s.id === 'staged' ? 'Unstage' : 'Stage'} ${f.path}`"
                :title="
                  s.id === 'staged'
                    ? 'Unstage'
                    : s.id === 'conflicts'
                      ? 'Mark as resolved (stage)'
                      : 'Stage'
                "
                :disabled="busy"
                class="grid size-[22px] place-items-center rounded font-mono text-[14px] leading-none text-muted hover:bg-hover hover:text-fg"
                @click="s.id === 'staged' ? unstage([f.path]) : stage([f.path])"
              >
                {{ s.id === "staged" ? "−" : "+" }}
              </button>
            </span>
          </div>
        </div>
      </div>

      <!-- commit box -->
      <div
        class="flex flex-col gap-2 border-t border-line bg-sidebar px-3 pt-2.5 pb-3"
      >
        <p
          v-if="!writeEnabled"
          class="flex items-center gap-1.5 text-[11.5px] text-muted"
        >
          <IconSecret class="size-3" /> Reading only.
          <RouterLink
            to="/settings#git"
            class="text-accent-text hover:underline"
            >Turn on changes</RouterLink
          >
          to stage and commit.
        </p>
        <label class="flex flex-col gap-1">
          <span class="flex justify-between text-[11px] text-muted"
            ><span>Subject</span
            ><span
              class="font-mono"
              :class="subjectLen > 72 ? 'text-warn-fg' : ''"
              >{{ subjectLen }}/72</span
            ></span
          >
          <input
            v-model="subject"
            aria-label="Commit subject"
            :disabled="!writeEnabled"
            :placeholder="
              amend ? 'Keep the last message' : 'What does this change do?'
            "
            class="h-[30px] rounded-md border bg-app px-2.5 text-[12.5px] focus:border-accent disabled:opacity-60"
            :class="subjectLen > 72 ? 'border-warn/60' : 'border-line-strong'"
          />
        </label>
        <textarea
          v-model="body"
          aria-label="Commit description"
          rows="2"
          :disabled="!writeEnabled"
          placeholder="Description (optional)"
          class="resize-y rounded-md border border-line-strong bg-app px-2.5 py-1.5 text-[12px] leading-[1.45] focus:border-accent disabled:opacity-60"
        />
        <label class="flex items-center gap-2 text-[12px] text-fg/80">
          <input
            v-model="amend"
            type="checkbox"
            :disabled="!writeEnabled"
            class="accent-[var(--color-accent)]"
          />
          Amend last commit
        </label>

        <div
          v-if="session"
          :role="sessionState === 'failed' ? 'alert' : 'status'"
          class="overflow-hidden rounded-[7px] border"
          :class="
            sessionState === 'failed'
              ? 'border-err/50'
              : sessionState === 'ok'
                ? 'border-ok/40'
                : 'border-line-strong'
          "
        >
          <div
            class="flex items-center gap-2 border-b px-2.5 py-1 text-[11.5px]"
            :class="
              sessionState === 'failed'
                ? 'border-err/30 bg-err/10 font-semibold text-err-fg'
                : 'border-line bg-term text-term-fg'
            "
          >
            <Spinner v-if="sessionState === 'running'" class="size-3" />
            <IconCheck
              v-else-if="sessionState === 'ok'"
              class="size-3.5 text-ok"
            />
            <IconError v-else class="size-3.5" />
            {{
              sessionState === "running"
                ? "Committing… hooks run here"
                : sessionState === "ok"
                  ? "Committed"
                  : `Commit was not made (exit ${exitCode})`
            }}
            <button
              v-if="sessionState === 'ok' || sessionState === 'failed'"
              type="button"
              aria-label="Close the commit output"
              class="ml-auto grid size-5 place-items-center rounded text-current/70 hover:bg-hover"
              @click="closeSession"
            >
              <IconClose class="size-3" />
            </button>
          </div>
          <div class="flex h-[120px] flex-col bg-term">
            <TerminalView
              :id="session.id"
              :active="true"
              :font-size="11"
              bare
              @state="onState"
            />
          </div>
        </div>

        <div class="flex gap-1.5">
          <button
            type="button"
            :disabled="!canCommit"
            :title="commitBlocked || 'Ctrl+Enter'"
            class="h-8 flex-1 rounded-md bg-accent text-[12.5px] font-semibold text-accent-fg disabled:cursor-not-allowed disabled:bg-raised disabled:text-dim"
            @click="commit"
          >
            {{ commitLabel }}
          </button>
        </div>
        <span class="text-[11px] text-muted">
          <template v-if="identity?.name"
            >Commits as {{ identity.name
            }}<span v-if="identity.email">
              &lt;{{ identity.email }}&gt;</span
            ></template
          >
          <template v-else-if="identity"
            >git does not know who you are: set user.name and
            user.email</template
          >
          · Ctrl+Enter
        </span>
      </div>
    </div>

    <!-- right: the diff -->
    <div class="flex max-w-full min-w-0 flex-[999_1_520px] flex-col">
      <p
        v-if="diffError"
        class="m-4 rounded-md border border-danger-line bg-danger-bg p-3 text-[12.5px] text-err-fg"
      >
        {{ diffError }}
      </p>
      <div
        v-if="selected?.section === 'conflicts'"
        role="alert"
        class="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-err/30 bg-err/10 px-3 py-2 text-[12.5px]"
      >
        <span class="font-semibold text-err-fg"
          >Merge conflict in
          <span class="font-mono">{{ selected.path }}</span></span
        >
        <span class="text-fg/70"
          >Resolve it in your editor or a terminal, then mark it resolved (stage
          it).</span
        >
        <button
          type="button"
          :disabled="!writeEnabled || busy"
          :title="writeEnabled ? '' : lockTip"
          class="ml-auto h-[26px] rounded-md bg-accent px-2.5 text-[12px] font-semibold text-accent-fg disabled:bg-raised disabled:text-dim"
          @click="stage([selected.path])"
        >
          Mark as resolved
        </button>
      </div>
      <DiffView
        v-if="diff"
        :diff="diff"
        :actions="hunkActions"
        :busy="busy || loadingDiff"
        :blameable="canBlame"
        @hunk="hunk"
        @line="blameLine"
      />
      <div
        v-else-if="loadingDiff"
        class="flex items-center gap-2 p-6 text-muted"
      >
        <Spinner class="size-4" /> Loading…
      </div>
      <p v-else-if="!sections.length" class="p-10 text-center text-muted">
        Nothing to show.
      </p>
    </div>
  </div>
</template>
