/**
 * Unified diffs as git prints them, turned into rows the diff viewer draws: one list
 * for the unified layout and paired rows for side-by-side, with word-level marks
 * inside changed lines. Pure functions, so they are tested without a browser.
 */

export type DiffLineKind = "context" | "add" | "del";

export interface DiffLine {
    kind: DiffLineKind;
    text: string;
    /** line number in the old file (context, del) */
    old?: number;
    /** line number in the new file (context, add) */
    new?: number;
    /** "\ No newline at end of file" followed this line */
    noNewline?: boolean;
}

export interface Hunk {
    /** the "@@ -a,b +c,d @@ section" line */
    header: string;
    /** the text after the second @@ (often the enclosing function) */
    section: string;
    oldStart: number;
    oldLines: number;
    newStart: number;
    newLines: number;
    lines: DiffLine[];
}

export interface ParsedDiff {
    hunks: Hunk[];
    added: number;
    removed: number;
    binary: boolean;
    /** what the header says about the file: new, deleted, renamed, mode change */
    note: string;
}

const HUNK_RE = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@ ?(.*)$/;

export function parseDiff(patch: string): ParsedDiff {
    const out: ParsedDiff = {
        hunks: [],
        added: 0,
        removed: 0,
        binary: false,
        note: "",
    };
    if (!patch) return out;
    const lines = patch.split("\n");
    if (lines.at(-1) === "") lines.pop();
    let h: Hunk | null = null;
    let o = 0;
    let n = 0;
    const notes: string[] = [];
    for (const l of lines) {
        const m = HUNK_RE.exec(l);
        if (m) {
            h = {
                header: l,
                section: m[5] ?? "",
                oldStart: +m[1]!,
                oldLines: m[2] === undefined ? 1 : +m[2],
                newStart: +m[3]!,
                newLines: m[4] === undefined ? 1 : +m[4],
                lines: [],
            };
            out.hunks.push(h);
            o = h.oldStart;
            n = h.newStart;
            continue;
        }
        if (!h) {
            if (l.startsWith("Binary files ") || l === "GIT binary patch")
                out.binary = true;
            else if (l.startsWith("new file mode")) notes.push("new file");
            else if (l.startsWith("deleted file mode")) notes.push("deleted");
            else if (l.startsWith("rename from "))
                notes.push(`renamed from ${l.slice(12)}`);
            else if (l.startsWith("old mode "))
                notes.push(`mode ${l.slice(9)}`);
            else if (l.startsWith("new mode ")) notes.push(`→ ${l.slice(9)}`);
            continue;
        }
        if (l.startsWith("\\")) {
            const last = h.lines.at(-1);
            if (last) last.noNewline = true;
            continue;
        }
        const c = l[0];
        const text = l.slice(1);
        if (c === "+") {
            h.lines.push({ kind: "add", text, new: n++ });
            out.added++;
        } else if (c === "-") {
            h.lines.push({ kind: "del", text, old: o++ });
            out.removed++;
        } else {
            h.lines.push({ kind: "context", text, old: o++, new: n++ });
        }
    }
    out.note = notes.join(" ");
    return out;
}

/** A side-by-side row: left is the old side, right the new; either may be empty. */
export interface SplitRow {
    left?: DiffLine;
    right?: DiffLine;
}

/**
 * Pairs a hunk's lines for side-by-side: context on both sides; a run of removed
 * lines followed by a run of added lines is laid out next to each other.
 */
export function splitRows(h: Hunk): SplitRow[] {
    const rows: SplitRow[] = [];
    let i = 0;
    const ls = h.lines;
    while (i < ls.length) {
        const l = ls[i]!;
        if (l.kind === "context") {
            rows.push({ left: l, right: l });
            i++;
            continue;
        }
        const dels: DiffLine[] = [];
        const adds: DiffLine[] = [];
        while (i < ls.length && ls[i]!.kind === "del") dels.push(ls[i++]!);
        while (i < ls.length && ls[i]!.kind === "add") adds.push(ls[i++]!);
        for (let k = 0; k < Math.max(dels.length, adds.length); k++)
            rows.push({ left: dels[k], right: adds[k] });
    }
    return rows;
}

/** A piece of a line; `mark` is a changed word. */
export interface Segment {
    text: string;
    mark: boolean;
}

const TOKEN_RE = /\w+|\s+|[^\w\s]/g;

/**
 * Marks the words that differ between an old and a new line (a longest-common-
 * subsequence over tokens). Lines that share almost nothing are not marked: a
 * highlight across the whole line says nothing.
 */
export function wordDiff(
    a: string,
    b: string,
): { old: Segment[]; new: Segment[] } {
    const ta = a.match(TOKEN_RE) ?? [];
    const tb = b.match(TOKEN_RE) ?? [];
    const plain = () => ({
        old: [{ text: a, mark: false }],
        new: [{ text: b, mark: false }],
    });
    if (ta.length * tb.length > 40_000) return plain();
    const dp: number[][] = Array.from({ length: ta.length + 1 }, () =>
        new Array<number>(tb.length + 1).fill(0),
    );
    for (let i = ta.length - 1; i >= 0; i--)
        for (let j = tb.length - 1; j >= 0; j--)
            dp[i]![j] =
                ta[i] === tb[j]
                    ? dp[i + 1]![j + 1]! + 1
                    : Math.max(dp[i + 1]![j]!, dp[i]![j + 1]!);
    const keepA = new Array<boolean>(ta.length).fill(false);
    const keepB = new Array<boolean>(tb.length).fill(false);
    let common = 0;
    for (let i = 0, j = 0; i < ta.length && j < tb.length;) {
        if (ta[i] === tb[j]) {
            if (ta[i]!.trim()) common++; // matching spaces alone say nothing
            keepA[i++] = true;
            keepB[j++] = true;
        } else if (dp[i + 1]![j]! >= dp[i]![j + 1]!) i++;
        else j++;
    }
    const nonSpace = (ts: string[]) => ts.filter((t) => t.trim()).length;
    if (common === 0 || common < Math.min(nonSpace(ta), nonSpace(tb)) * 0.3)
        return plain();
    const merge = (ts: string[], keep: boolean[]): Segment[] => {
        const segs: Segment[] = [];
        ts.forEach((t, i) => {
            const mark = !keep[i];
            const last = segs.at(-1);
            if (last && last.mark === mark) last.text += t;
            else segs.push({ text: t, mark });
        });
        return segs;
    };
    return { old: merge(ta, keepA), new: merge(tb, keepB) };
}

/** Folds long runs of unchanged lines inside a hunk (git already trims the edges). */
export interface Fold {
    /** first and last index into hunk.lines of the folded run */
    from: number;
    to: number;
}

export function folds(h: Hunk, keep = 3, min = 8): Fold[] {
    const out: Fold[] = [];
    let start = -1;
    const close = (end: number) => {
        if (start < 0) return;
        const from = start === 0 ? 0 : start + keep;
        const to = end === h.lines.length - 1 ? end : end - keep;
        if (to - from + 1 >= min) out.push({ from, to });
        start = -1;
    };
    h.lines.forEach((l, i) => {
        if (l.kind === "context") {
            if (start < 0) start = i;
        } else close(i - 1);
    });
    close(h.lines.length - 1);
    return out;
}

/** Name and folder of a path, for the file lists ("InvoiceTotals.php", "app/Services/"). */
export function splitPath(p: string): { dir: string; name: string } {
    const i = p.lastIndexOf("/");
    return i < 0
        ? { dir: "", name: p }
        : { dir: p.slice(0, i + 1), name: p.slice(i + 1) };
}
