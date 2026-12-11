import { computed, ref } from "vue";

import { useStorage } from "@vueuse/core";
import { defineStore } from "pinia";

import { errorMessage } from "@/api/client";
import { gitApi } from "@/api/git";
import type { GitOverview, GitRepo } from "@/api/types";
import {
    FILTERS,
    type GitFilter,
    type GitSort,
    changeCount,
    groupByRoot,
    matchesRepo,
    noUpstream,
    sortRepos,
} from "@/utils/git";

/**
 * The Git workspace: the overview of every repository (read-only). The server reads
 * every repository's status on each request (≈60 ms for 43 repos), so refreshing is
 * just asking again; nothing here talks to a remote.
 */
export const useGitStore = defineStore("git", () => {
    const view = ref<GitOverview | null>(null);
    const loading = ref(false);
    const error = ref("");

    const filter = useStorage<GitFilter>("dockduck.git.filter", "all");
    const sort = useStorage<GitSort>("dockduck.git.sort", "attention");
    const compact = useStorage("dockduck.git.compact", true);
    /** the sidebar search box (shared by the list on the page) */
    const query = ref("");

    const loaded = computed(() => view.value !== null);
    const repos = computed<GitRepo[]>(() => view.value?.repos ?? []);

    async function load(rescan = false) {
        if (loading.value) return;
        loading.value = true;
        try {
            view.value = await gitApi.overview(rescan);
            error.value = "";
        } catch (e) {
            error.value = errorMessage(e);
        } finally {
            loading.value = false;
        }
    }

    const fetching = ref(false);
    /**
     * Fetch every repository (Fetch all). It runs without a terminal: a key that needs
     * a passphrase fails and its row shows "fetch failed". Answers the failures.
     */
    async function fetchAll(): Promise<{ total: number; failed: number }> {
        fetching.value = true;
        try {
            const { results } = await gitApi.fetchAll();
            await load();
            return {
                total: results.length,
                failed: results.filter((r) => !r.ok).length,
            };
        } finally {
            fetching.value = false;
        }
    }

    /** Puts a fresh row in place (after the base branch of one repository changed). */
    function upsert(r: GitRepo) {
        if (!view.value) return;
        view.value = {
            ...view.value,
            repos: view.value.repos.map((x) => (x.id === r.id ? r : x)),
        };
    }

    const counts = computed(() => {
        const out = {} as Record<GitFilter, number>;
        for (const f of FILTERS) out[f.id] = repos.value.filter(f.test).length;
        return out;
    });

    /** What the list shows: the filter chip, then the search, then the sort. */
    const visible = computed(() => {
        const test =
            FILTERS.find((f) => f.id === filter.value)?.test ?? (() => true);
        return sortRepos(
            repos.value.filter((r) => test(r) && matchesRepo(r, query.value)),
            sort.value,
        );
    });
    const groups = computed(() => groupByRoot(visible.value));

    const changed = computed(
        () => repos.value.filter((r) => changeCount(r) > 0).length,
    );
    const toPush = computed(
        () => repos.value.filter((r) => r.ahead > 0).length,
    );
    const toPull = computed(
        () => repos.value.filter((r) => r.behind > 0).length,
    );
    const withoutUpstream = computed(
        () => repos.value.filter(noUpstream).length,
    );
    /** the newest FETCH_HEAD among the repositories */
    const lastFetch = computed(() => {
        let t = 0;
        for (const r of repos.value)
            if (r.fetched_at) t = Math.max(t, Date.parse(r.fetched_at));
        return t ? new Date(t) : null;
    });

    return {
        view,
        fetching,
        fetchAll,
        loading,
        error,
        loaded,
        repos,
        filter,
        sort,
        compact,
        query,
        counts,
        visible,
        groups,
        changed,
        toPush,
        toPull,
        withoutUpstream,
        lastFetch,
        load,
        upsert,
    };
});
