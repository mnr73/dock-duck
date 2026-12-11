import { computed, ref } from "vue";

import { defineStore } from "pinia";
import { toast } from "vue-sonner";

import { ApiError, errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitOp, GitOpOptions, TerminalInfo } from "@/api/types";
import { useTerminalsStore } from "@/stores/terminals";

/**
 * The live git sessions of repositories (fetch, pull, push, merge, rebase, continue,
 * shells). They run on the server as terminal sessions of kind "git"; the panel at
 * the bottom of a repository page shows them as tabs.
 */
export const useGitOpsStore = defineStore("gitOps", () => {
    const terminals = useTerminalsStore();
    /** sessions per repository, oldest first */
    const sessions = ref<Record<string, TerminalInfo[]>>({});
    const selected = ref<Record<string, string>>({});
    /** the panel of a repository is open */
    const open = ref<Record<string, boolean>>({});
    /** exit codes seen by the views (the list is not refreshed while a tab is open) */
    const exits = ref<Record<string, number | null>>({});

    const of = (repo: string) => sessions.value[repo] ?? [];
    const running = (repo: string) =>
        of(repo).some(
            (s) =>
                s.state === "running" &&
                exits.value[s.id] === undefined &&
                s.tool !== "shell",
        );

    /** the sessions left on the server (after a reload of the page) */
    async function load(repo: string) {
        try {
            const list = await gitApi.sessions(repo);
            // the commit box shows its own session; the panel shows everything else
            sessions.value = {
                ...sessions.value,
                [repo]: list.filter((s) => s.script !== "commit"),
            };
        } catch {
            /* no terminals on this server: the panel stays empty */
        }
    }

    async function start(
        repo: string,
        op: GitOp,
        o: GitOpOptions = {},
    ): Promise<TerminalInfo | null> {
        try {
            const s = await gitApi.run(repo, op, o, { cols: 120, rows: 16 });
            sessions.value = { ...sessions.value, [repo]: [...of(repo), s] };
            selected.value = { ...selected.value, [repo]: s.id };
            open.value = { ...open.value, [repo]: true };
            return s;
        } catch (e) {
            const code = e instanceof ApiError ? e.code : "";
            toast.error(
                code === "already_running"
                    ? "Another git command is running"
                    : `Couldn’t start ${op}`,
                {
                    description: errorMessage(e),
                },
            );
            return null;
        }
    }

    function markExited(id: string, code: number | null) {
        exits.value = { ...exits.value, [id]: code };
    }

    async function close(repo: string, id: string) {
        await terminals.close(id).catch(() => undefined);
        const left = of(repo).filter((s) => s.id !== id);
        sessions.value = { ...sessions.value, [repo]: left };
        if (selected.value[repo] === id)
            selected.value = {
                ...selected.value,
                [repo]: left.at(-1)?.id ?? "",
            };
        if (!left.length) open.value = { ...open.value, [repo]: false };
    }

    const total = computed(() =>
        Object.values(sessions.value).reduce((n, l) => n + l.length, 0),
    );

    return {
        sessions,
        selected,
        open,
        exits,
        of,
        running,
        load,
        start,
        markExited,
        close,
        total,
    };
});
