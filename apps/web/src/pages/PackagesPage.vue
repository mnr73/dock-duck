<script setup lang="ts">
import { computed } from "vue";

import { IconPackages } from "@/icons";

import EmptyState from "@/components/ui/EmptyState.vue";
import Spinner from "@/components/ui/Spinner.vue";

import PackagesDisabled from "@/features/packages/PackagesDisabled.vue";

import { usePackagesStore } from "@/stores/packages";

const packages = usePackagesStore();
const scripts = computed(() =>
  packages.repos.reduce((n, r) => n + r.script_count, 0),
);
</script>

<template>
  <PackagesDisabled v-if="packages.disabled" />
  <div
    v-else-if="!packages.loaded && packages.loading"
    class="flex items-center justify-center gap-2 p-10 text-muted"
  >
    <Spinner class="size-4" /> Scanning your roots…
  </div>
  <EmptyState
    v-else-if="packages.error"
    title="Couldn’t scan"
    :text="packages.error"
  >
    <template #icon><IconPackages class="size-5" /></template>
  </EmptyState>
  <EmptyState
    v-else-if="packages.loaded && !packages.repos.length"
    title="No repositories found"
    text="Packages looks for package.json, composer.json, artisan, Cargo.toml, go.mod, pubspec.yaml, pyproject.toml and Makefile below your root directories."
  >
    <template #icon><IconPackages class="size-5" /></template>
    <RouterLink to="/roots" class="text-accent-text underline"
      >Manage roots</RouterLink
    >
  </EmptyState>
  <EmptyState
    v-else
    title="Pick a repository"
    :text="`${packages.repos.length} ${packages.repos.length === 1 ? 'repository' : 'repositories'} and ${scripts} scripts found. Choose one on the left, or press / to search.`"
  >
    <template #icon><IconPackages class="size-5" /></template>
  </EmptyState>
</template>
