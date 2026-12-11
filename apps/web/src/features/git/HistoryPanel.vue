<script setup lang="ts">
import { type Ref, computed, nextTick, ref, shallowRef, watch } from "vue";

import {
  onKeyStroke,
  refDebounced,
  useScroll,
  useStorage,
  useVirtualList,
} from "@vueuse/core";
import { toast } from "vue-sonner";

import {
  IconBranch,
  IconCompare,
  IconLocate,
  IconSearch,
  IconTag,
} from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type {
  GitBranch,
  GitLogCommit,
  GitRef,
  GitRepo,
  GitRepoDetail,
  GitTag,
} from "@/api/types";
import { avatarHue, initials, refChips, shortAgo } from "@/utils/git";
import {
  addCommits,
  edgePath,
  edgesIn,
  newGraph,
  openEdges,
} from "@/utils/graph";

import CommitDetail from "./CommitDetail.vue";
import ComparePanel from "./ComparePanel.vue";

const props = defineProps<{
  repo: GitRepo;
  branches: GitBranch[];
  tags?: GitTag[];
  writeEnabled?: boolean;
  /** a commit to select once it is loaded (from blame, a tag, a link) */
  focus?: string;
  /** open the compare bar with these sides (from the Branches or Tags tab) */
  cmpFrom?: string;
  cmpTo?: string;
}>();
const emit = defineEmits<{
  updated: [d: GitRepoDetail];
  blame: [path: string, rev: string, line: number];
}>();

const ROW = 30;
const LANE = 14;
const PAGE = 300;

// ---- filters ----
type Scope = "all" | "current" | "pick";
const scope = useStorage<Scope>("dockduck.git.historyScope", "all");
const picked = ref("");
const remotes = useStorage("dockduck.git.historyRemotes", true);
const rev = computed(() =>
  scope.value === "current"
    ? props.repo.detached
      ? "HEAD"
      : props.repo.branch || "HEAD"
    : scope.value === "pick"
      ? picked.value
      : "",
);
const local = computed(() => props.branches.filter((b) => !b.remote));

// ---- history (pages) ----
const selected = ref<string | null>(null);
const commits = shallowRef<GitLogCommit[]>([]);
let graph = newGraph();
const more = ref(false);
const loading = ref(false);
const error = ref("");
let generation = 0;

async function loadPage(reset: boolean) {
  if (loading.value && !reset) return;
  const gen = reset ? ++generation : generation;
  if (reset) {
    commits.value = [];
    graph = newGraph();
    more.value = false;
  }
  loading.value = true;
  try {
    const page = await gitApi.log(props.repo.id, {
      skip: commits.value.length,
      limit: PAGE,
      rev: rev.value || undefined,
      remotes: remotes.value,
    });
    if (gen !== generation) return;
    addCommits(graph, page.commits);
    commits.value = [...commits.value, ...page.commits];
    more.value = page.more;
    error.value = "";
  } catch (e) {
    if (gen === generation) error.value = errorMessage(e);
  } finally {
    if (gen === generation) loading.value = false;
  }
}
watch(
  [() => props.repo.id, rev, remotes],
  () => {
    selected.value = null;
    void loadPage(true);
  },
  { immediate: true },
);
// HEAD moved (a commit from the Changes tab, a checkout in a terminal): reload
watch(
  () => props.repo.head,
  (h, old) => {
    if (old && h !== old) void loadPage(true);
  },
);

const index = computed(() => new Map(commits.value.map((c, i) => [c.hash, i])));

// ---- virtual list ----
const { list, containerProps, wrapperProps, scrollTo } = useVirtualList(
  commits,
  { itemHeight: ROW, overscan: 20 },
);
const visible = computed(() => {
  const l = list.value;
  return l.length
    ? { first: l[0]!.index, last: l.at(-1)!.index }
    : { first: 0, last: 0 };
});
const scroller = containerProps.ref as Ref<HTMLElement | null>;
// near the end: the next page (checked on every scroll of the list)
const { arrivedState } = useScroll(containerProps.ref, {
  offset: { bottom: ROW * 60 },
});
// also when a page landed while the view is still at the end
watch(
  () => [arrivedState.bottom, loading.value] as const,
  ([near, busy]) => {
    if (near && !busy && more.value) void loadPage(false);
  },
);

// `graph` is a plain object (fast to grow); reading `commits` makes these re-run
// whenever a page lands
// the column fits the lanes on screen (not the widest point of the whole history),
// at most MAX_LANES: a rare very wide stretch is cut rather than squeezing every row
const MAX_LANES = 12;
const graphW = computed(() => {
  void commits.value;
  const { first, last } = visible.value;
  let w = 1;
  for (let i = first; i <= last; i++)
    w = Math.max(w, (graph.graph.nodes[i]?.lane ?? 0) + 1);
  for (const e of drawn.value) w = Math.max(w, e.lanes);
  return Math.min(w, MAX_LANES) * LANE + 8;
});
const drawn = computed(() => {
  void commits.value; // re-run when a page lands
  const { first, last } = visible.value;
  const lo = Math.max(0, first - 30);
  const hi = last + 30;
  return [
    ...edgesIn(graph.graph.edges, lo, hi),
    ...edgesIn(openEdges(graph), lo, hi),
  ].map((e, i) => ({
    key: `${e.fromRow}-${e.via}-${e.toRow}-${i}`,
    d: edgePath(e, ROW, LANE),
    color: e.color,
    lanes: Math.max(e.fromLane, e.via, e.toLane) + 1,
  }));
});
const dots = computed(() => {
  void commits.value;
  return list.value
    .map(({ index: i }) => ({ i, node: graph.graph.nodes[i]! }))
    .filter((x) => x.node);
});

// ---- selection ----
const now = new Date();

function select(hash: string, scroll = false) {
  selected.value = hash;
  const i = index.value.get(hash);
  if (scroll && i !== undefined) {
    const el = containerProps.ref.value;
    const top = i * ROW;
    if (
      el &&
      (top < el.scrollTop || top > el.scrollTop + el.clientHeight - ROW * 2)
    )
      scrollTo(Math.max(0, i - 5));
  }
}
async function jumpHead() {
  const head = commits.value.find((c) => c.refs.some((r) => r.kind === "head"));
  if (head) return select(head.hash, true);
  // HEAD is not in the loaded pages yet (or not in this filter)
  scope.value = "current";
  await nextTick();
}
function step(d: number) {
  const list =
    searchHits.value.length && query.value
      ? searchHits.value
      : commits.value.map((c) => c.hash);
  const cur = selected.value ? list.indexOf(selected.value) : -1;
  const next = list[Math.min(list.length - 1, Math.max(0, cur + d))];
  if (next) void reveal(next);
}
onKeyStroke(["ArrowDown", "j"], (e) => keyNav(e, 1));
onKeyStroke(["ArrowUp", "k"], (e) => keyNav(e, -1));
onKeyStroke("h", (e) => {
  if (typing(e)) return;
  e.preventDefault();
  void jumpHead();
});
function typing(e: KeyboardEvent) {
  const t = e.target as HTMLElement | null;
  return (
    !!t &&
    (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable)
  );
}
function keyNav(e: KeyboardEvent, d: number) {
  if (typing(e) || e.altKey || e.ctrlKey || e.metaKey) return;
  e.preventDefault();
  step(d);
}

// ---- search ----
const query = ref("");
const q = refDebounced(query, 250);
const searchHits = shallowRef<string[]>([]);
const searchTruncated = ref(false);
const searching = ref(false);
watch([q, () => props.repo.id, rev, remotes], async ([text]) => {
  if (!text.trim()) {
    searchHits.value = [];
    return;
  }
  searching.value = true;
  try {
    const r = await gitApi.search(props.repo.id, text.trim(), {
      rev: rev.value || undefined,
      remotes: remotes.value,
    });
    if (text !== q.value) return;
    searchHits.value = r.hashes;
    searchTruncated.value = r.truncated;
    if (r.hashes[0]) void reveal(r.hashes[0]);
  } catch (e) {
    searchHits.value = [];
    toast.error("Search failed", { description: errorMessage(e) });
  } finally {
    searching.value = false;
  }
});
const hitSet = computed(() => new Set(searchHits.value));
const hitPos = computed(() =>
  selected.value ? searchHits.value.indexOf(selected.value) : -1,
);

/** select a commit, loading pages until it is in the list (search hits can be old) */
async function reveal(hash: string) {
  let guard = 0;
  while (!index.value.has(hash) && more.value && guard++ < 40)
    await loadPage(false);
  select(hash, true);
}

// a commit asked for from outside (blame, a tag): select it once the list is in
watch(
  () => [props.focus, commits.value.length > 0] as const,
  ([h, ready]) => {
    if (h && ready && selected.value !== h) void reveal(h);
  },
  { immediate: true },
);

// ---- refs ----
function refClass(r: GitRef): string {
  switch (r.kind) {
    case "head":
      return "border-accent bg-accent text-accent-fg font-semibold";
    case "local":
      return "border-[var(--lane)] bg-[color-mix(in_srgb,var(--lane)_16%,transparent)] text-fg font-medium";
    case "remote":
      return "border-dashed border-line-strong text-muted";
    default:
      return "border-warn/50 bg-warn/10 text-warn-fg";
  }
}
/** "HEAD" and the branch it points at as one chip, like the design */
const refsOf = (c: GitLogCommit) =>
  refChips(c.refs, props.repo.detached ? "" : props.repo.branch);
const headLabel = computed(() =>
  props.repo.detached ? "HEAD" : `HEAD → ${props.repo.branch}`,
);

// ---- compare ----
const compareOpen = ref(false);
const compareFrom = ref("");
const compareTo = ref("HEAD");
function compareWithHead(hash: string) {
  compareFrom.value = hash;
  compareTo.value = "HEAD";
  compareOpen.value = true;
}
watch(
  () => [props.cmpFrom, props.cmpTo] as const,
  ([f, t]) => {
    if (!f) return;
    compareFrom.value = f;
    compareTo.value = t || "HEAD";
    compareOpen.value = true;
  },
  { immediate: true },
);
const refOptions = computed(() => [
  "HEAD",
  ...props.branches.map((b) => b.name),
  ...(props.tags ?? []).map((t) => t.name),
]);

/** a commit-menu command changed the branch; the graph reloads when HEAD moves */
function onChanged(d: GitRepoDetail) {
  emit("updated", d);
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <!-- toolbar -->
    <div
      class="flex flex-wrap items-center gap-x-2.5 gap-y-2 border-b border-line px-3 py-2"
    >
      <div
        role="radiogroup"
        aria-label="Branches shown"
        class="flex rounded-[7px] border border-line-strong p-0.5"
      >
        <button
          v-for="o in [
            { id: 'all', label: 'All branches' },
            { id: 'current', label: 'Current' },
            { id: 'pick', label: 'Branch…' },
          ] as const"
          :key="o.id"
          type="button"
          role="radio"
          :aria-checked="scope === o.id"
          class="h-[22px] rounded-[5px] px-2.5 text-[11.5px] whitespace-nowrap"
          :class="
            scope === o.id ? 'bg-raised text-fg' : 'text-muted hover:text-fg'
          "
          @click="
            scope = o.id;
            if (o.id === 'pick' && !picked) picked = local[0]?.name ?? '';
          "
        >
          {{ o.label }}
        </button>
      </div>
      <select
        v-if="scope === 'pick'"
        v-model="picked"
        aria-label="Branch"
        class="h-7 max-w-[220px] rounded-md border border-line-strong bg-app px-2 font-mono text-[12px]"
      >
        <optgroup label="Local">
          <option v-for="b in local" :key="b.name" :value="b.name">
            {{ b.name }}
          </option>
        </optgroup>
        <optgroup v-if="branches.some((b) => b.remote)" label="Remote">
          <option
            v-for="b in branches.filter((x) => x.remote)"
            :key="b.name"
            :value="b.name"
          >
            {{ b.name }}
          </option>
        </optgroup>
      </select>

      <label
        class="flex h-7 max-w-[320px] min-w-[180px] flex-[0_1_300px] items-center gap-1.5 rounded-md border bg-app px-2 text-muted focus-within:border-accent"
        :class="
          query && !searching && !searchHits.length
            ? 'border-err/60'
            : 'border-line-strong'
        "
      >
        <IconSearch class="size-3.5 shrink-0" />
        <input
          v-model="query"
          aria-label="Search commits"
          placeholder="Message, author or hash"
          class="min-w-0 flex-1 bg-transparent text-[12px] text-fg"
          @keydown.enter.prevent="step($event.shiftKey ? -1 : 1)"
          @keydown.escape="query = ''"
        />
        <Spinner v-if="searching" class="size-3" />
        <span v-else-if="query.trim()" class="shrink-0 font-mono text-[10.5px]"
          >{{ hitPos >= 0 ? `${hitPos + 1}/` : "" }}{{ searchHits.length
          }}{{ searchTruncated ? "+" : "" }}</span
        >
      </label>

      <label
        v-if="scope === 'all'"
        class="flex items-center gap-1.5 text-[12px] text-fg/80"
      >
        <input
          v-model="remotes"
          type="checkbox"
          class="accent-[var(--color-accent)]"
        />
        Remote branches
      </label>

      <div class="ml-auto flex gap-1.5">
        <button
          type="button"
          class="flex h-7 items-center gap-1.5 rounded-md border px-2.5 text-[12px]"
          :class="
            compareOpen
              ? 'border-info/50 bg-info/10 text-info-fg'
              : 'border-line-strong hover:bg-hover'
          "
          :aria-pressed="compareOpen"
          @click="
            compareOpen = !compareOpen;
            if (compareOpen && !compareFrom)
              compareFrom = selected ?? repo.branch;
          "
        >
          <IconCompare class="size-3.5" /> Compare
        </button>
        <button
          type="button"
          title="Jump to HEAD (H)"
          class="flex h-7 items-center gap-1.5 rounded-md border border-line-strong px-2.5 text-[12px] hover:bg-hover"
          @click="jumpHead"
        >
          <IconLocate class="size-3.5 text-accent" /> Jump to HEAD
        </button>
      </div>
    </div>

    <ComparePanel
      v-if="compareOpen"
      v-model:from="compareFrom"
      v-model:to="compareTo"
      :repo="repo"
      :options="refOptions"
      @pick="(h) => reveal(h)"
      @close="compareOpen = false"
    />

    <div class="flex min-h-0 flex-1 flex-wrap content-stretch">
      <!-- commit list -->
      <div
        class="relative flex h-full min-h-[320px] max-w-full min-w-0 flex-[999_1_520px] flex-col"
      >
        <p
          v-if="error"
          class="m-4 rounded-md border border-danger-line bg-danger-bg p-3 text-[12.5px] text-err-fg"
        >
          {{ error }}
        </p>
        <p
          v-else-if="!loading && !commits.length"
          class="p-10 text-center text-muted"
        >
          No commits yet.
        </p>
        <!-- ref, style and scroll wired one by one: a v-bind object plus :style
             would drop the list's own scroll handler (rows then never move) -->
        <div
          ref="scroller"
          role="table"
          aria-label="Commits"
          :aria-rowcount="commits.length"
          class="relative min-h-0 flex-1 overflow-auto"
          :style="[containerProps.style, { '--graph-w': `${graphW}px` }]"
          @scroll="containerProps.onScroll()"
        >
          <svg
            class="pointer-events-none absolute top-0 left-0 z-[1]"
            :width="graphW"
            :height="commits.length * ROW"
            aria-hidden="true"
          >
            <path
              v-for="e in drawn"
              :key="e.key"
              :d="e.d"
              :class="`dd-lane-${e.color}`"
              fill="none"
              stroke="var(--lane)"
              stroke-width="2"
              stroke-linecap="round"
            />
            <template v-for="x in dots" :key="x.i">
              <circle
                :cx="LANE / 2 + x.node.lane * LANE"
                :cy="x.i * ROW + ROW / 2"
                :r="
                  commits[x.i]?.refs.some((r) => r.kind === 'head')
                    ? 5.5
                    : x.node.merge
                      ? 3.5
                      : 4
                "
                :class="`dd-lane-${x.node.color}`"
                :fill="x.node.merge ? 'var(--color-app)' : 'var(--lane)'"
                stroke="var(--lane)"
                :stroke-width="x.node.merge ? 2 : 0"
              />
              <circle
                v-if="commits[x.i]?.refs.some((r) => r.kind === 'head')"
                :cx="LANE / 2 + x.node.lane * LANE"
                :cy="x.i * ROW + ROW / 2"
                r="2"
                fill="var(--color-app)"
              />
            </template>
          </svg>
          <div v-bind="wrapperProps" class="relative min-w-[560px]">
            <div
              v-for="{ data: c, index: i } in list"
              :key="c.hash"
              role="row"
              :aria-selected="selected === c.hash"
              class="dd-hist-cols grid h-[30px] cursor-pointer items-center gap-2 pr-2"
              :class="[
                selected === c.hash
                  ? 'bg-raised shadow-[inset_2px_0_0_var(--color-accent)]'
                  : hitSet.has(c.hash)
                    ? 'bg-warn/10 hover:bg-warn/15'
                    : 'hover:bg-hover/60',
                query.trim() && searchHits.length && !hitSet.has(c.hash)
                  ? 'opacity-45'
                  : '',
              ]"
              @click="select(c.hash)"
            >
              <span aria-hidden="true" />
              <span role="cell" class="flex min-w-0 items-center gap-1.5">
                <span
                  v-for="r in refsOf(c).chips"
                  :key="r.kind + r.name"
                  class="inline-flex h-[18px] max-w-[220px] min-w-0 shrink items-center gap-1 rounded border px-1.5 font-mono text-[10.5px] whitespace-nowrap"
                  :class="[
                    refClass(r),
                    `dd-lane-${graph.graph.nodes[i]?.color ?? 0}`,
                  ]"
                  :title="
                    r.kind === 'remote'
                      ? `remote branch ${r.name}`
                      : r.kind === 'tag'
                        ? `tag ${r.name}`
                        : r.synced
                          ? `${r.kind === 'head' ? headLabel : r.name}, same commit as ${r.synced}`
                          : r.kind === 'head'
                            ? headLabel
                            : r.name
                  "
                >
                  <IconTag v-if="r.kind === 'tag'" class="size-2.5 shrink-0" />
                  <IconBranch
                    v-else-if="r.kind === 'local'"
                    class="size-2.5 shrink-0"
                  />
                  <span class="truncate">{{
                    r.kind === "head" ? headLabel : r.name
                  }}</span>
                  <span
                    v-if="r.synced"
                    class="shrink-0 opacity-70"
                    aria-label="in sync with its remote"
                    >⇄</span
                  >
                </span>
                <span
                  v-if="refsOf(c).more.length"
                  class="shrink-0 font-mono text-[10.5px] text-muted"
                  :title="refsOf(c).more.join(', ')"
                  >+{{ refsOf(c).more.length }}</span
                >
                <span
                  class="min-w-[35%] flex-1 truncate text-[12.5px]"
                  :class="
                    graph.graph.nodes[i]?.merge ? 'text-muted' : 'text-fg'
                  "
                  :title="c.subject"
                  >{{ c.subject }}</span
                >
              </span>
              <span
                role="cell"
                :title="`${c.author} <${c.email}>`"
                class="dd-avatar grid size-5 place-items-center rounded-full text-[9px] font-semibold"
                :style="{ '--h': avatarHue(c.author) }"
                >{{ initials(c.author) }}</span
              >
              <span
                role="cell"
                class="text-[11.5px] whitespace-nowrap text-muted"
                :title="new Date(c.time * 1000).toLocaleString()"
                >{{ shortAgo(c.time, now) }}</span
              >
              <span role="cell" class="font-mono text-[11.5px] text-muted">{{
                c.short
              }}</span>
            </div>
          </div>
          <p
            class="py-2.5 pr-3 text-[11.5px] text-dim"
            :style="{ paddingLeft: `${graphW + 8}px` }"
          >
            <template v-if="loading"
              ><Spinner class="mr-1.5 inline size-3" />Loading…</template
            >
            <template v-else-if="more"
              >{{ commits.length.toLocaleString() }} loaded · more load as you
              scroll</template
            >
            <template v-else-if="commits.length"
              >{{ commits.length.toLocaleString() }}
              {{ commits.length === 1 ? "commit" : "commits" }}
              {{
                rev
                  ? `on ${rev}`
                  : remotes
                    ? "on every branch"
                    : "on local branches"
              }}</template
            >
          </p>
        </div>
      </div>

      <!-- detail -->
      <CommitDetail
        v-if="selected"
        :repo="repo"
        :sha="selected"
        :write-enabled="writeEnabled"
        @changed="onChanged"
        @pick="(h) => reveal(h)"
        @compare="compareWithHead"
        @close="selected = null"
        @blame="(p, r, l) => emit('blame', p, r, l)"
      />
      <aside
        v-else
        class="hidden flex-[1_1_340px] flex-col items-center justify-center gap-1.5 border-l border-line p-6 text-center text-[12.5px] text-muted lg:flex"
      >
        <p>Select a commit to see its message and files.</p>
        <p class="text-[11.5px] text-dim">
          ↑ ↓ to move · H for HEAD · Enter in search for the next match
        </p>
      </aside>
    </div>
  </div>
</template>
