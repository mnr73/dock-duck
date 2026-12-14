import { computed, ref } from "vue";

import { defineStore } from "pinia";

import { api } from "@/api/client";
import type { Health } from "@/api/types";
import { shortPath } from "@/utils/status";

export const useSystemStore = defineStore("system", () => {
    const health = ref<Health | null>(null);
    const serverDown = ref(false);

    const home = computed(() => health.value?.home ?? "");
    const version = computed(() => health.value?.version ?? "");
    /** the app with its own window (not a browser tab) */
    const isDesktop = computed(() => health.value?.mode === "desktop");

    async function load() {
        try {
            health.value = await api.get<Health>("/health");
            serverDown.value = false;
        } catch {
            serverDown.value = true;
        }
    }

    const short = (p: string) => shortPath(p, home.value);

    return { health, serverDown, home, version, isDesktop, load, short };
});
