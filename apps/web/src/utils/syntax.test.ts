import { describe, expect, it } from "vitest";

import { parseDiff } from "./diff";
import {
    extOf,
    hasLanguage,
    hunkTokens,
    languageFor,
    mergeMarks,
    tokenize,
} from "./syntax";

const PATCH = `diff --git a/a.ts b/a.ts
--- a/a.ts
+++ b/a.ts
@@ -1,3 +1,3 @@
 // total of the order
-const total = 1;
+const total = "two";
 export function sum() {}
`;

describe("syntax colours for diffs", () => {
    it("knows file types by extension", () => {
        expect(extOf("app/Models/User.php")).toBe("php");
        expect(extOf("resources/views/a.blade.php")).toBe("blade");
        expect(extOf("Dockerfile")).toBe("");
        expect(hasLanguage("src/App.vue")).toBe(true);
        expect(hasLanguage("notes.txt")).toBe(false);
    });

    it("tokenises lines with classes", async () => {
        const lang = (await languageFor("a.ts"))!;
        const lines = tokenize('const a = "x"; // hi\nlet b = 2', lang);
        expect(lines).toHaveLength(2);
        const cls = (i: number, text: string) =>
            lines[i]!.find((t) => t.text === text)?.cls;
        expect(cls(0, "const")).toBe("dd-tk-keyword");
        expect(cls(0, '"x"')).toBe("dd-tk-string");
        expect(cls(0, "// hi")).toBe("dd-tk-comment");
        expect(cls(1, "2")).toBe("dd-tk-number");
        // no text is lost
        expect(lines[0]!.map((t) => t.text).join("")).toBe(
            'const a = "x"; // hi',
        );
    });

    it("colours both sides of a hunk", async () => {
        const lang = (await languageFor("a.ts"))!;
        const h = parseDiff(PATCH).hunks[0]!;
        const m = hunkTokens(h, lang);
        expect(m.size).toBe(h.lines.length);
        const del = h.lines.find((l) => l.kind === "del")!;
        const add = h.lines.find((l) => l.kind === "add")!;
        expect(m.get(del)!.find((t) => t.text === "1")?.cls).toBe(
            "dd-tk-number",
        );
        expect(m.get(add)!.find((t) => t.text === '"two"')?.cls).toBe(
            "dd-tk-string",
        );
        expect(m.get(h.lines[0]!)![0]!.cls).toBe("dd-tk-comment");
        for (const l of h.lines)
            expect(
                m
                    .get(l)!
                    .map((t) => t.text)
                    .join(""),
            ).toBe(l.text);
    });

    it("unknown types are not parsed", async () => {
        expect(await languageFor("README")).toBeNull();
    });

    it("lays word marks over tokens without losing text", () => {
        const tokens = [
            { text: "const", cls: "k" },
            { text: " total = ", cls: "" },
            { text: '"two"', cls: "s" },
        ];
        const marks = [
            { text: "const total = ", mark: false },
            { text: '"two"', mark: true },
        ];
        const out = mergeMarks(tokens, marks);
        expect(out.map((p) => p.text).join("")).toBe('const total = "two"');
        expect(out.find((p) => p.text === '"two"')).toEqual({
            text: '"two"',
            cls: "s",
            mark: true,
        });
        expect(out[0]).toEqual({ text: "const", cls: "k", mark: false });
        // a mark that splits a token
        const split = mergeMarks(
            [{ text: "abcdef", cls: "x" }],
            [
                { text: "ab", mark: false },
                { text: "cd", mark: true },
                { text: "ef", mark: false },
            ],
        );
        expect(split).toEqual([
            { text: "ab", cls: "x", mark: false },
            { text: "cd", cls: "x", mark: true },
            { text: "ef", cls: "x", mark: false },
        ]);
        expect(mergeMarks(tokens, undefined).every((p) => !p.mark)).toBe(true);
    });
});
