<script setup lang="ts">
import { IconPlay, IconSpinner, IconStop } from "@/icons";

withDefaults(
  defineProps<{
    running: boolean;
    busy?: boolean;
    /** why Run cannot be used; shown as the tooltip */
    blocked?: string | null;
    name: string;
    /** the small square form used in the sidebar */
    compact?: boolean;
  }>(),
  { busy: false, blocked: null, compact: false },
);
defineEmits<{ run: []; stop: [] }>();
</script>

<template>
  <button
    type="button"
    :disabled="busy || (!running && !!blocked)"
    :aria-label="`${running ? 'Stop' : 'Run'} ${name}`"
    :title="running ? `Stop ${name}` : blocked ? blocked : `Run ${name}`"
    class="flex shrink-0 items-center justify-center gap-1.5 border font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-45"
    :class="[
      compact
        ? 'size-5 rounded text-[11px]'
        : 'h-[26px] min-w-[58px] rounded-md px-2 text-[11.5px]',
      running
        ? 'border-danger-line bg-danger-bg text-err-fg hover:brightness-110'
        : 'border-line-strong bg-surface text-fg hover:bg-hover',
    ]"
    @click.stop="running ? $emit('stop') : $emit('run')"
  >
    <IconSpinner v-if="busy" class="size-3 animate-spin" />
    <IconStop v-else-if="running" class="size-3" />
    <IconPlay v-else class="size-3" />
    <template v-if="!compact">{{ running ? "Stop" : "Run" }}</template>
  </button>
</template>
