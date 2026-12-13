import type {
    PackageRepo,
    PackageScript,
    PackageTool,
    PackageUnit,
    TerminalInfo,
} from "@/api/types";

import {
    type MatchParts,
    PATH_RANK,
    folderHit,
    matchParts,
    plain,
} from "./search";

/** The colour a tool gets in chips, group headers and the sidebar (from the design). */
export const TOOL_COLORS: Record<string, string> = {
    npm: "#E8C547",
    composer: "#8892BF",
    artisan: "#FF6B5B",
    python: "#4B8BBE",
    flutter: "#54C5F8",
    dart: "#54C5F8",
    cargo: "#DE7A4A",
    go: "#5EC4F0",
    make: "#A1A1A1",
};

export const toolColor = (id: string): string => TOOL_COLORS[id] ?? "#A1A1A1";

/** Identifies one runnable thing: what `run` sends and what a running session is matched by. */
export interface ScriptRef {
    repo: string;
    pkg: string;
    tool: string;
    script: string;
}

export const refKey = (r: ScriptRef): string =>
    `${r.repo}/${r.pkg}/${r.tool}/${r.script}`;

/** The key of a script session, `null` for a container shell. */
export function sessionKey(s: TerminalInfo): string | null {
    if (s.kind !== "script" || !s.repo || !s.package || !s.tool || !s.script)
        return null;
    return refKey({
        repo: s.repo,
        pkg: s.package,
        tool: s.tool,
        script: s.script,
    });
}

/** Where a script is shown, as a route. */
export const scriptRoute = (repo: string, script?: ScriptRef): string =>
    script
        ? `/packages/${repo}?tool=${encodeURIComponent(script.tool)}&package=${encodeURIComponent(script.pkg)}&script=${encodeURIComponent(script.script)}`
        : `/packages/${repo}`;

/** What a finished script says in the list: "✓ ok", "✗ exit 1", "stopped". */
export function resultLabel(s: TerminalInfo): {
    text: string;
    tone: "ok" | "err" | "warn";
} {
    if (s.state === "running") return { text: "running", tone: "ok" };
    const code = s.exit_code;
    if (code === 0) return { text: "✓ done", tone: "ok" };
    // Ctrl+C from Stop: 130 (SIGINT), 143 (SIGTERM), 137 (SIGKILL)
    if (code === 130 || code === 143 || code === 137)
        return { text: "stopped", tone: "warn" };
    return { text: `✗ exit ${code ?? "?"}`, tone: "err" };
}

/** Whether a Run button can be used, and the reason when it cannot. */
export function runBlock(
    tool: PackageTool,
    script: PackageScript,
): string | null {
    if (!tool.installed) return `${tool.bin} is not installed`;
    if (!script.runnable) return "DockDuck cannot run this one";
    return null;
}

export interface FlatScript {
    ref: ScriptRef;
    repo: PackageRepo;
    unit: PackageUnit;
    tool: PackageTool;
    script: PackageScript;
}

/** Every script of every repository, in scan order. */
export function flattenScripts(repos: PackageRepo[]): FlatScript[] {
    const out: FlatScript[] = [];
    for (const repo of repos)
        for (const unit of repo.packages)
            for (const tool of unit.tools)
                for (const script of tool.scripts)
                    out.push({
                        ref: {
                            repo: repo.id,
                            pkg: unit.id,
                            tool: tool.id,
                            script: script.name,
                        },
                        repo,
                        unit,
                        tool,
                        script,
                    });
    return out;
}

export type PackageGroupTitle = "Repositories" | "Scripts";

export interface PackageHit {
    key: string;
    group: PackageGroupTitle;
    title: string;
    parts: MatchParts;
    /** "laravel-erp › pnpm", or the folder for a repository */
    crumb: string;
    /** set when the match is in the folder (crumb), not in the name */
    crumbParts?: MatchParts;
    to: string;
    /** scripts only: what Run/Stop acts on */
    script?: FlatScript;
    color: string;
}

export interface PackageHitGroup {
    title: PackageGroupTitle;
    count: number;
    items: PackageHit[];
}

export const PACKAGE_GROUP_LIMIT = 30;

/** Lower is better: exact, prefix, word start, anywhere. */
function rank(text: string, q: string): number {
    const t = text.toLowerCase();
    if (t === q) return 0;
    if (t.startsWith(q)) return 1;
    const i = t.indexOf(q);
    return /[\s\-_./:]/.test(t[i - 1] ?? "") ? 2 : 3;
}

/**
 * Searches repository names and script names (and a script's label, so "build apk"
 * finds the Flutter task). `tool` narrows to one toolchain, like the chips.
 */
export function searchPackages(
    query: string,
    repos: PackageRepo[],
    short: (path: string) => string,
    tool: string | null = null,
): PackageHitGroup[] {
    const q = query.trim().toLowerCase();
    if (!q) return [];
    const repoHits: { hit: PackageHit; rank: number }[] = [];
    const scriptHits: { hit: PackageHit; rank: number }[] = [];

    for (const repo of repos) {
        if (tool && !repo.tools.includes(tool)) continue;
        const dir = short(repo.dir);
        const parts = matchParts(repo.name, query);
        const inDir = parts ? null : matchParts(dir, query);
        if (inDir)
            // the folder matched ("mnrt" finds back in ~/prj/mnrtech/back): after the names
            repoHits.push({
                rank: PATH_RANK + rank(dir, q),
                hit: {
                    key: `r/${repo.id}`,
                    group: "Repositories",
                    title: repo.name,
                    parts: plain(repo.name),
                    crumb: dir,
                    crumbParts: inDir,
                    to: scriptRoute(repo.id),
                    color: "",
                },
            });
        if (parts)
            repoHits.push({
                rank: rank(repo.name, q),
                hit: {
                    key: `r/${repo.id}`,
                    group: "Repositories",
                    title: repo.name,
                    parts,
                    crumb: dir,
                    to: scriptRoute(repo.id),
                    color: "",
                },
            });
    }
    for (const f of flattenScripts(repos)) {
        if (tool && f.tool.id !== tool) continue;
        const text = f.script.label || f.script.name;
        const parts = matchParts(text, query);
        const crumb = `${f.repo.name}${f.unit.rel === "." ? "" : ` · ${f.unit.rel}`} › ${f.tool.label}`;
        // the name, else the repository's folder (shown after the crumb)
        let inDir: MatchParts | null = null;
        let crumbText = crumb;
        if (!parts) {
            const h = folderHit(crumb, short(f.repo.dir), query);
            if (!h) continue;
            crumbText = h.crumb;
            inDir = h.crumbParts;
        }
        scriptHits.push({
            rank: parts
                ? rank(text, q)
                : PATH_RANK + rank(short(f.repo.dir), q),
            hit: {
                key: `s/${refKey(f.ref)}`,
                group: "Scripts",
                title: text,
                parts: parts ?? plain(text),
                crumb: crumbText,
                ...(inDir ? { crumbParts: inDir } : {}),
                to: scriptRoute(f.repo.id, f.ref),
                script: f,
                color: toolColor(f.tool.id),
            },
        });
    }

    const byRank = (a: { rank: number; hit: PackageHit }, b: typeof a) =>
        a.rank - b.rank || a.hit.title.localeCompare(b.hit.title);
    const make = (
        title: PackageGroupTitle,
        list: { rank: number; hit: PackageHit }[],
    ): PackageHitGroup[] =>
        list.length
            ? [
                  {
                      title,
                      count: list.length,
                      items: list
                          .sort(byRank)
                          .slice(0, PACKAGE_GROUP_LIMIT)
                          .map((h) => h.hit),
                  },
              ]
            : [];
    return [...make("Repositories", repoHits), ...make("Scripts", scriptHits)];
}

/** How many repositories have each tool, in a stable order, for the filter chips. */
export function toolChips(
    counts: Record<string, number>,
): { id: string; n: number }[] {
    return Object.entries(counts)
        .filter(([, n]) => n > 0)
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([id, n]) => ({ id, n }));
}

/** "node 24.21 · npm 11.19" for the status bar: only the programs that were found. */
export function toolchainSummary(
    list: { bin: string; installed: boolean; version?: string }[],
    want: string[] = ["node", "npm", "pnpm", "php", "composer", "cargo", "go"],
): string {
    return want
        .map((b) => list.find((t) => t.bin === b && t.installed))
        .filter((t): t is NonNullable<typeof t> => !!t)
        .map((t) => (t.version ? `${t.bin} ${shortVersion(t.version)}` : t.bin))
        .join(" · ");
}

/** "24.21.0" → "24.21" */
export const shortVersion = (v: string): string =>
    v.split(".").slice(0, 2).join(".");

/** "12m", "3h", "2d": how long ago, for the result column. */
export function sinceLabel(from: string | Date, now: Date): string {
    const secs = Math.max(
        0,
        Math.round((now.getTime() - new Date(from).getTime()) / 1000),
    );
    if (secs < 60) return `${secs}s`;
    const mins = Math.floor(secs / 60);
    if (mins < 60) return `${mins}m`;
    const hours = Math.floor(mins / 60);
    if (hours < 48) return `${hours}h`;
    return `${Math.floor(hours / 24)}d`;
}

/** A script that has been running this long asks before Stop. */
export const LONG_RUN_SECONDS = 60;

export function isLongRunning(s: TerminalInfo, now: Date): boolean {
    return (
        s.state === "running" &&
        (now.getTime() - new Date(s.started).getTime()) / 1000 >=
            LONG_RUN_SECONDS
    );
}
