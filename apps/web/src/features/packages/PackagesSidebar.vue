<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from "vue";

import { useRoute, useRouter } from "vue-router";

import {
  IconBranch,
  IconChevronDown,
  IconChevronRight,
  IconClose,
  IconSearch,
} from "@/icons";

import Spinner from "@/components/ui/Spinner.vue";

import { usePackageActions } from "@/composables/usePackageActions";
import { usePackagesStore } from "@/stores/packages";
import { useSearchStore } from "@/stores/search";
import { useSystemStore } from "@/stores/system";
import {
  type PackageHit,
  type ScriptRef,
  refKey,
  runBlock,
  scriptRoute,
  searchPackages,
  toolChips,
  toolColor,
} from "@/utils/packages";

import RunButton from "./RunButton.vue";

const packages = usePackagesStore();
const search = useSearchStore();
const system = useSystemStore();
const route = useRoute();
const router = useRouter();
const actions = usePackageActions();

const input = useTemplateRef<HTMLInputElement>("input");
const selected = ref(0);

const active = computed(() => search.query.trim().length > 0);
const chips = computed(() => toolChips(packages.toolCounts));
const groups = computed(() =>
  searchPackages(
    search.query,
    packages.repos,
    system.short,
    packages.toolFilter || null,
  ),
);
const flat = computed(() => groups.value.flatMap((g) => g.items));
const total = computed(() => groups.value.reduce((n, g) => n + g.count, 0));
const currentRepo = computed(() => (route.params.repo as string) ?? "");

watch(
  () => search.query,
  () => (selected.value = 0),
);
watch(flat, (l) => {
  if (selected.value >= l.length) selected.value = Math.max(0, l.length - 1);
});
// the `/` shortcut
watch(
  () => search.pendingFocus,
  async (want) => {
    if (!want) return;
    search.pendingFocus = false;
    await nextTick();
    input.value?.focus();
    input.value?.select();
  },
  { immediate: true },
);

const optionId = (h: PackageHit) => `pkg-opt-${h.key.replace(/[^\w-]/g, "_")}`;

function open(h: PackageHit | undefined) {
  if (!h) return;
  void router.push(h.to);
  search.clear();
  input.value?.blur();
}

function move(by: number) {
  if (!flat.value.length) return;
  selected.value =
    (selected.value + by + flat.value.length) % flat.value.length;
  void nextTick(() =>
    document
      .getElementById(
        flat.value[selected.value] ? optionId(flat.value[selected.value]!) : "",
      )
      ?.scrollIntoView({ block: "nearest" }),
  );
}

function onKey(e: KeyboardEvent) {
  if (e.key === "ArrowDown") {
    e.preventDefault();
    move(1);
  } else if (e.key === "ArrowUp") {
    e.preventDefault();
    move(-1);
  } else if (e.key === "Enter") {
    e.preventDefault();
    open(flat.value[selected.value]);
  } else if (e.key === "Escape") {
    e.preventDefault();
    if (search.query) search.clear();
    else input.value?.blur();
  }
}

const resultLabel = computed(() =>
  total.value === 1 ? "1 result" : `${total.value} results`,
);

const refOf = (h: PackageHit): ScriptRef => h.script!.ref;
const hitRunning = (h: PackageHit) => packages.isRunning(refOf(h));
const hitBlock = (h: PackageHit) => runBlock(h.script!.tool, h.script!.script);

function toggleChip(id: string) {
  packages.toolFilter = packages.toolFilter === id ? "" : id;
}
</script>

<template>
  <p v-if="packages.disabled" class="min-h-0 flex-1 p-4 text-[12px] text-muted">
    Repositories and their scripts are listed here once Packages is turned on.
  </p>
  <div v-else class="flex min-h-0 flex-1 flex-col">
    <div class="border-b border-line px-2.5 pb-2">
      <label
        class="flex h-[30px] items-center gap-2 rounded-[7px] border bg-app px-2 text-muted focus-within:border-accent"
        :class="active ? 'border-accent' : 'border-line'"
      >
        <IconSearch class="size-3.5 shrink-0" />
        <input
          ref="input"
          v-model="search.query"
          type="text"
          role="combobox"
          aria-label="Search repositories and scripts"
          aria-controls="packages-search-results"
          :aria-expanded="active"
          :aria-activedescendant="
            active && flat[selected] ? optionId(flat[selected]!) : undefined
          "
          autocomplete="off"
          spellcheck="false"
          placeholder="Search repos, scripts…"
          class="min-w-0 flex-1 bg-transparent text-[12.5px] text-fg outline-none placeholder:text-muted"
          @keydown="onKey"
        />
        <button
          v-if="active"
          type="button"
          aria-label="Clear search"
          class="grid size-[18px] place-items-center rounded bg-raised text-fg hover:bg-hover"
          @click="
            search.clear();
            input?.focus();
          "
        >
          <IconClose class="size-3" />
        </button>
        <kbd
          v-else
          class="rounded border border-line-strong px-1 font-mono text-[10.5px]"
          >/</kbd
        >
      </label>
      <div
        v-if="chips.length"
        role="radiogroup"
        aria-label="Filter by toolchain"
        class="mt-2 flex flex-wrap gap-1"
      >
        <button
          v-for="c in chips"
          :key="c.id"
          type="button"
          role="radio"
          :aria-checked="packages.toolFilter === c.id"
          class="inline-flex h-[22px] items-center gap-1.5 rounded-[5px] border px-1.5 font-mono text-[11px]"
          :class="
            packages.toolFilter === c.id
              ? 'border-line-strong bg-raised text-fg'
              : 'border-line text-muted hover:text-fg'
          "
          @click="toggleChip(c.id)"
        >
          <span
            class="size-1.5 rounded-[2px]"
            :style="{ background: toolColor(c.id) }"
          />{{ c.id }}<span class="text-dim">{{ c.n }}</span>
        </button>
      </div>
    </div>

    <!-- search results -->
    <div
      v-if="active"
      id="packages-search-results"
      role="listbox"
      aria-label="Search results"
      class="min-h-0 flex-1 overflow-y-auto px-2 py-1.5 text-[12.5px]"
    >
      <p class="px-2 pt-1 pb-1.5 text-[11.5px] text-muted" aria-live="polite">
        {{ total ? resultLabel : "No results" }}
      </p>
      <template v-for="g in groups" :key="g.title">
        <div
          class="px-2 pt-2 pb-1 text-[10.5px] font-semibold tracking-wider text-dim uppercase"
        >
          {{ g.title }} · {{ g.count }}
        </div>
        <div
          v-for="h in g.items"
          :id="optionId(h)"
          :key="h.key"
          role="option"
          :aria-selected="flat[selected]?.key === h.key"
          class="flex cursor-pointer items-center gap-2 rounded-md border-l-2 px-2 py-1"
          :class="
            flat[selected]?.key === h.key
              ? 'border-accent bg-hover'
              : 'border-transparent hover:bg-hover'
          "
          @mousemove="selected = flat.indexOf(h)"
          @click="open(h)"
        >
          <span
            v-if="h.script"
            class="size-1.5 shrink-0 rounded-[2px]"
            :style="{ background: h.color }"
          />
          <span class="flex min-w-0 flex-1 flex-col">
            <span class="truncate" :class="h.script && 'font-mono text-[12px]'"
              >{{ h.parts.pre
              }}<mark class="rounded-sm bg-accent text-accent-fg">{{
                h.parts.hit
              }}</mark
              >{{ h.parts.post }}</span
            >
            <span class="truncate text-[11px] text-dim"
              ><template v-if="h.crumbParts"
                >{{ h.crumbParts.pre
                }}<mark class="rounded-sm bg-accent/70 text-accent-fg">{{
                  h.crumbParts.hit
                }}</mark
                >{{ h.crumbParts.post }}</template
              ><template v-else>{{ h.crumb }}</template></span
            >
          </span>
          <RunButton
            v-if="h.script"
            compact
            :name="h.title"
            :running="hitRunning(h)"
            :blocked="hitBlock(h)"
            :busy="packages.busy[refKey(refOf(h))]"
            @run="actions.run(refOf(h), true)"
            @stop="actions.stopRef(refOf(h))"
          />
        </div>
        <p
          v-if="g.count > g.items.length"
          class="px-2 py-1 text-[11px] text-dim"
        >
          {{ g.count - g.items.length }} more — type more to narrow it down.
        </p>
      </template>
      <p v-if="!total" class="px-3 py-6 text-center text-[12px] text-muted">
        No matches for “{{ search.query.trim() }}”.<br />
        Try a repository or a script like
        <span class="font-mono text-fg">dev</span>.
      </p>
    </div>

    <!-- tree -->
    <div v-else class="min-h-0 flex-1 overflow-y-auto">
      <div
        v-if="!packages.loaded && packages.loading"
        class="flex items-center gap-2 p-4 text-muted"
      >
        <Spinner class="size-4" /> Scanning…
      </div>
      <p
        v-else-if="packages.error"
        class="m-3 rounded-md border border-danger-line bg-danger-bg p-2 text-[12px] text-err-fg"
      >
        {{ packages.error }}
      </p>
      <p
        v-else-if="packages.loaded && !packages.repos.length"
        class="p-4 text-muted"
      >
        No repositories found.
        <RouterLink to="/roots" class="text-accent-text underline"
          >Add a root</RouterLink
        >
        that holds your code.
      </p>
      <p
        v-else-if="packages.loaded && !packages.groups.length"
        class="p-4 text-muted"
      >
        No repository uses
        <span class="font-mono text-fg">{{ packages.toolFilter }}</span>.
      </p>
      <div v-else class="flex flex-col px-2 pt-1 pb-2.5 text-[12.5px]">
        <template v-for="g in packages.groups" :key="g.root">
          <div
            class="truncate px-2 pt-2.5 pb-1 font-mono text-[11px] text-muted"
            :title="g.root"
          >
            {{ system.short(g.root) }}
          </div>
          <template v-for="r in g.repos" :key="r.id">
            <div class="flex items-center">
              <button
                type="button"
                :aria-expanded="packages.expandedRepos.includes(r.id)"
                :aria-label="`${packages.expandedRepos.includes(r.id) ? 'Collapse' : 'Expand'} ${r.name}`"
                class="grid size-5 shrink-0 place-items-center rounded text-muted hover:text-fg"
                @click="packages.toggleRepo(r.id)"
              >
                <component
                  :is="
                    packages.expandedRepos.includes(r.id)
                      ? IconChevronDown
                      : IconChevronRight
                  "
                  class="size-3.5"
                />
              </button>
              <RouterLink
                :to="scriptRoute(r.id)"
                class="flex min-w-0 flex-1 items-center gap-2 rounded-md px-1.5 py-1 hover:bg-hover"
                :class="currentRepo === r.id && 'bg-hover font-medium'"
              >
                <span class="min-w-0 flex-1 truncate">{{ r.name }}</span>
                <span class="flex gap-0.5">
                  <span
                    v-for="t in r.tools"
                    :key="t"
                    class="size-[5px] rounded-[1.5px]"
                    :style="{ background: toolColor(t) }"
                  />
                </span>
                <span class="font-mono text-[11px] text-dim">{{
                  r.script_count
                }}</span>
                <span
                  v-if="packages.runningByRepo[r.id]"
                  class="size-[7px] shrink-0 rounded-full bg-ok"
                  :title="`${packages.runningByRepo[r.id]} running`"
                />
              </RouterLink>
            </div>

            <div
              v-if="packages.expandedRepos.includes(r.id)"
              class="mt-px mb-1 ml-3.5 flex flex-col border-l border-line pl-2"
            >
              <p
                v-if="r.git && r.branch"
                class="flex items-center gap-1 px-2 pb-0.5 font-mono text-[11px] text-dim"
              >
                <IconBranch class="size-3" /> {{ r.branch }}
              </p>
              <template v-for="u in r.packages" :key="u.id">
                <div
                  v-if="u.rel !== '.'"
                  class="truncate px-2 pt-1 font-mono text-[10.5px] text-dim"
                >
                  {{ u.rel }}
                </div>
                <template v-for="t in u.tools" :key="t.id">
                  <button
                    type="button"
                    :aria-expanded="
                      packages.expandedTools.includes(`${u.id}/${t.id}`)
                    "
                    class="flex w-full items-center gap-1.5 rounded px-1.5 py-[3px] text-left text-[12px] hover:bg-hover"
                    @click="packages.toggleTool(`${u.id}/${t.id}`)"
                  >
                    <component
                      :is="
                        packages.expandedTools.includes(`${u.id}/${t.id}`)
                          ? IconChevronDown
                          : IconChevronRight
                      "
                      class="size-3 text-muted"
                    />
                    <span
                      class="size-1.5 rounded-[2px]"
                      :style="{ background: toolColor(t.id) }"
                    />
                    <span class="flex-1 truncate font-mono">{{ t.label }}</span>
                    <span
                      v-if="!t.installed"
                      class="text-[10.5px] text-warn-fg"
                      title="Not installed"
                      >missing</span
                    >
                    <span class="font-mono text-[10.5px] text-dim">{{
                      t.scripts.length
                    }}</span>
                  </button>
                  <div
                    v-if="packages.expandedTools.includes(`${u.id}/${t.id}`)"
                    class="mb-1 ml-4 flex flex-col border-l border-dashed border-line-strong pl-1.5"
                  >
                    <div
                      v-for="s in t.scripts"
                      :key="s.name"
                      class="flex min-h-[22px] items-center gap-1.5 rounded px-1.5 font-mono text-[11px]"
                      :class="
                        packages.isRunning({
                          repo: r.id,
                          pkg: u.id,
                          tool: t.id,
                          script: s.name,
                        })
                          ? 'bg-ok/10'
                          : 'hover:bg-hover'
                      "
                    >
                      <RouterLink
                        :to="
                          scriptRoute(r.id, {
                            repo: r.id,
                            pkg: u.id,
                            tool: t.id,
                            script: s.name,
                          })
                        "
                        class="min-w-0 flex-1 truncate"
                        >{{ s.label || s.name }}</RouterLink
                      >
                      <RunButton
                        compact
                        :name="s.name"
                        :running="
                          packages.isRunning({
                            repo: r.id,
                            pkg: u.id,
                            tool: t.id,
                            script: s.name,
                          })
                        "
                        :blocked="runBlock(t, s)"
                        :busy="
                          packages.busy[
                            refKey({
                              repo: r.id,
                              pkg: u.id,
                              tool: t.id,
                              script: s.name,
                            })
                          ]
                        "
                        @run="
                          actions.run({
                            repo: r.id,
                            pkg: u.id,
                            tool: t.id,
                            script: s.name,
                          })
                        "
                        @stop="
                          actions.stopRef({
                            repo: r.id,
                            pkg: u.id,
                            tool: t.id,
                            script: s.name,
                          })
                        "
                      />
                    </div>
                  </div>
                </template>
              </template>
            </div>
          </template>
        </template>
      </div>
    </div>
  </div>
</template>
