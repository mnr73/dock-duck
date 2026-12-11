import { createSharedComposable, useColorMode } from "@vueuse/core";

export type ThemeChoice = "auto" | "light" | "dark";

/**
 * System / Light / Dark. VueUse toggles the `dark` class on <html> and persists the
 * choice.
 *
 * `useColorMode` returns a ref whose value is the RESOLVED mode ("light"/"dark"
 * even when the user picked System); the choice itself is `.store`. Binding a
 * picker to the ref therefore never shows System as selected. So this returns the
 * choice (`store`, "auto" | "light" | "dark") and the resolved mode as `state`.
 */
export const useTheme = createSharedComposable(() => {
    const mode = useColorMode<ThemeChoice>({
        selector: "html",
        attribute: "class",
        modes: { light: "light", dark: "dark" },
        storageKey: "dockduck.theme",
        initialValue: "auto",
    });
    return Object.assign(mode.store, { state: mode.state });
});
