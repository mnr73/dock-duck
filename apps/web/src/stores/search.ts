import { ref } from "vue";

import { defineStore } from "pinia";

/** State of the sidebar search box, shared with the `/` shortcut. */
export const useSearchStore = defineStore("search", () => {
    const query = ref("");
    /** set by the shortcut; the sidebar focuses its input (also when it had to mount first) and resets it */
    const pendingFocus = ref(false);

    return {
        query,
        pendingFocus,
        requestFocus: () => (pendingFocus.value = true),
        clear: () => (query.value = ""),
    };
});
