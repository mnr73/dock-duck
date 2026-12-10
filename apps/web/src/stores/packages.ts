import { computed, ref } from "vue";

import { useStorage } from "@vueuse/core";
import { defineStore } from "pinia";

import { ApiError, errorMessage } from "@/api/client";
import { packagesApi } from "@/api/packages";
import { terminalsApi } from "@/api/terminals";
import type { PackageRepo, PackagesView, TerminalInfo } from "@/api/types";
import { type ScriptRef, refKey, sessionKey } from "@/utils/packages";

/**
 * The Packages workspace: the last scan, the script sessions on the server and the
 * output tabs that are open. Sessions live on the server, so the tab bar and the
 * running badges come back after a reload; there is no event stream for them, so the
 * list is refreshed while the workspace is on screen.
 */
export const usePackagesStore = defineStore("packages", () => {
    const view = ref<PackagesView | null>(null);
    const loading = ref(false);
    const error = ref("");
    /** the server answered 403 packages_disabled: show the explanation, not an error */
    const disabled = ref(false);
    const sessions = ref<TerminalInfo[]>([]);
    /** session ids whose output tab the user closed; they stay in the list */
    const dismissed = useStorage<string[]>("dockduck.packages.dismissed", []);
    /** the tab in front, per repository */
    const selected = useStorage<Record<string, string>>(
        "dockduck.packages.selected",
        {},
    );
    const busy = ref<Record<string, boolean>>({});
    /** sidebar: the toolchain chip that is on ("" = all) and what is expanded */
    const toolFilter = ref("");
    const expandedRepos = useStorage<string[]>("dockduck.packages.repos", []);
    const expandedTools = useStorage<string[]>("dockduck.packages.tools", []);

    const repos = computed(() => view.value?.repos ?? []);
    const loaded = computed(() => view.value !== null);

    function fail(e: unknown): boolean {
        if (e instanceof ApiError && e.code === "packages_disabled") {
            disabled.value = true;
            view.value = null;
            sessions.value = [];
            error.value = "";
            return true;
        }
        error.value = errorMessage(e);
        return false;
    }

    async function load(force = false) {
        if (loading.value) return;
        if (view.value && !force) return;
        loading.value = true;
        try {
            view.value = force
                ? await packagesApi.rescan()
                : await packagesApi.list();
            disabled.value = false;
            error.value = "";
            await refreshSessions();
        } catch (e) {
            fail(e);
        } finally {
            loading.value = false;
        }
    }

    const rescan = () => load(true);

    /** The feature was switched off (here or elsewhere): the server ended every script. */
    function reset() {
        view.value = null;
        sessions.value = [];
        dismissed.value = [];
        selected.value = {};
        busy.value = {};
        error.value = "";
        disabled.value = true;
    }

    async function refreshSessions() {
        try {
            sessions.value = await packagesApi.running();
            disabled.value = false;
        } catch (e) {
            fail(e);
        }
    }

    /** The newest session of every script, by key (a running one wins over a finished one). */
    const latest = computed(() => {
        const out = new Map<string, TerminalInfo>();
        for (const s of sessions.value) {
            const k = sessionKey(s);
            if (!k) continue;
            const prev = out.get(k);
            if (
                !prev ||
                (prev.state !== "running" &&
                    (s.state === "running" || s.started > prev.started))
            )
                out.set(k, s);
        }
        return out;
    });
    const running = computed(() =>
        sessions.value.filter((s) => s.state === "running"),
    );
    const runningCount = computed(() => running.value.length);
    const sessionFor = (r: ScriptRef) => latest.value.get(refKey(r));
    const isRunning = (r: ScriptRef) => sessionFor(r)?.state === "running";

    /** running scripts per repository, for the sidebar badge */
    const runningByRepo = computed(() => {
        const out: Record<string, number> = {};
        for (const s of running.value)
            if (s.repo) out[s.repo] = (out[s.repo] ?? 0) + 1;
        return out;
    });

    /** the output tabs of one repository, in the order they were started */
    const tabsOf = (repo: string) =>
        sessions.value
            .filter(
                (s) =>
                    s.kind === "script" &&
                    s.repo === repo &&
                    !dismissed.value.includes(s.id),
            )
            .sort((a, b) => a.started.localeCompare(b.started));

    function select(repo: string, id: string) {
        selected.value = { ...selected.value, [repo]: id };
    }

    function upsert(info: TerminalInfo) {
        sessions.value = [
            ...sessions.value.filter((s) => s.id !== info.id),
            info,
        ];
        dismissed.value = dismissed.value.filter((d) => d !== info.id);
    }

    async function guard<T>(key: string, f: () => Promise<T>): Promise<T> {
        busy.value = { ...busy.value, [key]: true };
        try {
            return await f();
        } finally {
            busy.value = { ...busy.value, [key]: false };
        }
    }

    /** Starts a script and brings its output tab to the front. */
    async function run(r: ScriptRef): Promise<TerminalInfo> {
        return guard(refKey(r), async () => {
            try {
                const info = await packagesApi.run(
                    r.repo,
                    r.pkg,
                    r.tool,
                    r.script,
                );
                upsert(info);
                select(r.repo, info.id);
                return info;
            } catch (e) {
                // someone else started it (another tab): show theirs
                if (e instanceof ApiError && e.code === "already_running")
                    await refreshSessions();
                throw e;
            }
        });
    }

    async function install(
        repo: string,
        pkg: string,
        tool: string,
    ): Promise<TerminalInfo> {
        return guard(`${repo}/${pkg}/${tool}/install`, async () => {
            const info = await packagesApi.install(repo, pkg, tool);
            upsert(info);
            select(repo, info.id);
            return info;
        });
    }

    async function stop(id: string) {
        await guard(`stop/${id}`, async () => {
            await packagesApi.stop(id);
            await refreshSessions();
        });
    }

    /** Closes an output tab. A running script is stopped first: closing the session ends it. */
    async function closeTab(id: string) {
        const s = sessions.value.find((x) => x.id === id);
        if (s?.state === "running") {
            await terminalsApi.close(id).catch(() => undefined);
            sessions.value = sessions.value.filter((x) => x.id !== id);
            return;
        }
        dismissed.value = [...dismissed.value, id];
    }

    function markExited(id: string, code: number | null) {
        sessions.value = sessions.value.map((s) =>
            s.id === id
                ? { ...s, state: "exited", exit_code: code ?? undefined }
                : s,
        );
    }

    const toolCounts = computed(() => view.value?.tool_counts ?? {});

    /** repositories grouped by the root directory they were found under */
    const groups = computed(() => {
        const by = new Map<string, PackageRepo[]>();
        for (const r of repos.value) {
            if (toolFilter.value && !r.tools.includes(toolFilter.value))
                continue;
            by.set(r.root, [...(by.get(r.root) ?? []), r]);
        }
        return [...by.entries()].map(([root, list]) => ({ root, repos: list }));
    });

    const toggle = (list: string[], key: string) =>
        list.includes(key) ? list.filter((k) => k !== key) : [...list, key];
    const toggleRepo = (id: string) =>
        (expandedRepos.value = toggle(expandedRepos.value, id));
    const toggleTool = (key: string) =>
        (expandedTools.value = toggle(expandedTools.value, key));

    return {
        view,
        repos,
        loaded,
        loading,
        error,
        disabled,
        sessions,
        latest,
        running,
        runningCount,
        runningByRepo,
        busy,
        selected,
        toolCounts,
        groups,
        toolFilter,
        expandedRepos,
        expandedTools,
        toggleRepo,
        toggleTool,
        load,
        rescan,
        reset,
        refreshSessions,
        isRunning,
        sessionFor,
        tabsOf,
        select,
        run,
        install,
        stop,
        closeTab,
        markExited,
    };
});
