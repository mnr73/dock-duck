import { describe, expect, it } from "vitest";

import { folds, parseDiff, splitPath, splitRows, wordDiff } from "./diff";

const patch = `diff --git a/app/Services/InvoiceTotals.php b/app/Services/InvoiceTotals.php
index 5626abf..c3d4e5f 100644
--- a/app/Services/InvoiceTotals.php
+++ b/app/Services/InvoiceTotals.php
@@ -18,4 +18,5 @@ final class InvoiceTotals
     public function calculate(Invoice $invoice): Totals
     {
-        $tax = round($subtotal * $invoice->tax_rate, 2);
+        $tax = $this->taxFor($invoice);
+        $tax = bcround($tax, 2);
         return new Totals(
@@ -69 +70 @@ final class InvoiceTotals
-}
\\ No newline at end of file
+}
`;

describe("parseDiff", () => {
    const d = parseDiff(patch);
    it("reads hunks, numbers and counts", () => {
        expect(d.hunks).toHaveLength(2);
        expect(d.added).toBe(3);
        expect(d.removed).toBe(2);
        const h = d.hunks[0]!;
        expect([h.oldStart, h.oldLines, h.newStart, h.newLines]).toEqual([
            18, 4, 18, 5,
        ]);
        expect(h.section).toBe("final class InvoiceTotals");
        expect(h.lines.map((l) => [l.kind, l.old, l.new])).toEqual([
            ["context", 18, 18],
            ["context", 19, 19],
            ["del", 20, undefined],
            ["add", undefined, 20],
            ["add", undefined, 21],
            ["context", 21, 22],
        ]);
    });
    it("one-line hunks without counts and no-newline markers", () => {
        const h = d.hunks[1]!;
        expect([h.oldLines, h.newLines]).toEqual([1, 1]);
        expect(h.lines[0]!.noNewline).toBe(true);
        expect(h.lines[1]!.noNewline).toBeUndefined();
    });
    it("binary, new and renamed files", () => {
        expect(
            parseDiff("diff --git a/x b/x\nBinary files a/x and b/x differ\n")
                .binary,
        ).toBe(true);
        expect(
            parseDiff(
                "diff --git a/n b/n\nnew file mode 100644\n--- /dev/null\n+++ b/n\n@@ -0,0 +1 @@\n+hi\n",
            ).note,
        ).toBe("new file");
        expect(
            parseDiff(
                "diff --git a/a b/b\nsimilarity index 90%\nrename from a\nrename to b\n",
            ).note,
        ).toBe("renamed from a");
        expect(parseDiff("")).toEqual({
            hunks: [],
            added: 0,
            removed: 0,
            binary: false,
            note: "",
        });
    });
});

describe("side-by-side rows", () => {
    it("pairs a removed run with the following added run", () => {
        const rows = splitRows(parseDiff(patch).hunks[0]!);
        expect(
            rows.map((r) => [r.left?.kind ?? "-", r.right?.kind ?? "-"]),
        ).toEqual([
            ["context", "context"],
            ["context", "context"],
            ["del", "add"],
            ["-", "add"],
            ["context", "context"],
        ]);
    });
});

describe("word diff", () => {
    it("marks only the changed words", () => {
        const w = wordDiff(
            "$tax = round($subtotal, 2);",
            "$tax = round($total, 2);",
        );
        expect(w.old.filter((s) => s.mark).map((s) => s.text)).toEqual([
            "subtotal",
        ]);
        expect(w.new.filter((s) => s.mark).map((s) => s.text)).toEqual([
            "total",
        ]);
        expect(w.old.map((s) => s.text).join("")).toBe(
            "$tax = round($subtotal, 2);",
        );
    });
    it("does not mark a line that was rewritten completely", () => {
        const w = wordDiff("alpha beta gamma", "one two three");
        expect(w.old.some((s) => s.mark)).toBe(false);
    });
});

describe("folds", () => {
    it("folds a long unchanged run in the middle, keeping context", () => {
        const body = [
            "-a",
            ...Array.from({ length: 20 }, (_, i) => ` c${i}`),
            "+b",
        ].join("\n");
        const h = parseDiff(`@@ -1,21 +1,21 @@\n${body}\n`).hunks[0]!;
        const f = folds(h);
        expect(f).toEqual([{ from: 4, to: 17 }]);
    });
    it("leaves short runs alone", () => {
        expect(folds(parseDiff(patch).hunks[0]!)).toEqual([]);
    });
});

it("splitPath", () => {
    expect(splitPath("app/Models/Invoice.php")).toEqual({
        dir: "app/Models/",
        name: "Invoice.php",
    });
    expect(splitPath("README.md")).toEqual({ dir: "", name: "README.md" });
});
