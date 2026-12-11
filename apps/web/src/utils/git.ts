import type { GitRepo } from "@/api/types";

/**
 * The Git overview's logic: what a repository's state is, how it is coloured, and
 * how the list is filtered, sorted and grouped. One state has one colour everywhere
 * (sidebar dot, row badge, filter), which the design mixed up.
 */

/** Colour family: green ahead/added, blue behind, amber attention, red conflict, grey quiet. */
export type GitTone = "ok" | "info" | "warn" | "err" | "off";

export interface GitBadge {
    label: string;
    tone: GitTone;
    /** longer text for the tooltip */
    title: string;
}

export const changeCount = (r: GitRepo): number =>
    r.staged + r.modified + r.untracked + r.conflicts;

/** No upstream on a branch (a detached HEAD has no branch to track). */
export const noUpstream = (r: GitRepo): boolean =>
    !r.problem && !r.detached && !!r.branch && !r.upstream;

/** Something stopped half-way, or git cannot read it: the user has to act. */
export const hasProblem = (r: GitRepo): boolean =>
    !!r.problem || !!r.progress || r.conflicts > 0 || !!r.upstream_gone;

/** The badges of the "state" column, most serious first. */
export function badges(r: GitRepo): GitBadge[] {
    const out: GitBadge[] = [];
    if (r.problem === "not_owned")
        out.push({
            label: "not owned by you",
            tone: "off",
            title: "Git refuses this repository: it belongs to another user",
        });
    else if (r.problem === "timeout")
        out.push({
            label: "too slow",
            tone: "err",
            title: "git took too long to read it",
        });
    else if (r.problem)
        out.push({
            label: "unreadable",
            tone: "err",
            title: "git could not read this repository",
        });
    const p = r.progress;
    if (p) {
        const steps = p.step && p.total ? ` ${p.step}/${p.total}` : "";
        const label =
            p.kind === "rebase"
                ? `rebasing${steps}`
                : p.kind === "am"
                  ? "applying patches"
                  : `${p.kind} in progress`;
        out.push({
            label,
            tone: r.conflicts ? "err" : "warn",
            title:
                p.kind === "rebase" && p.branch
                    ? `Rebasing ${p.branch}${p.onto ? ` onto ${p.onto}` : ""}${steps ? ` — ${p.step} of ${p.total}` : ""}`
                    : label,
        });
    }
    if (r.conflicts)
        out.push({
            label:
                r.conflicts === 1 ? "1 conflict" : `${r.conflicts} conflicts`,
            tone: "err",
            title: "Files with merge conflicts",
        });
    if (r.detached && !p)
        out.push({
            label: "detached",
            tone: "warn",
            title: `HEAD is detached at ${r.head ?? "a commit"}`,
        });
    if (r.fetch_error)
        out.push({
            label: "fetch failed",
            tone: "err",
            title: `The last Fetch all failed: ${r.fetch_error}`,
        });
    if (r.upstream_gone)
        out.push({
            label: "upstream gone",
            tone: "warn",
            title: `${r.upstream} no longer exists on the remote`,
        });
    if (r.stashes)
        out.push({
            label: r.stashes === 1 ? "1 stash" : `${r.stashes} stashes`,
            tone: "off",
            title: "Saved stashes",
        });
    return out;
}

/** The one tone of a repository: its sidebar dot and the colour of its worst badge. */
export function repoTone(r: GitRepo): GitTone | null {
    if (r.problem === "not_owned") return "off";
    if (r.problem || r.conflicts) return "err";
    if (r.progress || r.detached || r.upstream_gone || changeCount(r))
        return "warn";
    if (r.behind) return "info";
    if (r.ahead) return "ok";
    return null;
}

export const TONE_TEXT: Record<GitTone, string> = {
    ok: "text-ok-fg",
    info: "text-info-fg",
    warn: "text-warn-fg",
    err: "text-err-fg",
    off: "text-muted",
};

export type GitFilter =
    "all" | "changed" | "push" | "pull" | "noup" | "problems";

export const FILTERS: {
    id: GitFilter;
    label: string;
    test: (r: GitRepo) => boolean;
}[] = [
    { id: "all", label: "All", test: () => true },
    { id: "changed", label: "Changed", test: (r) => changeCount(r) > 0 },
    { id: "push", label: "To push", test: (r) => r.ahead > 0 },
    { id: "pull", label: "To pull", test: (r) => r.behind > 0 },
    { id: "noup", label: "No upstream", test: noUpstream },
    { id: "problems", label: "Problems", test: hasProblem },
];

export type GitSort = "attention" | "recent" | "name" | "changes";

export const SORTS: { id: GitSort; label: string }[] = [
    { id: "attention", label: "Needs attention" },
    { id: "recent", label: "Recent activity" },
    { id: "name", label: "Name" },
    { id: "changes", label: "Most changes" },
];

/** How urgent a repository is: problems, then changes, then to pull/push, then nothing. */
export function urgency(r: GitRepo): number {
    if (hasProblem(r)) return 0;
    if (changeCount(r) || r.detached) return 1; // amber, like their dot
    if (r.behind || r.ahead) return 2;
    if (noUpstream(r)) return 3;
    return 4;
}

const lastTime = (r: GitRepo) => r.last?.time ?? 0;

export function sortRepos(list: GitRepo[], sort: GitSort): GitRepo[] {
    const byName = (a: GitRepo, b: GitRepo) => a.name.localeCompare(b.name);
    const byRecent = (a: GitRepo, b: GitRepo) =>
        lastTime(b) - lastTime(a) || byName(a, b);
    const out = list.slice();
    switch (sort) {
        case "name":
            return out.sort(byName);
        case "recent":
            return out.sort(byRecent);
        case "changes":
            return out.sort(
                (a, b) => changeCount(b) - changeCount(a) || byRecent(a, b),
            );
        default:
            return out.sort(
                (a, b) => urgency(a) - urgency(b) || byRecent(a, b),
            );
    }
}

export interface RepoGroup {
    root: string;
    repos: GitRepo[];
}

/** Repositories grouped by root folder, in the order the roots first appear. */
export function groupByRoot(list: GitRepo[]): RepoGroup[] {
    const by = new Map<string, GitRepo[]>();
    for (const r of list) by.set(r.root, [...(by.get(r.root) ?? []), r]);
    return [...by.entries()].map(([root, repos]) => ({ root, repos }));
}

/** Two initials for an author avatar ("Milad Nazari" → "MN"). */
export function initials(name: string): string {
    const parts = name.trim().split(/\s+/).filter(Boolean);
    if (!parts.length) return "?";
    if (parts.length === 1) return parts[0]!.slice(0, 2).toUpperCase();
    return (parts[0]![0]! + parts[parts.length - 1]![0]!).toUpperCase();
}

/** A stable avatar hue per author, from a small palette that reads on dark and light. */
const AVATAR_HUES = [210, 275, 170, 15, 330, 45, 120, 190];
export function avatarHue(name: string): number {
    let h = 0;
    for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
    return AVATAR_HUES[h % AVATAR_HUES.length]!;
}

/** "3h ago", "2d ago", "1mo ago" (short, like the design). */
export function shortAgo(unixSeconds: number, now: Date): string {
    const s = Math.max(0, Math.floor(now.getTime() / 1000 - unixSeconds));
    if (s < 60) return "now";
    const m = Math.floor(s / 60);
    if (m < 60) return `${m}m ago`;
    const h = Math.floor(m / 60);
    if (h < 24) return `${h}h ago`;
    const d = Math.floor(h / 24);
    if (d < 7) return `${d}d ago`;
    if (d < 30) return `${Math.floor(d / 7)}w ago`;
    if (d < 365) return `${Math.floor(d / 30)}mo ago`;
    return `${Math.floor(d / 365)}y ago`;
}

/** Text of the change bar's tooltip. */
export function changeSummary(r: GitRepo): string {
    const parts: string[] = [];
    if (r.staged) parts.push(`${r.staged} staged`);
    if (r.modified) parts.push(`${r.modified} modified`);
    if (r.untracked) parts.push(`${r.untracked} untracked`);
    if (r.conflicts)
        parts.push(`${r.conflicts} conflict${r.conflicts > 1 ? "s" : ""}`);
    return parts.length ? parts.join(" · ") : "Working tree clean";
}

/** Width of each change-bar segment in percent; a non-zero part is at least 10 %. */
export function barParts(r: GitRepo): {
    staged: number;
    modified: number;
    untracked: number;
    conflicts: number;
} {
    const n = changeCount(r);
    const pct = (a: number) =>
        n ? Math.max(a ? 10 : 0, Math.round((a / n) * 100)) : 0;
    return {
        staged: pct(r.staged),
        modified: pct(r.modified),
        untracked: pct(r.untracked),
        conflicts: pct(r.conflicts),
    };
}

/** Matches the sidebar search: name, path, branch, upstream, base, last subject. */
export function matchesRepo(r: GitRepo, q: string): boolean {
    const t = q.trim().toLowerCase();
    if (!t) return true;
    return [
        r.name,
        r.dir,
        r.branch,
        r.upstream ?? "",
        r.head ?? "",
        r.last?.subject ?? "",
    ]
        .join("\n")
        .toLowerCase()
        .includes(t);
}

/** A ref chip of the history graph: a local branch and its remote twin become one. */
export interface RefChip {
    kind: "head" | "local" | "remote" | "tag";
    name: string;
    /** the remote branch at the same commit (shown as ⇄) */
    synced?: string;
}

/**
 * The chips of one commit: `HEAD` and the current branch are one chip, a local
 * branch and `origin/<same name>` at the same commit are one chip, and past `max`
 * the rest are only counted.
 */
export function refChips(
    refs: { kind: RefChip["kind"]; name: string }[],
    current: string,
    max = 3,
): { chips: RefChip[]; more: string[] } {
    const locals = new Set(
        refs.filter((r) => r.kind === "local").map((r) => r.name),
    );
    const synced = new Map<string, string>();
    for (const r of refs) {
        if (r.kind !== "remote") continue;
        const local = r.name.slice(r.name.indexOf("/") + 1);
        if (locals.has(local) && !synced.has(local)) synced.set(local, r.name);
    }
    const twins = new Set(synced.values());
    const head = refs.some((r) => r.kind === "head");
    const chips: RefChip[] = [];
    for (const r of refs) {
        if (r.kind === "remote" && twins.has(r.name)) continue;
        if (head && r.kind === "local" && r.name === current) continue;
        const chip: RefChip = { kind: r.kind, name: r.name };
        const twin =
            r.kind === "head"
                ? synced.get(current)
                : r.kind === "local"
                  ? synced.get(r.name)
                  : undefined;
        if (twin) chip.synced = twin;
        chips.push(chip);
    }
    return {
        chips: chips.slice(0, max),
        more: chips.slice(max).map((x) => x.name),
    };
}
