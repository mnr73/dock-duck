import { describe, expect, it } from "vitest";

import { isPaletteShortcut } from "./useShortcuts";

const key = (o: Partial<Record<string, boolean | string>>) =>
    ({
        altKey: false,
        ctrlKey: false,
        metaKey: false,
        shiftKey: false,
        code: "KeyK",
        ...o,
    }) as Parameters<typeof isPaletteShortcut>[0];

describe("isPaletteShortcut", () => {
    it("is Alt+K", () => {
        expect(isPaletteShortcut(key({ altKey: true }))).toBe(true);
    });

    it("no longer reacts to Ctrl+K or Cmd+K, which browsers keep for themselves", () => {
        expect(isPaletteShortcut(key({ ctrlKey: true }))).toBe(false);
        expect(isPaletteShortcut(key({ metaKey: true }))).toBe(false);
    });

    it("needs the K key itself and Alt alone", () => {
        expect(isPaletteShortcut(key({ altKey: true, code: "KeyL" }))).toBe(
            false,
        );
        expect(isPaletteShortcut(key({ code: "KeyK" }))).toBe(false);
        expect(isPaletteShortcut(key({ altKey: true, shiftKey: true }))).toBe(
            false,
        );
        expect(isPaletteShortcut(key({ altKey: true, ctrlKey: true }))).toBe(
            false,
        );
    });

    it("does not depend on the typed letter, so a Persian layout works", () => {
        // a Persian layout makes this key print "ن"; only `code` is looked at
        const e = { ...key({ altKey: true }), key: "ن" };
        expect(isPaletteShortcut(e)).toBe(true);
    });
});
