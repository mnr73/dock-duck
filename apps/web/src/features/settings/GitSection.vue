<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import Alert from "@/components/ui/Alert.vue";
import SegmentedControl from "@/components/ui/SegmentedControl.vue";
import Switch from "@/components/ui/Switch.vue";

import { gitApi } from "@/api/git";
import type {
  GitEnvironment,
  ServerSettings,
  ServerSettingsPatch,
} from "@/api/types";
import { useGitStore } from "@/stores/git";
import { useSystemStore } from "@/stores/system";

import SettingsRow from "./SettingsRow.vue";
import SettingsSection from "./SettingsSection.vue";

const props = defineProps<{
  settings: ServerSettings;
  save: (patch: ServerSettingsPatch) => Promise<boolean>;
}>();

const git = useGitStore();
const system = useSystemStore();
const env = ref<GitEnvironment | null>(null);
const envError = ref(false);

onMounted(async () => {
  try {
    env.value = await gitApi.env();
  } catch {
    envError.value = true;
  }
});

async function toggle(on: boolean) {
  if (
    !on &&
    !window.confirm(
      "Turn changes off? Every git command and terminal running now (hooks included) is stopped.",
    )
  )
    return;
  if (await props.save({ git_write_enabled: on })) void git.load(true);
}
async function setBase(b: ServerSettings["git_base"]) {
  if (await props.save({ git_base: b })) void git.load(true);
}

const BASES = [
  { value: "default" as const, label: "Default branch" },
  { value: "develop" as const, label: "develop, if it exists" },
  { value: "upstream" as const, label: "Upstream" },
];

type Fact = {
  label: string;
  hint: string;
  value: string;
  sub: string;
  ok: boolean;
};
const facts = computed<Fact[]>(() => {
  const e = env.value;
  if (!e) return [];
  const hostCount = e.known_hosts.length + e.known_hosts_hashed;
  return [
    {
      label: "Git",
      hint: "Used for every repository.",
      value: e.git_version ? `git ${e.git_version}` : "not found",
      sub: e.git_path || "install git and restart DockDuck",
      ok: !!e.git_version,
    },
    {
      label: "Identity",
      hint: "Commits are made with this name and e-mail, unless a repository sets its own.",
      value: e.name ? `${e.name} <${e.email || "no e-mail"}>` : "not set",
      sub: e.name
        ? `from ${system.short(e.identity_from)}`
        : `git config --global user.name "Your Name" (as ${e.user})`,
      ok: !!e.name && !!e.email,
    },
    {
      label: "SSH agent",
      hint: "Without an agent, a fetch or push that needs your key passphrase asks for it in the live panel, for that ssh only; DockDuck stores nothing. Fetch all cannot ask and skips such repositories.",
      value: e.ssh_agent ? "found" : "not found",
      sub: [
        e.ssh_agent_note,
        e.ssh_keys.length
          ? `keys: ${e.ssh_keys.join(", ")}`
          : "no id_* keys in ~/.ssh",
      ]
        .filter(Boolean)
        .join(" · "),
      ok: e.ssh_agent,
    },
    {
      label: "Known hosts",
      hint: "A host that is not in the list asks once, in the live panel, before the first fetch.",
      value: `${hostCount} ${hostCount === 1 ? "host" : "hosts"}`,
      sub:
        [
          e.known_hosts.slice(0, 3).join(" · ") +
            (e.known_hosts.length > 3 ? " …" : ""),
          e.known_hosts_hashed ? `${e.known_hosts_hashed} hashed` : "",
        ]
          .filter(Boolean)
          .join(" · ") || "none yet",
      ok: true,
    },
  ];
});
</script>

<template>
  <SettingsSection
    id="git"
    title="Git"
    hint="Saved on the server. Reading your repositories is always on and never changes them."
  >
    <SettingsRow
      label="Allow changes to repositories"
      hint="Stage, commit, checkout, branches, stashes, fetch / pull / push, merge and rebase, and Terminal here. Off: the Git tab only reads."
    >
      <Switch
        label="Allow changes to repositories"
        :model-value="settings.git_write_enabled"
        @update:model-value="toggle"
      />
    </SettingsRow>
    <div class="px-3.5 pb-3">
      <Alert :tone="settings.git_write_enabled ? 'warn' : 'info'">
        These run as the user
        <b class="font-mono">{{ env?.user || "DockDuck runs as" }}</b>, with its
        git config, hooks and the ssh keys in
        <span class="font-mono"
          >{{ env ? system.short(env.home) : "~" }}/.ssh</span
        >. Anyone who can open this DockDuck can then commit and push to your
        remotes, and open a shell.
        {{ settings.git_write_enabled ? "Changes are on." : "Off by default." }}
      </Alert>
    </div>

    <div
      v-if="facts.length"
      class="border-t border-line"
      role="list"
      aria-label="Git on this machine"
    >
      <div
        v-for="f in facts"
        :key="f.label"
        role="listitem"
        class="flex flex-wrap items-start justify-between gap-x-4 gap-y-1 border-b border-line/60 px-3.5 py-2.5 last:border-b-0"
      >
        <div class="min-w-0 flex-[1_1_260px]">
          <div class="text-[13px]">{{ f.label }}</div>
          <p class="text-[12px] text-muted">{{ f.hint }}</p>
        </div>
        <div
          class="flex min-w-0 flex-[0_1_340px] flex-col items-end text-right"
        >
          <span class="flex items-center gap-1.5 font-mono text-[12.5px]">
            <span
              class="size-1.5 rounded-full"
              :class="f.ok ? 'bg-ok' : 'bg-warn'"
            />
            {{ f.value }}
          </span>
          <span
            class="max-w-full truncate font-mono text-[11px] text-muted"
            :title="f.sub"
            >{{ f.sub }}</span
          >
        </div>
      </div>
    </div>
    <p
      v-else-if="envError"
      class="border-t border-line px-3.5 py-2.5 text-[12px] text-muted"
    >
      Could not read git’s environment.
    </p>

    <div class="border-t border-line">
      <SettingsRow
        label="Compare branches against"
        hint="The base of the “behind · ahead” counts of a repository and its branches. Each repository can pick its own in its header."
      >
        <SegmentedControl
          aria-label="Base branch"
          :options="BASES"
          :model-value="settings.git_base"
          @update:model-value="setBase"
        />
      </SettingsRow>
    </div>
    <div class="border-t border-line">
      <SettingsRow
        label="Fetch only when you click"
        :hint="`DockDuck never fetches in the background. “Fetch all” runs git fetch --all --prune in each repository with a remote, ${env?.fetch_parallel ?? 4} at a time.`"
      >
        <span class="flex items-center gap-1.5 font-mono text-[12.5px]"
          ><span class="size-1.5 rounded-full bg-ok" />on click only</span
        >
      </SettingsRow>
    </div>
    <div class="border-t border-line">
      <SettingsRow
        label="Where repositories come from"
        hint="Every folder with a .git under your roots. Repositories owned by another user are listed but not opened."
      >
        <RouterLink
          to="/roots"
          class="text-[12.5px] text-accent-text hover:underline"
          >Manage roots →</RouterLink
        >
      </SettingsRow>
    </div>
  </SettingsSection>
</template>
