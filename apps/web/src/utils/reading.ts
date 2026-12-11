import type { GitBlame, GitBlameCommit } from "@/api/types";

/**
 * Helpers for the GitLens-style reading views: blame blocks and their age colour,
 * the file finder's match, and the activity chart's labels.
 */

/** A run of consecutive lines last changed by the same commit. */
export interface BlameBlock {
    hash: string;
    /** first line, 1-based */
    start: number;
    /** number of lines */
    size: number;
    commit: GitBlameCommit;
}

const NOT_COMMITTED = /^0+$/;

export function isUncommitted(hash: string): boolean {
    return NOT_COMMITTED.test(hash);
}

/** Groups the lines of a blame into blocks (the gutter shows one label per block). */
export function blameBlocks(b: GitBlame): BlameBlock[] {
    const out: BlameBlock[] = [];
    b.lines.forEach((l, i) => {
        const last = out.at(-1);
        if (last && last.hash === l.hash && last.start + last.size === i + 1) {
            last.size++;
            return;
        }
        const commit = b.commits[l.hash] ?? {
            hash: l.hash,
            author: "",
            email: "",
            time: 0,
            subject: "",
        };
        out.push({ hash: l.hash, start: i + 1, size: 1, commit });
    });
    return out;
}

/**
 * Age of a commit on a 0..9 scale relative to the file: 0 = the newest commit of the
 * file, 9 = the oldest. Uses the rank among the file's distinct commit times, not a
 * linear time scale, so one ancient commit does not make every other line look new.
 */
export function ageScale(b: GitBlame): (hash: string) => number {
    const times = [
        ...new Set(
            Object.values(b.commits)
                .filter((c) => !isUncommitted(c.hash))
                .map((c) => c.time),
        ),
    ].sort((x, y) => y - x);
    const rank = new Map(times.map((t, i) => [t, i]));
    const n = times.length;
    return (hash: string) => {
        const c = b.commits[hash];
        if (!c || isUncommitted(hash)) return 0;
        if (n <= 1) return 0;
        return Math.round(((rank.get(c.time) ?? 0) / (n - 1)) * 9);
    };
}

/**
 * Fuzzy match for the file finder: every character of q in order, case-insensitive.
 * Returns a score (higher is better) or -1. Matches in the file name, at word starts
 * and in a row score higher; shorter paths win ties.
 */
export function fuzzyScore(path: string, q: string): number {
    if (!q) return 0;
    const p = path.toLowerCase();
    const s = q.toLowerCase().replace(/\s+/g, "");
    const nameStart = p.lastIndexOf("/") + 1;
    let score = 0;
    let at = -1;
    let run = 0;
    for (const ch of s) {
        const i = p.indexOf(ch, at + 1);
        if (i < 0) return -1;
        run = i === at + 1 ? run + 1 : 0;
        score += 1 + run * 2;
        if (i >= nameStart) score += 2;
        if (i === 0 || "/._- ".includes(p[i - 1]!)) score += 3;
        at = i;
    }
    // the whole query inside the file name
    if (p.slice(nameStart).includes(s)) score += 10;
    return score * 1000 - path.length;
}

/** The best `limit` files for q, best first. */
export function findFiles(files: string[], q: string, limit = 200): string[] {
    const query = q.trim();
    if (!query) return files.slice(0, limit);
    const scored: [number, string][] = [];
    for (const f of files) {
        const sc = fuzzyScore(f, query);
        if (sc >= 0) scored.push([sc, f]);
    }
    scored.sort((a, b) => b[0] - a[0] || a[1].localeCompare(b[1]));
    return scored.slice(0, limit).map(([, f]) => f);
}

/** "Mar 3" for the Monday that starts week i of an activity answer. */
export function weekLabel(since: number, i: number): string {
    const d = new Date((since + i * 7 * 86400) * 1000);
    return d.toLocaleDateString("en", {
        month: "short",
        day: "numeric",
        timeZone: "UTC",
    });
}

export const WEEKDAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

/** Splits a path into its folder (with the trailing slash) and its file name. */
export function splitPath(path: string): { dir: string; name: string } {
    const i = path.lastIndexOf("/");
    return { dir: path.slice(0, i + 1), name: path.slice(i + 1) };
}
