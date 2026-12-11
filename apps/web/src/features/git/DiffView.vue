<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue";

import type { Language } from "@codemirror/language";
import { useStorage } from "@vueuse/core";

import type { GitDiff } from "@/api/types";
import {
  type DiffLine,
  type Hunk,
  folds,
  parseDiff,
  splitPath,
  splitRows,
  wordDiff,
} from "@/utils/diff";
import { hunkTokens, languageFor, mergeMarks } from "@/utils/syntax";

/**
 * One file's diff, side-by-side or unified, with word-level marks and folded runs
 * of unchanged lines. Hunk buttons are shown only when the parent offers them.
 */
const props = defineProps<{
  diff: GitDiff;
  /** which hunk actions to offer; empty = read-only */
  actions?: ("stage" | "unstage" | "discard")[];
  busy?: boolean;
  /** narrow panels (commit detail): always unified, no file header */
  compact?: boolean;
  /** line numbers are buttons: "who changed this line" (blame) */
  blameable?: boolean;
}>();
const emit = defineEmits<{
  hunk: [index: number, action: "stage" | "unstage" | "discard"];
  /** a line number was clicked: the old side (before) or the new side (after) */
  line: [side: "old" | "new", n: number];
}>();

const stored = useStorage<"split" | "unified">(
  "dockduck.git.diffLayout",
  "split",
);
const layout = computed({
  get: () => (props.compact ? "unified" : stored.value),
  set: (v: "split" | "unified") => (stored.value = v),
});
const parsed = computed(() => parseDiff(props.diff.patch));
const name = computed(() => splitPath(props.diff.path));
const opened = ref(new Set<string>());

/** words that changed between a removed line and the added line next to it */
function pairs(h: Hunk): Map<DiffLine, ReturnType<typeof wordDiff>["old"]> {
  const m = new Map<DiffLine, ReturnType<typeof wordDiff>["old"]>();
  for (const r of splitRows(h)) {
    if (r.left?.kind === "del" && r.right?.kind === "add") {
      const w = wordDiff(r.left.text, r.right.text);
      m.set(r.left, w.old);
      m.set(r.right, w.new);
    }
  }
  return m;
}
const marks = computed(() => parsed.value.hunks.map(pairs));

/** rows to draw for a hunk, with folded runs replaced by one "⋯ N unchanged lines" row */
type Row<T> =
  { kind: "line"; item: T } | { kind: "fold"; key: string; n: number };
function withFolds<T>(
  hi: number,
  items: T[],
  indexOf: (t: T) => number,
): Row<T>[] {
  const h = parsed.value.hunks[hi]!;
  const fs = folds(h).filter((f) => !opened.value.has(`${hi}:${f.from}`));
  const out: Row<T>[] = [];
  for (const it of items) {
    const i = indexOf(it);
    const f = fs.find((x) => i >= x.from && i <= x.to);
    if (!f) out.push({ kind: "line", item: it });
    else if (i === f.from)
      out.push({ kind: "fold", key: `${hi}:${f.from}`, n: f.to - f.from + 1 });
  }
  return out;
}
function unfold(key: string) {
  opened.value = new Set([...opened.value, key]);
}

const LABEL = {
  stage: "Stage hunk",
  unstage: "Unstage hunk",
  discard: "Discard hunk",
} as const;
const lineBg = (l?: DiffLine) =>
  !l
    ? "bg-raised/40"
    : l.kind === "add"
      ? "bg-ok/10"
      : l.kind === "del"
        ? "bg-err/10"
        : "";
const markBg = (l: DiffLine) => (l.kind === "add" ? "bg-ok/30" : "bg-err/30");

// ---- syntax colours (loaded per file type; plain text until the parser is in) ----
const lang = shallowRef<Language | null>(null);
watch(
  () => props.diff.path,
  async (path) => {
    lang.value = null;
    const l = await languageFor(path);
    if (path === props.diff.path) lang.value = l;
  },
  { immediate: true },
);
const tokens = computed(() => {
  const l = lang.value;
  if (!l || props.diff.binary) return [];
  return parsed.value.hunks.map((h) => hunkTokens(h, l));
});
type Piece = { text: string; cls: string; mark: boolean };
/** what to draw for one line: syntax tokens with the changed words marked */
function pieces(hi: number, l: DiffLine): Piece[] {
  const toks = tokens.value[hi]?.get(l) ?? [{ text: l.text, cls: "" }];
  return mergeMarks(toks, marks.value[hi]?.get(l));
}
const pieceClass = (p: Piece, l: DiffLine) => [
  p.cls,
  p.mark ? `${markBg(l)} rounded-[2px]` : "",
];
</script>

<template>
  <section aria-label="Diff" class="flex min-h-0 flex-1 flex-col bg-app">
    <div
      v-if="!compact"
      class="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-line px-3 py-2"
    >
      <span class="min-w-0 truncate font-mono text-[12px] text-muted"
        >{{ name.dir
        }}<span class="font-medium text-fg">{{ name.name }}</span></span
      >
      <span class="font-mono text-[11.5px]">
        <span class="text-ok-fg">+{{ parsed.added }}</span>
        <span class="ml-1 text-err-fg">−{{ parsed.removed }}</span>
      </span>
      <span v-if="parsed.note" class="text-[11.5px] text-muted">{{
        parsed.note
      }}</span>
      <div
        role="radiogroup"
        aria-label="Diff layout"
        class="ml-auto flex rounded-[7px] border border-line-strong p-0.5"
      >
        <button
          v-for="o in [
            { id: 'split', label: 'Side-by-side' },
            { id: 'unified', label: 'Unified' },
          ] as const"
          :key="o.id"
          type="button"
          role="radio"
          :aria-checked="layout === o.id"
          class="h-[22px] rounded-[5px] px-2.5 text-[11.5px]"
          :class="
            layout === o.id ? 'bg-raised text-fg' : 'text-muted hover:text-fg'
          "
          @click="layout = o.id"
        >
          {{ o.label }}
        </button>
      </div>
    </div>

    <div
      class="min-h-0 flex-1 overflow-auto font-mono text-[12px] leading-[19px]"
    >
      <p v-if="diff.binary" class="p-6 text-center font-sans text-muted">
        Binary file: no text diff.
      </p>
      <p
        v-else-if="!parsed.hunks.length"
        class="p-6 text-center font-sans text-muted"
      >
        {{
          parsed.note ? `No content change (${parsed.note}).` : "No changes."
        }}
      </p>
      <p
        v-if="diff.truncated"
        class="border-b border-line bg-warn/10 px-3 py-1.5 font-sans text-[12px] text-warn-fg"
      >
        This diff is too large and was cut. Hunk actions are off for it.
      </p>

      <div
        v-for="(h, hi) in parsed.hunks"
        :key="h.header"
        class="border-b border-line/70"
      >
        <div
          class="sticky top-0 z-[1] flex items-center gap-3 border-b border-line/60 bg-info/10 px-3 py-0.5"
        >
          <span class="min-w-0 truncate text-[11.5px] text-info-fg"
            >@@ -{{ h.oldStart }},{{ h.oldLines }} +{{ h.newStart }},{{
              h.newLines
            }}
            @@ <span class="text-muted">{{ h.section }}</span></span
          >
          <span
            v-if="actions?.length && !diff.truncated"
            class="ml-auto flex shrink-0 gap-1 font-sans"
          >
            <button
              v-for="a in actions"
              :key="a"
              type="button"
              :disabled="busy"
              class="h-[22px] rounded-[5px] border px-2 text-[11.5px] disabled:opacity-50"
              :class="
                a === 'discard'
                  ? 'border-line-strong text-muted hover:border-err/50 hover:text-err-fg'
                  : 'border-line-strong text-fg hover:bg-hover'
              "
              @click="emit('hunk', hi, a)"
            >
              {{ LABEL[a] }}
            </button>
          </span>
        </div>

        <!-- side by side -->
        <table
          v-if="layout === 'split'"
          class="w-full table-fixed border-collapse"
        >
          <colgroup>
            <col class="w-12" />
            <col />
            <col class="w-12" />
            <col />
          </colgroup>
          <tbody>
            <template
              v-for="(r, ri) in withFolds(hi, splitRows(h), (x) =>
                h.lines.indexOf(x.left ?? x.right!),
              )"
              :key="ri"
            >
              <tr v-if="r.kind === 'fold'">
                <td
                  colspan="4"
                  class="bg-raised/50 py-0.5 text-center font-sans text-[11.5px] text-muted"
                >
                  <button
                    type="button"
                    class="hover:text-fg"
                    @click="unfold(r.key)"
                  >
                    ⋯ {{ r.n }} unchanged lines
                  </button>
                </td>
              </tr>
              <tr v-else>
                <td
                  class="select-none border-r border-line/50 pr-2 text-right align-top text-dim"
                  :class="lineBg(r.item.left)"
                >
                  <button
                    v-if="blameable && r.item.left?.old"
                    type="button"
                    class="hover:text-accent-text hover:underline"
                    :title="`Who changed line ${r.item.left.old} (before)`"
                    @click="emit('line', 'old', r.item.left.old)"
                  >
                    {{ r.item.left.old }}
                  </button>
                  <template v-else>{{ r.item.left?.old ?? "" }}</template>
                </td>
                <td
                  class="pl-2 align-top break-all whitespace-pre-wrap"
                  :class="lineBg(r.item.left)"
                >
                  <template v-if="r.item.left"
                    ><span
                      v-for="(p, pi) in pieces(hi, r.item.left)"
                      :key="pi"
                      :class="pieceClass(p, r.item.left)"
                      >{{ p.text }}</span
                    ></template
                  >
                </td>
                <td
                  class="select-none border-x border-line/50 pr-2 text-right align-top text-dim"
                  :class="lineBg(r.item.right)"
                >
                  <button
                    v-if="blameable && r.item.right?.new"
                    type="button"
                    class="hover:text-accent-text hover:underline"
                    :title="`Who changed line ${r.item.right.new}`"
                    @click="emit('line', 'new', r.item.right.new)"
                  >
                    {{ r.item.right.new }}
                  </button>
                  <template v-else>{{ r.item.right?.new ?? "" }}</template>
                </td>
                <td
                  class="pl-2 align-top break-all whitespace-pre-wrap"
                  :class="lineBg(r.item.right)"
                >
                  <template v-if="r.item.right"
                    ><span
                      v-for="(p, pi) in pieces(hi, r.item.right)"
                      :key="pi"
                      :class="pieceClass(p, r.item.right)"
                      >{{ p.text }}</span
                    ></template
                  >
                </td>
              </tr>
            </template>
          </tbody>
        </table>

        <!-- unified -->
        <table v-else class="w-full table-fixed border-collapse">
          <colgroup>
            <col class="w-12" />
            <col class="w-12" />
            <col class="w-5" />
            <col />
          </colgroup>
          <tbody>
            <template
              v-for="(r, ri) in withFolds(hi, h.lines, (x) =>
                h.lines.indexOf(x),
              )"
              :key="ri"
            >
              <tr v-if="r.kind === 'fold'">
                <td
                  colspan="4"
                  class="bg-raised/50 py-0.5 text-center font-sans text-[11.5px] text-muted"
                >
                  <button
                    type="button"
                    class="hover:text-fg"
                    @click="unfold(r.key)"
                  >
                    ⋯ {{ r.n }} unchanged lines
                  </button>
                </td>
              </tr>
              <tr v-else :class="lineBg(r.item)">
                <td class="select-none pr-2 text-right align-top text-dim">
                  <button
                    v-if="blameable && r.item.old"
                    type="button"
                    class="hover:text-accent-text hover:underline"
                    :title="`Who changed line ${r.item.old} (before)`"
                    @click="emit('line', 'old', r.item.old)"
                  >
                    {{ r.item.old }}
                  </button>
                  <template v-else>{{ r.item.old ?? "" }}</template>
                </td>
                <td
                  class="select-none border-r border-line/50 pr-2 text-right align-top text-dim"
                >
                  <button
                    v-if="blameable && r.item.new"
                    type="button"
                    class="hover:text-accent-text hover:underline"
                    :title="`Who changed line ${r.item.new}`"
                    @click="emit('line', 'new', r.item.new)"
                  >
                    {{ r.item.new }}
                  </button>
                  <template v-else>{{ r.item.new ?? "" }}</template>
                </td>
                <td
                  class="select-none text-center align-top"
                  :class="
                    r.item.kind === 'add'
                      ? 'text-ok-fg'
                      : r.item.kind === 'del'
                        ? 'text-err-fg'
                        : 'text-dim'
                  "
                >
                  {{
                    r.item.kind === "add"
                      ? "+"
                      : r.item.kind === "del"
                        ? "−"
                        : ""
                  }}
                </td>
                <td class="pr-2 align-top break-all whitespace-pre-wrap">
                  <span
                    v-for="(p, pi) in pieces(hi, r.item)"
                    :key="pi"
                    :class="pieceClass(p, r.item)"
                    >{{ p.text }}</span><span
                    v-if="r.item.noNewline"
                    class="ml-2 font-sans text-[10.5px] text-dim"
                    >no newline at end</span
                  >
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>
