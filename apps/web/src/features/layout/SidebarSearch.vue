<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";

import { useRouter } from "vue-router";

import { IconClose, IconSearch } from "@/icons";

import StatusDot from "@/components/ui/StatusDot.vue";

import { useSidebarSearch } from "@/composables/useSidebarSearch";
import { useSearchStore } from "@/stores/search";
import type { SearchItem } from "@/utils/search";

const search = useSearchStore();
const router = useRouter();
const { active, groups, total, pending } = useSidebarSearch();

const input = ref<HTMLInputElement | null>(null);
const selected = ref(0);

const flat = computed(() => groups.value.flatMap((g) => g.items));
const activeId = computed(() =>
  flat.value[selected.value]
    ? optionId(flat.value[selected.value]!)
    : undefined,
);

// a new query starts at the top of the list
watch(
  () => search.query,
  () => (selected.value = 0),
);
watch(flat, (list) => {
  if (selected.value >= list.length)
    selected.value = Math.max(0, list.length - 1);
});

// the `/` shortcut (also when the sidebar had to be opened first)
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

function optionId(it: SearchItem): string {
  return `search-opt-${it.key.replace(/[^\w-]/g, "_")}`;
}

function open(it: SearchItem | undefined) {
  if (!it) return;
  void router.push(it.to);
  search.clear();
  input.value?.blur();
}

function move(by: number) {
  if (!flat.value.length) return;
  selected.value =
    (selected.value + by + flat.value.length) % flat.value.length;
  void nextTick(() =>
    document
      .getElementById(activeId.value ?? "")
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

const label = computed(() =>
  total.value === 1 ? "1 result" : `${total.value} results`,
);
</script>

<template>
  <div class="flex min-h-0 flex-col" :class="active && 'flex-1'">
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
          aria-label="Search projects, services and containers"
          aria-controls="sidebar-search-results"
          :aria-expanded="active"
          :aria-activedescendant="active ? activeId : undefined"
          autocomplete="off"
          spellcheck="false"
          placeholder="Search projects, services…"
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
    </div>

    <div
      v-if="active"
      id="sidebar-search-results"
      role="listbox"
      aria-label="Search results"
      class="min-h-0 flex-1 overflow-y-auto px-2 py-1.5 text-[12.5px]"
    >
      <p class="px-2 pt-1 pb-1.5 text-[11.5px] text-muted" aria-live="polite">
        {{ total ? label : pending ? "Searching…" : "No results" }}
        <span v-if="total && pending" class="text-dim">· still searching</span>
      </p>

      <template v-for="g in groups" :key="g.title">
        <div
          class="px-2 pt-2 pb-1 text-[10.5px] font-semibold tracking-wider text-dim uppercase"
        >
          {{ g.title }} · {{ g.count }}
        </div>
        <div
          v-for="it in g.items"
          :id="optionId(it)"
          :key="it.key"
          role="option"
          :aria-selected="flat[selected]?.key === it.key"
          class="flex cursor-pointer items-center gap-2 rounded-md border-l-2 px-2 py-1"
          :class="
            flat[selected]?.key === it.key
              ? 'border-accent bg-hover'
              : 'border-transparent hover:bg-hover'
          "
          @mousemove="selected = flat.indexOf(it)"
          @click="open(it)"
        >
          <StatusDot :tone="it.tone" size="xs" />
          <span class="flex min-w-0 flex-1 flex-col">
            <span class="truncate" :class="it.mono && 'font-mono text-[12px]'"
              >{{ it.parts.pre
              }}<mark class="rounded-sm bg-accent text-accent-fg">{{
                it.parts.hit
              }}</mark
              >{{ it.parts.post }}</span
            >
            <span class="truncate text-[11px] text-dim"
              ><template v-if="it.crumbParts"
                >{{ it.crumbParts.pre
                }}<mark class="rounded-sm bg-accent/70 text-accent-fg">{{
                  it.crumbParts.hit
                }}</mark
                >{{ it.crumbParts.post }}</template
              ><template v-else>{{ it.crumb }}</template></span
            >
          </span>
        </div>
        <p
          v-if="g.count > g.items.length"
          class="px-2 py-1 text-[11px] text-dim"
        >
          {{ g.count - g.items.length }} more — type more to narrow it down.
        </p>
      </template>

      <p
        v-if="!total && !pending"
        class="px-3 py-6 text-center text-[12px] text-muted"
      >
        No matches for “{{ search.query.trim() }}”.<br />
        Try a project, a service like
        <span class="font-mono text-fg">queue</span> or a container name.
      </p>
    </div>
  </div>
</template>
