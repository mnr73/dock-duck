import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/client";
import type { PackagesView, TerminalInfo } from "@/api/types";

import { usePackagesStore } from "./packages";

const api = vi.hoisted(() => ({
    list: vi.fn(),
    rescan: vi.fn(),
    running: vi.fn(),
    run: vi.fn(),
    install: vi.fn(),
    stop: vi.fn(),
}));
vi.mock("@/api/packages", () => ({ packagesApi: api }));
vi.mock("@/api/terminals", () => ({
    terminalsApi: { close: vi.fn().mockResolvedValue(undefined) },
}));

const ref = { repo: "r1", pkg: "p1", tool: "npm", script: "dev" };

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
        display: "npm run dev",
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
        title: "npm run dev",
        ...over,
    };
}

const view: PackagesView = {
    repos: [
        {
            id: "r1",
            name: "app",
            dir: "/h/app",
            root: "/h",
            git: true,
            tools: ["npm"],
            script_count: 1,
            packages: [],
        },
        {
            id: "r2",
            name: "api",
            dir: "/o/api",
            root: "/o",
            git: false,
            tools: ["composer"],
            script_count: 0,
            packages: [],
        },
    ],
    tool_counts: { npm: 1, composer: 1 },
    toolchains: [],
    scanned_at: "2026-01-01T00:00:00Z",
    roots: 2,
    path_source: "shell",
};

beforeEach(() => {
    setActivePinia(createPinia());
    Object.values(api).forEach((f) => f.mockReset());
    api.running.mockResolvedValue([]);
});

describe("loading", () => {
    it("scans once and keeps the result until a rescan is asked for", async () => {
        api.list.mockResolvedValue(view);
        api.rescan.mockResolvedValue(view);
        const s = usePackagesStore();
        await s.load();
        await s.load();
        expect(api.list).toHaveBeenCalledTimes(1);
        expect(s.loaded).toBe(true);
        await s.rescan();
        expect(api.rescan).toHaveBeenCalledTimes(1);
    });

    it("turns a 403 packages_disabled into the disabled state, not an error", async () => {
        api.list.mockRejectedValue(
            new ApiError("packages_disabled", "off", 403),
        );
        const s = usePackagesStore();
        await s.load();
        expect(s.disabled).toBe(true);
        expect(s.error).toBe("");
        expect(s.loaded).toBe(false);
    });

    it("shows a real failure as an error", async () => {
        api.list.mockRejectedValue(new ApiError("scan_failed", "boom", 500));
        const s = usePackagesStore();
        await s.load();
        expect(s.disabled).toBe(false);
        expect(s.error).toBe("boom");
    });

    it("groups repositories by root and filters by toolchain", async () => {
        api.list.mockResolvedValue(view);
        const s = usePackagesStore();
        await s.load();
        expect(s.groups.map((g) => g.root)).toEqual(["/h", "/o"]);
        s.toolFilter = "composer";
        expect(s.groups.map((g) => g.repos[0]!.name)).toEqual(["api"]);
        s.toolFilter = "go";
        expect(s.groups).toEqual([]);
    });
});

describe("sessions", () => {
    it("prefers a running session over a newer finished one for the same script", async () => {
        api.list.mockResolvedValue(view);
        api.running.mockResolvedValue([
            session({ id: "old", state: "running" }),
            session({
                id: "new",
                state: "exited",
                exit_code: 1,
                started: "2026-01-01T11:00:00Z",
            }),
        ]);
        const s = usePackagesStore();
        await s.load();
        expect(s.sessionFor(ref)?.id).toBe("old");
        expect(s.isRunning(ref)).toBe(true);
        expect(s.runningByRepo).toEqual({ r1: 1 });
        expect(s.runningCount).toBe(1);
    });

    it("uses the newest finished session when nothing runs", async () => {
        api.list.mockResolvedValue(view);
        api.running.mockResolvedValue([
            session({ id: "a", state: "exited", exit_code: 0 }),
            session({
                id: "b",
                state: "exited",
                exit_code: 1,
                started: "2026-01-01T12:00:00Z",
            }),
        ]);
        const s = usePackagesStore();
        await s.load();
        expect(s.sessionFor(ref)?.id).toBe("b");
        expect(s.isRunning(ref)).toBe(false);
    });

    it("ignores container shells that share the list", async () => {
        api.list.mockResolvedValue(view);
        api.running.mockResolvedValue([session({ kind: "exec" })]);
        const s = usePackagesStore();
        await s.load();
        expect(s.sessionFor(ref)).toBeUndefined();
    });

    it("keeps script sessions of other repositories out of a repository's tabs", async () => {
        const s = usePackagesStore();
        s.sessions = [
            session({ id: "a" }),
            session({ id: "b", repo: "r2" }),
            session({ id: "c", kind: "exec" }),
        ];
        expect(s.tabsOf("r1").map((t) => t.id)).toEqual(["a"]);
    });
});

describe("turning the feature off", () => {
    it("forgets the scan, the sessions and the tabs, and shows the off screen", async () => {
        api.list.mockResolvedValue(view);
        api.running.mockResolvedValue([session()]);
        const s = usePackagesStore();
        await s.load();
        s.select("r1", "s1");
        expect(s.runningCount).toBe(1);
        s.reset();
        expect(s.loaded).toBe(false);
        expect(s.sessions).toEqual([]);
        expect(s.runningCount).toBe(0);
        expect(s.selected).toEqual({});
        expect(s.disabled).toBe(true);
        // turning it on again scans from scratch
        api.list.mockResolvedValue(view);
        await s.load(true);
        expect(s.disabled).toBe(false);
        expect(s.loaded).toBe(true);
    });
});

describe("run, stop and tabs", () => {
    it("run adds the session, brings its tab to the front and reopens a dismissed one", async () => {
        const s = usePackagesStore();
        // the user closed this script's tab earlier, after it finished
        s.sessions = [session({ state: "exited", exit_code: 0 })];
        await s.closeTab("s1");
        expect(s.tabsOf("r1")).toEqual([]);
        api.run.mockResolvedValue(session());
        const info = await s.run(ref);
        expect(info.id).toBe("s1");
        expect(s.selected.r1).toBe("s1");
        expect(s.tabsOf("r1").map((t) => t.id)).toEqual(["s1"]);
        expect(s.isRunning(ref)).toBe(true);
        expect(api.run).toHaveBeenCalledWith("r1", "p1", "npm", "dev");
    });

    it("marks the script busy only while the request is in flight", async () => {
        const s = usePackagesStore();
        let finish!: (v: TerminalInfo) => void;
        api.run.mockReturnValue(new Promise((r) => (finish = r)));
        const p = s.run(ref);
        expect(s.busy["r1/p1/npm/dev"]).toBe(true);
        finish(session());
        await p;
        expect(s.busy["r1/p1/npm/dev"]).toBe(false);
    });

    it("a refusal clears busy and, for already_running, refreshes to show the other run", async () => {
        const s = usePackagesStore();
        api.run.mockRejectedValue(
            new ApiError("already_running", "already running", 409),
        );
        api.running.mockResolvedValue([session({ id: "theirs" })]);
        await expect(s.run(ref)).rejects.toMatchObject({
            code: "already_running",
        });
        expect(s.busy["r1/p1/npm/dev"]).toBe(false);
        expect(s.sessionFor(ref)?.id).toBe("theirs");
    });

    it("stop asks the server and refreshes", async () => {
        const s = usePackagesStore();
        api.stop.mockResolvedValue(null);
        api.running.mockResolvedValue([
            session({ state: "exited", exit_code: 130 }),
        ]);
        await s.stop("s1");
        expect(api.stop).toHaveBeenCalledWith("s1");
        expect(s.isRunning(ref)).toBe(false);
    });

    it("closing a finished tab only hides it; closing a running one ends it", async () => {
        const s = usePackagesStore();
        s.sessions = [
            session({ id: "done", state: "exited", exit_code: 0 }),
            session({ id: "live" }),
        ];
        await s.closeTab("done");
        // hidden from the tabs, still listed (its result stays in the script row)
        expect(s.tabsOf("r1").map((t) => t.id)).toEqual(["live"]);
        expect(s.sessions.map((x) => x.id)).toContain("done");
        await s.closeTab("live");
        // a running one is ended and gone
        expect(s.sessions.map((x) => x.id)).toEqual(["done"]);
        expect(s.tabsOf("r1")).toEqual([]);
    });

    it("markExited records the exit code from the terminal socket", () => {
        const s = usePackagesStore();
        s.sessions = [session()];
        s.markExited("s1", 2);
        expect(s.sessions[0]).toMatchObject({ state: "exited", exit_code: 2 });
    });
});
