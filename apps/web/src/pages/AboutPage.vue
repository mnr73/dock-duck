<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import { IconBug, IconDocs, IconExternal, IconGithub, IconTag } from "@/icons";

import Alert from "@/components/ui/Alert.vue";
import Badge from "@/components/ui/Badge.vue";
import BrandMark from "@/components/ui/BrandMark.vue";
import CommandBlock from "@/components/ui/CommandBlock.vue";
import Spinner from "@/components/ui/Spinner.vue";

import PageHeader from "@/features/layout/PageHeader.vue";
import SettingsRow from "@/features/settings/SettingsRow.vue";
import SettingsSection from "@/features/settings/SettingsSection.vue";

import { aboutApi } from "@/api/about";
import { errorMessage } from "@/api/client";
import type { About } from "@/api/types";
import { useSystemStore } from "@/stores/system";

const system = useSystemStore();
const about = ref<About | null>(null);
const error = ref("");

onMounted(async () => {
  try {
    about.value = await aboutApi.get();
  } catch (e) {
    error.value = errorMessage(e);
  }
});

const isDev = computed(
  () => !!about.value && !/^v?\d+\.\d+\.\d+/.test(about.value.version),
);

/** the host's own facts, in a stable order (desktop only: toolkit and display) */
const runtimeRows = computed(() => {
  const r = about.value?.runtime ?? {};
  const labels: [string, string][] = [
    ["gtk", "GTK"],
    ["webkit", "WebKitGTK"],
    ["display", "Display"],
    ["desktop", "Desktop"],
  ];
  return labels
    .filter(([k]) => r[k])
    .map(([k, l]) => ({ label: l, value: r[k]! }));
});

const desktop = computed(() => about.value?.mode === "desktop");
const updateHint = computed(() =>
  desktop.value
    ? "The desktop app is updated with one command."
    : "Run it again any time. Settings → Updates can also do it from here.",
);
const updateText = computed(() =>
  desktop.value
    ? "Run this in a terminal, then open DockDuck again. It installs only when a newer version exists."
    : "Install or update the web server:",
);

const links = computed(() =>
  about.value
    ? [
        { label: "Source code", url: about.value.repo, icon: IconGithub },
        { label: "Releases", url: about.value.releases, icon: IconTag },
        { label: "Documentation", url: about.value.docs, icon: IconDocs },
        { label: "Report a problem", url: about.value.issues, icon: IconBug },
      ]
    : [],
);
</script>

<template>
  <div class="flex h-full min-h-0 flex-col">
    <PageHeader title="About" />
    <div class="min-h-0 flex-1 overflow-auto">
      <div class="mx-auto flex max-w-[760px] flex-col gap-5 p-5">
        <Alert v-if="error" tone="err">{{ error }}</Alert>
        <div v-else-if="!about" class="flex justify-center py-10">
          <Spinner />
        </div>
        <template v-else>
          <div class="flex items-center gap-4">
            <BrandMark class="size-14 shrink-0" />
            <div class="min-w-0">
              <h2 class="text-[18px] font-semibold tracking-tight">
                dock<span class="text-accent-text">duck</span>
              </h2>
              <p class="text-[12.5px] text-muted">
                Docker Compose projects, scripts and git, in one place.
              </p>
            </div>
            <div class="ml-auto flex items-center gap-2">
              <Badge :tone="about.mode === 'desktop' ? 'accent' : 'neutral'">
                {{ about.mode === "desktop" ? "Desktop app" : "Web server" }}
              </Badge>
              <span class="font-mono text-[13px]">{{
                system.version || about.version
              }}</span>
            </div>
          </div>

          <Alert v-if="isDev" tone="info">
            This is a development build: it has no release version, so it cannot
            check for or install updates.
          </Alert>

          <SettingsSection title="Project">
            <SettingsRow label="Author">
              <span class="text-[13px]">{{ about.author }}</span>
            </SettingsRow>
            <SettingsRow label="License">
              <span class="text-[13px]">{{ about.license }}</span>
            </SettingsRow>
            <SettingsRow
              v-for="l in links"
              :key="l.url"
              :label="l.label"
              :hint="l.url"
            >
              <a
                :href="l.url"
                target="_blank"
                rel="noopener noreferrer"
                class="inline-flex h-[26px] items-center gap-1.5 rounded-md border border-line-strong bg-surface px-2 text-[12px] font-medium hover:bg-hover"
              >
                <component :is="l.icon" class="size-3.5" /> Open
                <IconExternal class="size-3 text-dim" />
              </a>
            </SettingsRow>
          </SettingsSection>

          <SettingsSection title="This installation">
            <SettingsRow label="Runs on" :hint="about.listen">
              <span class="font-mono text-[12.5px] text-muted"
                >{{ about.os }}/{{ about.arch }} · {{ about.go }}</span
              >
            </SettingsRow>
            <SettingsRow
              v-for="r in runtimeRows"
              :key="r.label"
              :label="r.label"
            >
              <span class="font-mono text-[12.5px] text-muted">{{
                r.value
              }}</span>
            </SettingsRow>
            <SettingsRow
              label="Config file"
              hint="Roots and settings. The web server and the desktop app share it."
            />
            <div class="px-3.5 pb-3">
              <code
                class="block rounded-md border border-line bg-raised px-2.5 py-1.5 font-mono text-[12px] break-all select-all"
                >{{ about.config_path }}</code
              >
            </div>
          </SettingsSection>

          <SettingsSection title="Update" :hint="updateHint">
            <div class="flex flex-col gap-2 px-3.5 py-3">
              <p class="text-[12.5px] text-muted">{{ updateText }}</p>
              <CommandBlock :command="about.update_command" />
            </div>
          </SettingsSection>
        </template>
      </div>
    </div>
  </div>
</template>
