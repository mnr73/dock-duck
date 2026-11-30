<script setup lang="ts">
import { IconPackages } from "@/icons";

import EmptyState from "@/components/ui/EmptyState.vue";
</script>

<template>
  <EmptyState
    title="Packages"
    text="Scripts of your repositories (npm, composer, artisan, cargo, make…) with Run and Stop. This part is being built; see doc/08-workspaces-packages.md."
  >
    <template #icon><IconPackages class="size-5" /></template>
  </EmptyState>
</template>
