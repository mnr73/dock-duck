import { useRouter } from "vue-router";

import { toast } from "vue-sonner";

import { ApiError, errorMessage } from "@/api/client";
import { usePackagesStore } from "@/stores/packages";
import { type ScriptRef, isLongRunning, scriptRoute } from "@/utils/packages";

/**
 * Run / Stop / Install as the user sees them: the server's refusal becomes a toast in
 * plain words, and stopping something that has been running a while asks first.
 */
export function usePackageActions() {
    const packages = usePackagesStore();
    const router = useRouter();

    async function run(r: ScriptRef, openRepo = false) {
        try {
            await packages.run(r);
            if (openRepo) await router.push(scriptRoute(r.repo, r));
        } catch (e) {
            const code = e instanceof ApiError ? e.code : "";
            toast.error(
                code === "already_running"
                    ? "Already running"
                    : code === "not_installed"
                      ? "Tool not installed"
                      : "Couldn’t start it",
                { description: errorMessage(e) },
            );
        }
    }

    async function install(repo: string, pkg: string, tool: string) {
        try {
            await packages.install(repo, pkg, tool);
        } catch (e) {
            toast.error("Couldn’t start the install", {
                description: errorMessage(e),
            });
        }
    }

    async function stop(id: string | undefined) {
        const s = packages.sessions.find((x) => x.id === id);
        if (!s) return;
        if (
            isLongRunning(s, new Date()) &&
            !window.confirm(
                `Stop “${s.title || s.display}”? It has been running for a while; the whole process tree is ended.`,
            )
        )
            return;
        try {
            await packages.stop(s.id);
        } catch (e) {
            toast.error("Couldn’t stop it", { description: errorMessage(e) });
        }
    }

    /** Stop for a script reference (a row in a list). */
    const stopRef = (r: ScriptRef) => stop(packages.sessionFor(r)?.id);

    return { run, stop, stopRef, install };
}
