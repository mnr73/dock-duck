import { computed, ref, watch } from "vue";

import { useRouter } from "vue-router";

import { defineStore } from "pinia";

import type { Tone } from "@/utils/status";
import {
    WORKSPACES,
    type WorkspaceDef,
    type WorkspaceId,
    workspaceFor,
} from "@/utils/workspaces";

import { useGitStore } from "./git";
import { usePackagesStore } from "./packages";
import { useProjectsStore } from "./projects";

export interface WorkspaceTab extends WorkspaceDef {
    current: boolean;
    /** where a click goes: the last page visited in that workspace */
    target: string;
    /** short badge, "" for none */
    count: string;
    /** status dot, `null` for none */
    tone: Tone | null;
    /** what the dot means, for screen readers and the tooltip */
    note: string;
}

/**
 * Which workspace is open and what each tab shows. Pages shared by all workspaces
 * (roots, settings) keep the workspace the user came from.
 */
export const useWorkspacesStore = defineStore("workspaces", () => {
    const router = useRouter();
    const projects = useProjectsStore();
    const packages = usePackagesStore();
    const git = useGitStore();

    const currentId = ref<WorkspaceId>("docker");
    const lastPath = ref<Partial<Record<WorkspaceId, string>>>({});

    watch(
        () => router.currentRoute.value.fullPath,
        (fullPath) => {
            const id = workspaceFor(router.currentRoute.value.path);
            if (!id) return;
            currentId.value = id;
            lastPath.value[id] = fullPath;
        },
        { immediate: true },
    );

    const tabs = computed<WorkspaceTab[]>(() =>
        WORKSPACES.map((w) => {
            const tab: WorkspaceTab = {
                ...w,
                current: w.id === currentId.value,
                target: lastPath.value[w.id] ?? w.to,
                count: "",
                tone: null,
                note: "",
            };
            if (w.id === "docker" && projects.loaded) {
                const attention = projects.projects.filter(
                    (p) => p.status === "partial",
                ).length;
                tab.count = `${projects.runningContainers}/${projects.totalContainers}`;
                tab.tone =
                    attention > 0
                        ? "warn"
                        : projects.runningContainers > 0
                          ? "ok"
                          : "off";
                tab.note = attention
                    ? `${attention} ${attention === 1 ? "project needs" : "projects need"} attention`
                    : projects.runningContainers > 0
                      ? "Everything is running"
                      : "Nothing is running";
            }
            if (w.id === "packages" && packages.loaded) {
                tab.count = String(packages.repos.length);
                tab.tone = packages.runningCount > 0 ? "ok" : null;
                tab.note =
                    packages.runningCount > 0
                        ? `${packages.runningCount} ${packages.runningCount === 1 ? "script" : "scripts"} running`
                        : "";
            }
            if (w.id === "git" && git.loaded) {
                tab.count = String(git.repos.length);
                const attention = git.counts.problems;
                tab.tone =
                    attention > 0 ? "warn" : git.changed > 0 ? "warn" : null;
                tab.note = attention
                    ? `${attention} ${attention === 1 ? "repository needs" : "repositories need"} attention`
                    : git.changed
                      ? `${git.changed} ${git.changed === 1 ? "repository has" : "repositories have"} changes`
                      : "";
            }
            return tab;
        }),
    );

    return { currentId, tabs };
});
