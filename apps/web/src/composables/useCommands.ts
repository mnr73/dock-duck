import { type ComputedRef, computed } from "vue";

import { useRoute, useRouter } from "vue-router";

import {
    IconAbout,
    IconBuild,
    IconCompose,
    IconContext,
    IconEnv,
    IconFolder,
    IconGit,
    IconLogs,
    IconPackages,
    IconPlay,
    IconPorts,
    IconProjects,
    IconPull,
    IconRefresh,
    IconRegistry,
    IconRestart,
    IconSettings,
    IconStop,
    IconTerminal,
    IconThemeDark,
    IconThemeLight,
    IconThemeSystem,
} from "@/icons";

import type { Command } from "@/features/palette/types";

import { useGitStore } from "@/stores/git";
import { useJobsStore } from "@/stores/jobs";
import { usePackagesStore } from "@/stores/packages";
import { useProjectsStore } from "@/stores/projects";
import { useSystemStore } from "@/stores/system";
import { flattenScripts } from "@/utils/packages";

import { usePackageActions } from "./usePackageActions";
import { useTheme } from "./useTheme";

/**
 * Everything the palette can do, built from the current state: pages, every
 * project, the open project's tabs and safe actions, the repositories and scripts
 * of the Packages workspace (when it is on), and the theme.
 *
 * `down` is deliberately absent: removing containers goes through its own dialog
 * (and, for volumes, a typed confirmation), never a keystroke away.
 */
export function useCommands(): ComputedRef<Command[]> {
    const router = useRouter();
    const route = useRoute();
    const projects = useProjectsStore();
    const jobs = useJobsStore();
    const system = useSystemStore();
    const theme = useTheme();
    const packages = usePackagesStore();
    const git = useGitStore();
    const pkgActions = usePackageActions();

    return computed<Command[]>(() => {
        const go = (to: string) => () => void router.push(to);
        const out: Command[] = [
            {
                id: "go-home",
                title: "Projects",
                group: "Go to",
                icon: IconProjects,
                run: go("/"),
            },
            {
                id: "go-packages",
                title: "Packages",
                group: "Go to",
                icon: IconPackages,
                keywords: ["scripts", "repositories", "npm", "composer"],
                run: go("/packages"),
            },
            {
                id: "go-git",
                title: "Git",
                group: "Go to",
                icon: IconGit,
                keywords: ["repositories", "branches", "commits", "status"],
                run: go("/git"),
            },
            {
                id: "go-contexts",
                title: "Docker contexts",
                group: "Go to",
                icon: IconContext,
                keywords: ["engine", "server"],
                run: go("/contexts"),
            },
            {
                id: "go-roots",
                title: "Root directories",
                group: "Go to",
                icon: IconFolder,
                keywords: ["folders", "scan", "add"],
                run: go("/roots"),
            },
            {
                id: "go-ports",
                title: "Ports in use",
                group: "Go to",
                icon: IconPorts,
                keywords: ["listening", "published"],
                run: go("/ports"),
            },
            {
                id: "go-registries",
                title: "Registries",
                group: "Go to",
                icon: IconRegistry,
                keywords: ["docker login", "hub", "sign in"],
                run: go("/registries"),
            },
            {
                id: "go-about",
                title: "About DockDuck",
                group: "Go to",
                icon: IconAbout,
                keywords: [
                    "version",
                    "github",
                    "repository",
                    "license",
                    "update",
                ],
                run: go("/about"),
            },
            {
                id: "go-settings",
                title: "Settings",
                group: "Go to",
                icon: IconSettings,
                keywords: ["preferences", "password", "theme"],
                run: go("/settings"),
            },
        ];

        const id = typeof route.params.id === "string" ? route.params.id : "";
        const current = projects.projects.find((p) => p.id === id);
        if (current) {
            const base = `/projects/${current.id}`;
            const tabs: [string, string, typeof IconProjects, string][] = [
                ["services", "Services", IconProjects, base],
                ["compose", "Compose file", IconCompose, `${base}/compose`],
                ["env", "Environment (.env)", IconEnv, `${base}/env`],
                ["logs", "Logs", IconLogs, `${base}/logs`],
                ["terminal", "Terminal", IconTerminal, `${base}/terminal`],
            ];
            for (const [key, title, icon, to] of tabs)
                out.push({
                    id: `tab-${key}`,
                    title: `${current.name}: ${title}`,
                    group: "This project",
                    icon,
                    keywords: [key],
                    run: go(to),
                });

            const act = (action: string) => () =>
                void jobs.run({
                    projectId: current.id,
                    projectName: current.name,
                    action,
                });
            const actions: [string, string, typeof IconPlay][] = [
                ["up", "Up", IconPlay],
                ["restart", "Restart", IconRestart],
                ["stop", "Stop", IconStop],
                ["pull", "Pull images", IconPull],
            ];
            for (const [a, label, icon] of actions)
                out.push({
                    id: `act-${a}`,
                    title: `${label} ${current.name}`,
                    group: "This project",
                    icon,
                    keywords: [a],
                    run: act(a),
                });
            out.push({
                id: "act-build",
                title: `Build ${current.name}…`,
                group: "This project",
                icon: IconBuild,
                keywords: ["build"],
                run: go(base),
            });
        }

        for (const p of projects.projects) {
            out.push({
                id: `project-${p.id}`,
                title: p.name,
                hint: system.short(p.dir),
                group: "Projects",
                icon: IconProjects,
                keywords: [p.dir],
                run: go(`/projects/${p.id}`),
            });
        }

        // Packages: running scripts first (to stop them), then repositories, then scripts
        for (const s of packages.running)
            out.push({
                id: `pkg-stop-${s.id}`,
                title: `Stop ${s.title || s.display}`,
                hint: packages.repos.find((r) => r.id === s.repo)?.name,
                group: "Running scripts",
                icon: IconStop,
                keywords: [s.script ?? "", "stop", "kill"],
                run: () => void pkgActions.stop(s.id),
            });
        for (const r of packages.repos)
            out.push({
                id: `repo-${r.id}`,
                title: r.name,
                hint: system.short(r.dir),
                group: "Repositories",
                icon: IconPackages,
                keywords: [r.dir, ...r.tools],
                run: go(`/packages/${r.id}`),
            });
        for (const f of flattenScripts(packages.repos)) {
            if (!f.script.runnable || !f.tool.installed) continue;
            if (packages.isRunning(f.ref)) continue; // listed above, as Stop
            const where =
                f.unit.rel === "."
                    ? f.repo.name
                    : `${f.repo.name} · ${f.unit.rel}`;
            out.push({
                id: `script-${f.ref.repo}/${f.ref.pkg}/${f.ref.tool}/${f.ref.script}`,
                title: `Run ${f.script.label || f.script.name}`,
                hint: `${where} › ${f.tool.label}`,
                group: "Scripts",
                icon: IconPlay,
                keywords: [
                    f.script.name,
                    f.repo.name,
                    f.tool.label,
                    f.script.command,
                ],
                run: () => void pkgActions.run(f.ref, true),
            });
        }

        for (const r of git.repos)
            out.push({
                id: `git-${r.id}`,
                title: `${r.name}: git`,
                hint: r.detached ? r.head : r.branch,
                group: "Git repositories",
                icon: IconGit,
                keywords: [r.dir, r.branch, "git"],
                run: go(`/git/${r.id}`),
            });
        for (const r of git.repos)
            out.push({
                id: `git-history-${r.id}`,
                title: `${r.name}: history`,
                hint: "commit graph",
                group: "Git repositories",
                icon: IconGit,
                keywords: [r.dir, "log", "graph", "commits", "git"],
                run: go(`/git/${r.id}?tab=history`),
            });
        for (const r of git.repos) {
            out.push({
                id: `git-files-${r.id}`,
                title: `${r.name}: files`,
                hint: "blame and file history",
                group: "Git repositories",
                icon: IconGit,
                keywords: [r.dir, "blame", "file", "history", "who", "git"],
                run: go(`/git/${r.id}?tab=files`),
            });
            out.push({
                id: `git-activity-${r.id}`,
                title: `${r.name}: activity`,
                hint: "commits per week, contributors, tags",
                group: "Git repositories",
                icon: IconGit,
                keywords: [
                    r.dir,
                    "contributors",
                    "authors",
                    "tags",
                    "releases",
                    "git",
                ],
                run: go(`/git/${r.id}?tab=activity`),
            });
        }

        out.push({
            id: "rescan",
            title: "Rescan roots",
            group: "Actions",
            icon: IconRefresh,
            keywords: ["refresh", "discover"],
            run: () => void projects.rescan(),
        });
        for (const [value, label, icon] of [
            ["auto", "System", IconThemeSystem],
            ["light", "Light", IconThemeLight],
            ["dark", "Dark", IconThemeDark],
        ] as const)
            out.push({
                id: `theme-${value}`,
                title: `Theme: ${label}`,
                group: "Appearance",
                icon,
                keywords: ["color", "dark mode", "light mode"],
                run: () => (theme.value = value),
            });
        return out;
    });
}
