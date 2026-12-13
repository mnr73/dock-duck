import { describe, expect, it } from "vitest";

import type { PackageRepo, TerminalInfo } from "@/api/types";

import {
    flattenScripts,
    isLongRunning,
    refKey,
    resultLabel,
    runBlock,
    scriptRoute,
    searchPackages,
    sessionKey,
    sinceLabel,
    toolChips,
    toolchainSummary,
} from "./packages";

function script(name: string, over: Record<string, unknown> = {}) {
    return { name, label: name, command: `x ${name}`, runnable: true, ...over };
}

const repos: PackageRepo[] = [
    {
        id: "r1",
        name: "laravel-erp",
        dir: "/h/laravel-erp",
        root: "/h",
        git: true,
        branch: "main",
        tools: ["artisan", "npm"],
        script_count: 4,
        packages: [
            {
                id: "p1",
                dir: "/h/laravel-erp",
                rel: ".",
                tools: [
                    {
                        id: "artisan",
                        label: "Artisan",
                        file: "artisan",
                        bin: "php",
                        installed: true,
                        scripts: [script("migrate"), script("queue:work")],
                    },
                    {
                        id: "npm",
                        label: "pnpm",
                        file: "package.json",
                        bin: "pnpm",
                        installed: false,
                        scripts: [script("dev"), script("build")],
                    },
                ],
            },
        ],
    },
    {
        id: "r2",
        name: "dock-duck",
        dir: "/h/dock-duck",
        root: "/h",
        git: true,
        tools: ["npm", "go"],
        script_count: 3,
        packages: [
            {
                id: "p2",
                dir: "/h/dock-duck/apps/web",
                rel: "apps/web",
                tools: [
                    {
                        id: "npm",
                        label: "pnpm",
                        file: "package.json",
                        bin: "pnpm",
                        installed: true,
                        scripts: [script("dev"), script("build:web")],
                    },
                ],
            },
            {
                id: "p3",
                dir: "/h/dock-duck/apps/server",
                rel: "apps/server",
                tools: [
                    {
                        id: "go",
                        label: "Go",
                        file: "go.mod",
                        bin: "go",
                        installed: true,
                        scripts: [script("test", { label: "test ./..." })],
                    },
                ],
            },
        ],
    },
];

const short = (p: string) => p.replace("/h", "~");

function session(over: Partial<TerminalInfo> = {}): TerminalInfo {
    return {
        id: "s1",
        project: "",
        project_name: "",
        service: "",
        container: "",
        user: "",
        shell: "",
        command: "",
        display: "pnpm run dev",
        cols: 80,
        rows: 24,
        started: "2026-01-01T10:00:00Z",
        state: "running",
        attached: false,
        kind: "script",
        repo: "r1",
        package: "p1",
        tool: "npm",
        script: "dev",
        ...over,
    };
}

describe("flattenScripts", () => {
    it("lists every script with the ids a run request needs", () => {
        const all = flattenScripts(repos);
        expect(all).toHaveLength(7);
        expect(all[0]!.ref).toEqual({
            repo: "r1",
            pkg: "p1",
            tool: "artisan",
            script: "migrate",
        });
        expect(refKey(all[2]!.ref)).toBe("r1/p1/npm/dev");
    });
});

describe("sessionKey", () => {
    it("matches the key of the script it runs", () => {
        expect(sessionKey(session())).toBe("r1/p1/npm/dev");
    });
    it("is null for a container shell and for an incomplete session", () => {
        expect(sessionKey(session({ kind: "exec" }))).toBeNull();
        expect(sessionKey(session({ kind: undefined }))).toBeNull();
        expect(sessionKey(session({ script: undefined }))).toBeNull();
    });
});

describe("searchPackages", () => {
    it("finds scripts by name and says where they live", () => {
        const g = searchPackages("dev", repos, short);
        const scripts = g.find((x) => x.title === "Scripts")!;
        expect(scripts.items.map((i) => i.crumb)).toEqual([
            "laravel-erp › pnpm",
            "dock-duck · apps/web › pnpm",
        ]);
        expect(scripts.items[0]!.parts).toEqual({
            pre: "",
            hit: "dev",
            post: "",
        });
        expect(scripts.items[0]!.script!.ref.script).toBe("dev");
    });
    it("finds repositories and lists them first", () => {
        const g = searchPackages("dock", repos, short);
        // its scripts come too: they live in ~/dock-duck
        expect(g.map((x) => x.title)).toEqual(["Repositories", "Scripts"]);
        expect(g[0]!.items[0]).toMatchObject({
            title: "dock-duck",
            crumb: "~/dock-duck",
            to: "/packages/r2",
        });
    });
    it("matches the label too, so 'test ./...' is found by 'test'", () => {
        const g = searchPackages("test", repos, short);
        expect(g[0]!.items[0]!.title).toBe("test ./...");
    });
    it("ranks an exact name before a prefix before the middle of a word", () => {
        const g = searchPackages("build", repos, short);
        expect(g[0]!.items.map((i) => i.title)).toEqual(["build", "build:web"]);
    });
    it("narrows to one toolchain", () => {
        const g = searchPackages("dev", repos, short, "go");
        expect(g).toEqual([]);
        const n = searchPackages("dev", repos, short, "npm");
        expect(n[0]!.count).toBe(2);
    });
    it("is case-insensitive and empty for an empty query", () => {
        expect(searchPackages("MIGRATE", repos, short)[0]!.count).toBe(1);
        expect(searchPackages("  ", repos, short)).toEqual([]);
        expect(searchPackages("zzz", repos, short)).toEqual([]);
    });
    it("caps a long list and still reports the total", () => {
        const many: PackageRepo = {
            ...repos[0]!,
            packages: [
                {
                    ...repos[0]!.packages[0]!,
                    tools: [
                        {
                            ...repos[0]!.packages[0]!.tools[1]!,
                            scripts: Array.from({ length: 80 }, (_, i) =>
                                script(`task-${i}`),
                            ),
                        },
                    ],
                },
            ],
        };
        const g = searchPackages("task", [many], short);
        expect(g[0]!.count).toBe(80);
        expect(g[0]!.items).toHaveLength(30);
    });
});

describe("runBlock", () => {
    const tool = repos[0]!.packages[0]!.tools;
    it("says why a script cannot start", () => {
        expect(runBlock(tool[1]!, tool[1]!.scripts[0]!)).toBe(
            "pnpm is not installed",
        );
        expect(
            runBlock(tool[0]!, { ...tool[0]!.scripts[0]!, runnable: false }),
        ).toMatch(/cannot run/);
        expect(runBlock(tool[0]!, tool[0]!.scripts[0]!)).toBeNull();
    });
});

describe("resultLabel", () => {
    it("tells success, a stop, a failure and a running script apart", () => {
        expect(resultLabel(session()).tone).toBe("ok");
        expect(resultLabel(session({ state: "exited", exit_code: 0 }))).toEqual(
            { text: "✓ done", tone: "ok" },
        );
        expect(
            resultLabel(session({ state: "exited", exit_code: 130 })),
        ).toEqual({ text: "stopped", tone: "warn" });
        expect(resultLabel(session({ state: "exited", exit_code: 1 }))).toEqual(
            { text: "✗ exit 1", tone: "err" },
        );
    });
});

describe("misc", () => {
    it("builds routes", () => {
        expect(scriptRoute("r1")).toBe("/packages/r1");
        expect(
            scriptRoute("r1", {
                repo: "r1",
                pkg: "p1",
                tool: "npm",
                script: "build:web",
            }),
        ).toBe("/packages/r1?tool=npm&package=p1&script=build%3Aweb");
    });
    it("orders and filters the chips", () => {
        expect(toolChips({ npm: 4, go: 1, make: 0 })).toEqual([
            { id: "go", n: 1 },
            { id: "npm", n: 4 },
        ]);
    });
    it("summarises the toolchains that exist", () => {
        expect(
            toolchainSummary([
                { bin: "node", installed: true, version: "24.21.0" },
                { bin: "pnpm", installed: false },
                { bin: "php", installed: true },
            ]),
        ).toBe("node 24.21 · php");
    });
    it("formats a duration", () => {
        const now = new Date("2026-01-01T12:00:00Z");
        expect(sinceLabel("2026-01-01T11:59:30Z", now)).toBe("30s");
        expect(sinceLabel("2026-01-01T11:48:00Z", now)).toBe("12m");
        expect(sinceLabel("2026-01-01T07:00:00Z", now)).toBe("5h");
        expect(sinceLabel("2025-12-29T12:00:00Z", now)).toBe("3d");
        expect(sinceLabel("2026-01-01T13:00:00Z", now)).toBe("0s");
    });
    it("asks before stopping only what has been running a while", () => {
        const now = new Date("2026-01-01T10:05:00Z");
        expect(isLongRunning(session(), now)).toBe(true);
        expect(
            isLongRunning(session({ started: "2026-01-01T10:04:30Z" }), now),
        ).toBe(false);
        expect(isLongRunning(session({ state: "exited" }), now)).toBe(false);
    });
});

describe("searchPackages matches folders too", () => {
    const inMnr: PackageRepo = {
        ...repos[0]!,
        id: "m",
        name: "back",
        dir: "/home/me/prj/mnrtech/back",
    };
    it("finds a repository and its scripts by a folder in the path, after names", () => {
        const g = searchPackages("mnrt", [inMnr], (p) =>
            p.replace("/home/me", "~"),
        );
        const r = g.find((x) => x.title === "Repositories")!.items[0]!;
        expect(r.title).toBe("back");
        expect(r.parts.hit).toBe("");
        expect(r.crumbParts).toEqual({
            pre: "~/prj/",
            hit: "mnrt",
            post: "ech/back",
        });
        const s = g.find((x) => x.title === "Scripts")!;
        expect(s.count).toBeGreaterThan(0);
        expect(s.items[0]!.crumb).toContain("mnrtech/back");
        expect(s.items[0]!.crumbParts!.hit).toBe("mnrt");
    });
    it("ranks name matches before folder matches", () => {
        const named: PackageRepo = { ...repos[1]!, id: "n", name: "mnrtech" };
        const g = searchPackages("mnrt", [inMnr, named], short);
        expect(g[0]!.items.map((i) => i.title)).toEqual(["mnrtech", "back"]);
    });
});
