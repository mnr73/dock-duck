<script setup lang="ts">
import { useClipboard } from "@vueuse/core";

import { IconCheck, IconCopy } from "@/icons";

import IconBtn from "./IconBtn.vue";

const props = defineProps<{ command: string; label?: string }>();
const { copy, copied } = useClipboard({ copiedDuring: 1500 });
</script>

<template>
  <div
    class="flex items-center gap-2 rounded-md border border-line bg-raised py-1.5 pr-1.5 pl-3"
  >
    <code
      class="min-w-0 flex-1 overflow-x-auto font-mono text-[12px] whitespace-nowrap select-all"
      >{{ command }}</code
    >
    <IconBtn
      :label="copied ? 'Copied' : (label ?? 'Copy the command')"
      @click="copy(props.command)"
    >
      <IconCheck v-if="copied" class="size-3.5 text-ok" />
      <IconCopy v-else class="size-3.5" />
    </IconBtn>
  </div>
</template>
