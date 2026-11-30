import type { ProjectDetail, ProjectSummary } from "@/api/types";

import { type Tone, containerTone, projectTone, serviceTone } from "./status";

export interface MatchParts {
    pre: string;
    hit: string;
    post: string;
}

/** Splits `text` around the first case-insensitive occurrence of `query`. */
export function matchParts(text: string, query: string): MatchParts | null {
    const q = query.trim().toLowerCase();
    if (!q) return null;
    const lower = text.toLowerCase();
    // a few characters change length when lowercased; positions would then be wrong
    if (lower.length !== text.length) return null;
    const i = lower.indexOf(q);
    if (i < 0) return null;
    return {
        pre: text.slice(0, i),
        hit: text.slice(i, i + q.length),
        post: text.slice(i + q.length),
    };
}

/** Lower is better: exact, then prefix, then start of a word, then anywhere. */
function rank(text: string, query: string): number {
    const t = text.toLowerCase();
    const q = query.trim().toLowerCase();
    if (t === q) return 0;
    if (t.startsWith(q)) return 1;
    const i = t.indexOf(q);
    return /[\s\-_./]/.test(t[i - 1] ?? "") ? 2 : 3;
}

export type SearchGroupTitle = "Projects" | "Services" | "Containers";

export interface SearchItem {
    /** unique within one result list */
    key: string;
    group: SearchGroupTitle;
    title: string;
    parts: MatchParts;
    /** where it lives, e.g. "laravel-erp › queue" */
    crumb: string;
    tone: Tone;
    /** names of services and containers are shown in the mono font */
    mono: boolean;
    to: string;
}

export interface SearchGroup {
    title: SearchGroupTitle;
    /** how many matched in total (items may be capped) */
    count: number;
    items: SearchItem[];
}

export const GROUP_LIMIT = 30;

interface Hit {
    item: SearchItem;
    rank: number;
}

/**
 * Searches project, service and container names. Services and containers come from
 * `details`, which only holds the projects whose detail was loaded, so the caller
 * loads the rest while the user types.
 */
export function buildResults(
    query: string,
    projects: ProjectSummary[],
    details: Record<string, ProjectDetail | undefined>,
    short: (path: string) => string,
    /** a project's name as shown next to its services; adds the folder when two projects share a name */
    label: (p: ProjectSummary) => string = (p) => p.name,
): SearchGroup[] {
    if (!query.trim()) return [];
    const found: Record<SearchGroupTitle, Hit[]> = {
        Projects: [],
        Services: [],
        Containers: [],
    };
    const add = (group: SearchGroupTitle, hit: Omit<SearchItem, "group">) => {
        const parts = matchParts(hit.title, query);
        if (!parts) return;
        found[group].push({
            item: { ...hit, group, parts },
            rank: rank(hit.title, query),
        });
    };

    for (const p of projects) {
        add("Projects", {
            key: `p/${p.id}`,
            title: p.name,
            parts: { pre: "", hit: "", post: "" },
            // the full folder tells two projects with the same name apart
            crumb: short(p.dir),
            tone: projectTone(p.status),
            mono: false,
            to: `/projects/${p.id}`,
        });
        for (const s of details[p.id]?.services ?? []) {
            const to = `/projects/${p.id}/services?service=${encodeURIComponent(s.name)}`;
            add("Services", {
                key: `s/${p.id}/${s.name}`,
                title: s.name,
                parts: { pre: "", hit: "", post: "" },
                crumb: label(p),
                tone: serviceTone(s.status),
                mono: true,
                to,
            });
            for (const c of s.containers) {
                add("Containers", {
                    key: `c/${p.id}/${c.id}`,
                    title: c.name,
                    parts: { pre: "", hit: "", post: "" },
                    crumb: `${label(p)} › ${s.name}`,
                    tone: containerTone(c),
                    mono: true,
                    to,
                });
            }
        }
    }

    const order: SearchGroupTitle[] = ["Projects", "Services", "Containers"];
    return order
        .filter((g) => found[g].length)
        .map((g) => {
            const sorted = found[g].sort(
                (a, b) =>
                    a.rank - b.rank ||
                    a.item.title.localeCompare(b.item.title) ||
                    a.item.crumb.localeCompare(b.item.crumb),
            );
            return {
                title: g,
                count: sorted.length,
                items: sorted.slice(0, GROUP_LIMIT).map((h) => h.item),
            };
        });
}
