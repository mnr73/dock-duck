import { computed, watch } from "vue";

import { useDebounceFn } from "@vueuse/core";

import { useProjectsStore } from "@/stores/projects";
import { useSearchStore } from "@/stores/search";
import { useSystemStore } from "@/stores/system";
import { buildResults } from "@/utils/search";

/** How many project details are fetched at once while searching (each one runs `docker compose`). */
const PARALLEL = 3;

/**
 * Results of the sidebar search. Services and containers are only known for projects
 * whose detail was loaded, so typing loads the missing ones in the background (a few
 * at a time) and the list fills in as they arrive.
 */
export function useSidebarSearch() {
    const search = useSearchStore();
    const projects = useProjectsStore();
    const system = useSystemStore();

    const active = computed(() => search.query.trim().length > 0);

    const groups = computed(() =>
        buildResults(
            search.query,
            projects.projects,
            projects.details,
            system.short,
            (p) => {
                const hint = projects.hint(p);
                return hint ? `${p.name} · ${hint}` : p.name;
            },
        ),
    );
    const total = computed(() => groups.value.reduce((n, g) => n + g.count, 0));

    const missing = computed(() =>
        projects.projects.filter(
            (p) => !projects.details[p.id] && !projects.detailLoading[p.id],
        ),
    );
    /** details still being fetched: tells the user the list may grow */
    const pending = computed(
        () =>
            active.value &&
            projects.projects.some(
                (p) => !projects.details[p.id] && projects.detailLoading[p.id],
            ),
    );

    let running = false;
    const loadMissing = useDebounceFn(async () => {
        if (running) return;
        running = true;
        try {
            while (active.value && missing.value.length) {
                const batch = missing.value.slice(0, PARALLEL);
                await Promise.all(
                    batch.map((p) =>
                        projects.loadDetail(p.id).catch(() => undefined),
                    ),
                );
                // a project whose detail failed would be picked again forever
                for (const p of batch) {
                    if (!projects.details[p.id]) {
                        projects.details[p.id] = {
                            project: p,
                            services: [],
                            config_error: "not loaded",
                        };
                    }
                }
            }
        } finally {
            running = false;
        }
    }, 250);

    watch(
        () => [search.query, projects.projects.length],
        () => {
            if (active.value) void loadMissing();
        },
    );

    return { active, groups, total, pending };
}
