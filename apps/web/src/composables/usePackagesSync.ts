import { useIntervalFn } from "@vueuse/core";

import { usePackagesStore } from "@/stores/packages";
import { useWorkspacesStore } from "@/stores/workspaces";

const TICK_MS = 2500;
/** away from the workspace the list is only needed for the tab badge: every 4th tick */
const BACKGROUND_EVERY = 4;

/**
 * Keeps the script sessions fresh. Scripts have no event stream (their output has its
 * own socket), so the list is polled: every 2.5 s in the workspace, every 10 s
 * elsewhere and only while something runs. A server that says "disabled" (403) is
 * not asked again until the user opens the workspace.
 */
export function usePackagesSync() {
    const packages = usePackagesStore();
    const workspaces = useWorkspacesStore();
    let n = 0;

    useIntervalFn(() => {
        n++;
        if (document.hidden) return;
        if (workspaces.currentId === "packages") {
            if (!packages.disabled) void packages.refreshSessions();
        } else if (
            packages.runningCount > 0 &&
            n % BACKGROUND_EVERY === 0 &&
            !packages.disabled
        ) {
            void packages.refreshSessions();
        }
    }, TICK_MS);
}
