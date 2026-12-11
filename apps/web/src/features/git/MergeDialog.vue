<script setup lang="ts">
import { computed, ref, watch } from "vue";

import Alert from "@/components/ui/Alert.vue";
import Btn from "@/components/ui/Btn.vue";
import Dialog from "@/components/ui/Dialog.vue";
import Spinner from "@/components/ui/Spinner.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitMergeMode, GitMergePreview, GitRepo } from "@/api/types";
import { useGitOpsStore } from "@/stores/gitOps";

/**
 * Merge a branch (or any revision) into the current branch, choosing how: git's
 * default, fast-forward only, always a merge commit, or squash. Before anything
 * runs it shows what would happen (already merged / fast-forward / merge commit and
 * the files that would conflict), read from the object store without touching the
 * work tree. The merge itself runs as a live session, hooks and conflicts included.
 */
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ repo: GitRepo; from: string }>();

const ops = useGitOpsStore();
const preview = ref<GitMergePreview | null>(null);
const loading = ref(false);
const error = ref("");
const mode = ref<GitMergeMode>("");
const message = ref("");

watch(open, async (v) => {
  if (!v) return;
  mode.value = "";
  message.value = "";
  preview.value = null;
  error.value = "";
  loading.value = true;
  try {
    preview.value = await gitApi.mergePreview(props.repo.id, props.from);
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    loading.value = false;
  }
});

const into = computed(() => props.repo.branch || "HEAD");
const label = (r: string) => (/^[0-9a-f]{40}$/.test(r) ? r.slice(0, 7) : r);

const MODES: {
  value: GitMergeMode;
  title: string;
  flag: string;
  hint: string;
}[] = [
  {
    value: "",
    title: "Default",
    flag: "",
    hint: "Fast-forward when it can, otherwise a merge commit.",
  },
  {
    value: "no-ff",
    title: "Always a merge commit",
    flag: "--no-ff",
    hint: "Keeps the branch visible in the history, even when a fast-forward is possible.",
  },
  {
    value: "ff-only",
    title: "Fast-forward only",
    flag: "--ff-only",
    hint: "Moves the branch ahead; refuses if the two have diverged.",
  },
  {
    value: "squash",
    title: "Squash",
    flag: "--squash",
    hint: "All the changes staged as one, no commit made: you write the commit.",
  },
];
/** a mode that cannot work with what the preview found */
function blocked(m: GitMergeMode): string {
  const p = preview.value;
  if (!p) return "";
  if (m === "ff-only" && !p.fast_forward && !p.up_to_date)
    return "the branches have diverged";
  return "";
}
const takesMessage = computed(
  () => mode.value === "" || mode.value === "no-ff",
);
const command = computed(() => {
  const parts = ["git merge"];
  if (mode.value) parts.push(`--${mode.value}`);
  if (takesMessage.value && message.value.trim()) parts.push("-m …");
  parts.push(label(props.from));
  return parts.join(" ");
});
const canRun = computed(
  () => !loading.value && !preview.value?.up_to_date && !blocked(mode.value),
);

function run() {
  if (!canRun.value) return;
  void ops.start(props.repo.id, "merge", {
    rev: props.from,
    mode: mode.value,
    ...(takesMessage.value && message.value.trim()
      ? { message: message.value.trim() }
      : {}),
  });
  open.value = false;
}
</script>

<template>
  <Dialog
    v-model:open="open"
    :title="`Merge ${label(from)} into ${into}`"
    width="520px"
  >
    <div v-if="loading" class="flex items-center gap-2 text-muted">
      <Spinner class="size-4" /> Checking what the merge would do…
    </div>
    <div v-else class="flex flex-col gap-3.5">
      <Alert v-if="error" tone="warn">{{ error }}</Alert>
      <template v-if="preview">
        <Alert v-if="preview.up_to_date" tone="info"
          >{{ into }} already has everything of {{ label(from) }}: nothing to
          merge.</Alert
        >
        <p v-else class="text-[13px]">
          <b>{{ preview.commits }}</b>
          {{ preview.commits === 1 ? "commit" : "commits" }} of
          <b class="font-mono">{{ label(from) }}</b>
          {{ preview.commits === 1 ? "is" : "are" }} not in
          <b class="font-mono">{{ into }}</b>.
          <template v-if="preview.fast_forward">
            {{ into }} has nothing of its own, so it can simply move ahead
            (fast-forward).</template
          >
          <template v-else>
            The two have diverged: a merge makes a new commit.</template
          >
        </p>
        <Alert
          v-if="!preview.up_to_date && preview.conflicts.length"
          tone="warn"
        >
          {{ preview.conflicts.length }}
          {{
            preview.conflicts.length === 1
              ? "file conflicts"
              : "files conflict"
          }}; the merge will stop for you to resolve
          {{ preview.conflicts.length === 1 ? "it" : "them" }}:
          <span
            class="mt-1 block max-h-24 overflow-auto font-mono text-[11.5px]"
            ><span v-for="f in preview.conflicts" :key="f" class="block">{{
              f
            }}</span></span
          >
        </Alert>
        <p
          v-else-if="
            !preview.up_to_date && !preview.fast_forward && preview.checked
          "
          class="text-[12px] text-ok-fg"
        >
          No conflicts expected.
        </p>
      </template>

      <fieldset
        v-if="!preview?.up_to_date"
        class="flex flex-col gap-1.5"
        role="radiogroup"
        aria-label="How to merge"
      >
        <legend class="mb-1 text-[12px] font-semibold text-muted">
          How to merge
        </legend>
        <label
          v-for="m in MODES"
          :key="m.value"
          class="flex cursor-pointer items-start gap-2.5 rounded-md border px-2.5 py-2"
          :class="[
            mode === m.value
              ? 'border-accent bg-accent/10'
              : 'border-line hover:bg-hover/60',
            blocked(m.value) && 'cursor-not-allowed opacity-50',
          ]"
        >
          <input
            v-model="mode"
            type="radio"
            name="dd-merge-mode"
            :value="m.value"
            :disabled="!!blocked(m.value)"
            :data-autofocus="m.value === '' ? '' : undefined"
            class="mt-0.5 accent-[var(--dd-accent)]"
          />
          <span class="flex flex-col">
            <span class="flex items-baseline gap-2 text-[13px] font-medium"
              >{{ m.title }}
              <code
                v-if="m.flag"
                class="font-mono text-[11px] font-normal whitespace-nowrap text-dim"
                >{{ m.flag }}</code
              ></span
            >
            <span class="text-[12px] text-muted">{{
              blocked(m.value) ? `Not possible: ${blocked(m.value)}.` : m.hint
            }}</span>
          </span>
        </label>
      </fieldset>

      <label
        v-if="takesMessage && !preview?.up_to_date"
        class="flex flex-col gap-1"
      >
        <span class="text-[12px] font-semibold text-muted"
          >Merge commit message
          <span class="font-normal">(optional)</span></span
        >
        <input
          v-model="message"
          :placeholder="`Merge branch '${label(from)}'`"
          maxlength="2000"
          class="h-8 rounded-md border border-line-strong bg-app px-2.5 text-[13px]"
          @keydown.enter="run"
        />
      </label>
      <code
        v-if="!preview?.up_to_date"
        class="rounded-md bg-sidebar px-2.5 py-1.5 font-mono text-[11.5px] text-muted"
        >{{ command }}</code
      >
    </div>
    <template #footer>
      <Btn variant="ghost" @click="open = false">Cancel</Btn>
      <Btn variant="primary" :disabled="!canRun" @click="run">Merge</Btn>
    </template>
  </Dialog>
</template>
