import { type Ref, ref } from "vue";

import { useRouter } from "vue-router";

import { useEventListener } from "@vueuse/core";

/** True when the key press is meant for a text field, the code editor or the terminal. */
export function isTyping(e: KeyboardEvent): boolean {
    const el = e.target;
    if (!(el instanceof HTMLElement)) return false;
    return (
        el.isContentEditable ||
        el.matches("input, textarea, select") ||
        !!el.closest(".cm-editor, .xterm")
    );
}

function inTerminal(e: KeyboardEvent): boolean {
    return e.target instanceof HTMLElement && !!e.target.closest(".xterm");
}

export interface Shortcuts {
    palette: Ref<boolean>;
    help: Ref<boolean>;
}

/**
 * App-wide shortcuts. The palette key is Alt+K (not Ctrl+K: browsers use that to
 * focus their search bar, and in a shell it kills the rest of the line). Single
 * keys never fire while typing and never with a modifier, so they cannot swallow
 * input.
 *
 *   Alt+K        command palette        ?        this list
 *   g then p/o/r/s   Projects / pOrts / Registries / Settings  (like GitHub)
 *   [            collapse or expand the sidebar
 *   /            search the sidebar
 */
/** How the palette shortcut is written in the UI. */
export const PALETTE_KEYS = ["Alt", "K"] as const;

/**
 * Alt+K, read from the physical key (`code`), not the typed letter: on a Persian or
 * other non-Latin layout the key prints a different character, and on macOS Option+K
 * prints one too. Ctrl, Cmd and Shift must be up so it never shadows another combo.
 */
export function isPaletteShortcut(
    e: Pick<
        KeyboardEvent,
        "altKey" | "ctrlKey" | "metaKey" | "shiftKey" | "code"
    >,
): boolean {
    return (
        e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && e.code === "KeyK"
    );
}

export interface ShortcutActions {
    toggleSidebar: () => void;
    /** focus the sidebar search box */
    focusSearch: () => void;
}

export function useShortcuts(actions: ShortcutActions): Shortcuts {
    const router = useRouter();
    const palette = ref(false);
    const help = ref(false);
    let pendingG = 0;

    useEventListener(window, "keydown", (e: KeyboardEvent) => {
        // the terminal owns the keyboard: Alt+K is a real key for the programs in it
        if (isPaletteShortcut(e) && !inTerminal(e)) {
            e.preventDefault();
            help.value = false;
            palette.value = !palette.value;
            return;
        }
        if (e.ctrlKey || e.metaKey || e.altKey || isTyping(e)) return;
        if (palette.value || help.value) return;

        const now = Date.now();
        if (pendingG && now - pendingG < 1200) {
            pendingG = 0;
            const to = {
                p: "/",
                o: "/ports",
                r: "/registries",
                s: "/settings",
            }[e.key.toLowerCase() as "p" | "o" | "r" | "s"];
            if (to) {
                e.preventDefault();
                void router.push(to);
            }
            return;
        }
        if (e.key === "g") pendingG = now;
        else if (e.key === "?") {
            e.preventDefault();
            help.value = true;
        } else if (e.key === "[") {
            e.preventDefault();
            actions.toggleSidebar();
        } else if (e.key === "/") {
            e.preventDefault();
            actions.focusSearch();
        }
    });

    return { palette, help };
}
