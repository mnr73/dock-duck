import { describe, expect, it } from "vitest";

import type { GitRepo } from "@/api/types";

import {
    FILTERS,
    badges,
    barParts,
    changeSummary,
    groupByRoot,
    initials,
    matchesRepo,
    noUpstream,
    refChips,
    repoTone,
    shortAgo,
    sortRepos,
} from "./git";

const now = new Date("2026-12-11T12:00:00Z");
const ago = (sec: number) => Math.floor(now.getTime() / 1000) - sec;

function repo(p: Partial<GitRepo> & { name: string }): GitRepo {
    return {
        id: p.name,
        dir: `/home/u/prj/${p.name}`,
        root: "/home/u/prj",
        branch: "main",
        detached: false,
        upstream: "origin/main",
        ahead: 0,
        behind: 0,
        base: "main",
        base_ahead: 0,
        base_behind: 0,
        staged: 0,
        modified: 0,
        untracked: 0,
        conflicts: 0,
        stashes: 0,
        branches: 1,
        branches_local_only: 0,
        last: {
            hash: "a".repeat(40),
            short: "aaaaaaa",
            subject: "x",
            author: "Milad Nazari",
            email: "",
            time: ago(3600),
        },
        ...p,
    };
}

const clean = repo({ name: "clean" });
const dirty = repo({ name: "dirty", modified: 2, untracked: 1 });
const ahead = repo({ name: "ahead", ahead: 3 });
const behind = repo({ name: "behind", behind: 4 });
const noup = repo({ name: "noup", upstream: undefined });
const detached = repo({
    name: "det",
    branch: "",
    detached: true,
    head: "a1f3c9e",
    upstream: undefined,
});
const rebasing = repo({
    name: "rb",
    detached: true,
    branch: "",
    conflicts: 1,
    progress: {
        kind: "rebase",
        step: 3,
        total: 7,
        branch: "feature/x",
        onto: "4be19c2",
    },
});
const notOwned = repo({
    name: "no",
    problem: "not_owned",
    last: undefined,
    upstream: undefined,
});
const gone = repo({
    name: "gone",
    upstream: "origin/topic",
    upstream_gone: true,
});
const all = [
    clean,
    dirty,
    ahead,
    behind,
    noup,
    detached,
    rebasing,
    notOwned,
    gone,
];

describe("one tone per state", () => {
    it("matches the worst badge", () => {
        expect(repoTone(clean)).toBeNull();
        expect(repoTone(ahead)).toBe("ok");
        expect(repoTone(behind)).toBe("info");
        expect(repoTone(dirty)).toBe("warn");
        expect(repoTone(detached)).toBe("warn");
        expect(repoTone(rebasing)).toBe("err"); // a conflict beats "rebasing"
        expect(repoTone(notOwned)).toBe("off");
        expect(repoTone(gone)).toBe("warn");
    });
    it("badges, most serious first, one case", () => {
        expect(badges(rebasing).map((b) => b.label)).toEqual([
            "rebasing 3/7",
            "1 conflict",
        ]);
        expect(badges(rebasing)[0]!.title).toBe(
            "Rebasing feature/x onto 4be19c2 — 3 of 7",
        );
        expect(badges(rebasing)[0]!.tone).toBe("err");
        expect(badges(detached).map((b) => b.label)).toEqual(["detached"]);
        expect(badges(notOwned)[0]!.label).toBe("not owned by you");
        expect(badges(repo({ name: "s", stashes: 2 }))[0]!.label).toBe(
            "2 stashes",
        );
        expect(badges(clean)).toEqual([]);
        for (const r of all)
            for (const b of badges(r))
                expect(b.label).toBe(b.label.toLowerCase());
    });
});

describe("filters", () => {
    const count = (id: string) =>
        all.filter(FILTERS.find((f) => f.id === id)!.test).length;
    it("count what the chips say", () => {
        expect(count("all")).toBe(9);
        expect(count("changed")).toBe(2); // dirty + rebasing (conflict)
        expect(count("push")).toBe(1);
        expect(count("pull")).toBe(1);
        expect(count("noup")).toBe(1); // a detached HEAD or an unreadable repo is not "no upstream"
        expect(count("problems")).toBe(3); // rebasing, not owned, upstream gone
    });
    it("no upstream only for a branch", () => {
        expect(noUpstream(noup)).toBe(true);
        expect(noUpstream(detached)).toBe(false);
        expect(noUpstream(notOwned)).toBe(false);
    });
});

describe("sort", () => {
    it("needs attention: problems, changes/detached, ahead/behind, no upstream, clean", () => {
        const order = sortRepos(all, "attention").map((r) => r.name);
        expect(order.slice(0, 3).sort()).toEqual(["gone", "no", "rb"]);
        expect(order.slice(3, 5).sort()).toEqual(["det", "dirty"]); // amber: changes or detached
        expect(order.slice(5, 7).sort()).toEqual(["ahead", "behind"]);
        expect(order.at(-2)).toBe("noup");
        expect(order.at(-1)).toBe("clean");
    });
    it("recent: newest commit first", () => {
        const a = repo({ name: "a", last: { ...clean.last!, time: ago(60) } });
        const b = repo({ name: "b", last: { ...clean.last!, time: ago(600) } });
        expect(sortRepos([b, a], "recent").map((r) => r.name)).toEqual([
            "a",
            "b",
        ]);
    });
    it("name and most changes", () => {
        expect(
            sortRepos([dirty, ahead, clean], "name").map((r) => r.name),
        ).toEqual(["ahead", "clean", "dirty"]);
        expect(sortRepos([clean, dirty], "changes")[0]!.name).toBe("dirty");
    });
});

describe("helpers", () => {
    it("groups by root keeping order", () => {
        const g = groupByRoot([
            repo({ name: "a", root: "/r1" }),
            repo({ name: "b", root: "/r2" }),
            repo({ name: "c", root: "/r1" }),
        ]);
        expect(g.map((x) => [x.root, x.repos.length])).toEqual([
            ["/r1", 2],
            ["/r2", 1],
        ]);
    });
    it("initials and time", () => {
        expect(initials("Milad Nazari")).toBe("MN");
        expect(initials("dependabot")).toBe("DE");
        expect(initials("")).toBe("?");
        expect(shortAgo(ago(30), now)).toBe("now");
        expect(shortAgo(ago(12 * 60), now)).toBe("12m ago");
        expect(shortAgo(ago(3 * 3600), now)).toBe("3h ago");
        expect(shortAgo(ago(2 * 86400), now)).toBe("2d ago");
        expect(shortAgo(ago(14 * 86400), now)).toBe("2w ago");
        expect(shortAgo(ago(60 * 86400), now)).toBe("2mo ago");
    });
    it("change bar", () => {
        expect(
            changeSummary(
                repo({ name: "x", staged: 2, modified: 5, untracked: 1 }),
            ),
        ).toBe("2 staged · 5 modified · 1 untracked");
        expect(changeSummary(clean)).toBe("Working tree clean");
        const p = barParts(repo({ name: "x", staged: 1, modified: 99 }));
        expect(p.staged).toBe(10); // a small part stays visible
        expect(p.modified).toBe(99);
    });
    it("search", () => {
        expect(matchesRepo(rebasing, "")).toBe(true);
        expect(
            matchesRepo(
                repo({ name: "erp-back", branch: "fix/invoice-rounding" }),
                "rounding",
            ),
        ).toBe(true);
        expect(matchesRepo(clean, "nothing-like-this")).toBe(false);
    });
});

describe("ref chips", () => {
    const L = (name: string) => ({ kind: "local" as const, name });
    const R = (name: string) => ({ kind: "remote" as const, name });
    it("HEAD and the current branch are one chip, in sync with its remote", () => {
        const r = refChips(
            [{ kind: "head", name: "HEAD" }, L("main"), R("origin/main")],
            "main",
        );
        expect(r.chips).toEqual([
            { kind: "head", name: "HEAD", synced: "origin/main" },
        ]);
    });
    it("a local branch and its remote twin are one chip; a lone remote stays", () => {
        const r = refChips(
            [L("develop"), R("origin/develop"), R("origin/feat/x")],
            "main",
        );
        expect(r.chips).toEqual([
            { kind: "local", name: "develop", synced: "origin/develop" },
            { kind: "remote", name: "origin/feat/x" },
        ]);
    });
    it("past the limit the rest are counted", () => {
        const r = refChips(
            [L("a"), L("b"), L("c"), L("d"), { kind: "tag", name: "v1" }],
            "",
            3,
        );
        expect(r.chips.map((c) => c.name)).toEqual(["a", "b", "c"]);
        expect(r.more).toEqual(["d", "v1"]);
    });
    it("a detached HEAD is its own chip", () => {
        const r = refChips([{ kind: "head", name: "HEAD" }, L("main")], "");
        expect(r.chips.map((c) => c.kind)).toEqual(["head", "local"]);
    });
});

it("a failed Fetch all shows as a badge", () => {
    const r = repo({
        name: "a",
        fetch_error: "Permission denied (publickey).",
    });
    expect(badges(r).map((b) => b.label)).toContain("fetch failed");
});
