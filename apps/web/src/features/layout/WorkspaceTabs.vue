<script setup lang="ts">
import BrandMark from "@/components/ui/BrandMark.vue";
import StatusDot from "@/components/ui/StatusDot.vue";

import { useWorkspacesStore } from "@/stores/workspaces";

const workspaces = useWorkspacesStore();

defineEmits<{ "open-palette": [] }>();
</script>

<template>
  <header
    class="flex h-10 shrink-0 items-stretch gap-0.5 border-b border-line bg-rail px-2.5 text-[12.5px]"
  >
    <RouterLink
      to="/"
      aria-label="DockDuck, home"
      class="mr-1.5 flex shrink-0 items-center gap-2 border-r border-line pr-3.5 text-fg"
    >
      <BrandMark class="size-[22px]" />
      <span class="text-[13.5px] font-bold tracking-[-0.02em]"
        >dock<span class="text-accent-text">duck</span></span
      >
    </RouterLink>
    <nav
      aria-label="Workspaces"
      class="flex min-w-0 items-stretch gap-0.5 overflow-x-auto"
    >
      <template v-for="t in workspaces.tabs" :key="t.id">
        <span
          v-if="t.soon"
          title="Coming soon"
          class="flex cursor-default items-center gap-2 px-3 whitespace-nowrap text-dim"
        >
          <component :is="t.icon" class="size-3.5" />
          {{ t.label }}
          <span
            class="rounded border border-dashed border-line-strong px-1.5 text-[10px]"
            >soon</span
          >
        </span>
        <RouterLink
          v-else
          :to="t.target"
          :aria-current="t.current ? 'page' : undefined"
          class="relative flex items-center gap-2 px-3 whitespace-nowrap"
          :class="
            t.current
              ? 'bg-sidebar font-semibold text-fg'
              : 'text-muted hover:text-fg'
          "
        >
          <component :is="t.icon" class="size-3.5" />
          {{ t.label }}
          <span
            v-if="t.count"
            class="rounded bg-raised px-1.5 font-mono text-[10.5px] font-normal text-muted"
            >{{ t.count }}</span
          >
          <StatusDot v-if="t.tone" :tone="t.tone" size="xs" :title="t.note" />
          <span v-if="t.note" class="sr-only">{{ t.note }}</span>
          <span
            v-if="t.current"
            class="absolute inset-x-0 bottom-0 h-0.5 bg-accent"
          />
        </RouterLink>
      </template>
    </nav>

    <div class="ml-auto flex shrink-0 items-center pl-2">
      <button
        type="button"
        class="flex h-[26px] items-center gap-2 rounded-md border border-line bg-sidebar pr-1.5 pl-2.5 text-[12px] text-muted hover:text-fg"
        title="Command palette (Ctrl+K)"
        @click="$emit('open-palette')"
      >
        <span class="hidden sm:inline">Run a command</span>
        <kbd
          class="rounded border border-line-strong px-1 font-mono text-[10.5px]"
          >Ctrl K</kbd
        >
      </button>
    </div>
  </header>
</template>
