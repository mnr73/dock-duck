/**
 * Syntax colours for diffs, the way an editor shows code: the CodeMirror/Lezer
 * parsers that DockDuck already ships for its editors tokenise the text, and each
 * line gets spans with a class per token kind (`dd-tk-keyword`, `dd-tk-string`…).
 * The colours are CSS (styles/main.css), so they follow the light and dark themes.
 *
 * Each side of a hunk (before / after) is parsed as one text, so a comment or a
 * string that spans lines is coloured right inside the hunk. A hunk that starts in
 * the middle of a block comment can still be off for its first lines; that is the
 * cost of not reading the whole file.
 */
import type { Language, LanguageSupport } from "@codemirror/language";
import { highlightCode, tags as t, tagHighlighter } from "@lezer/highlight";

import type { Hunk } from "./diff";

/** A run of text with one token class ("" = plain). */
export interface Token {
    text: string;
    cls: string;
}

const classes = tagHighlighter([
    {
        tag: [
            t.keyword,
            t.controlKeyword,
            t.moduleKeyword,
            t.operatorKeyword,
            t.definitionKeyword,
            t.modifier,
            t.self,
        ],
        class: "dd-tk-keyword",
    },
    {
        tag: [
            t.string,
            t.special(t.string),
            t.regexp,
            t.character,
            t.docString,
        ],
        class: "dd-tk-string",
    },
    { tag: [t.number, t.bool, t.null, t.atom, t.unit], class: "dd-tk-number" },
    {
        tag: [t.comment, t.lineComment, t.blockComment, t.docComment],
        class: "dd-tk-comment",
    },
    {
        tag: [
            t.function(t.variableName),
            t.function(t.propertyName),
            t.function(t.definition(t.variableName)),
        ],
        class: "dd-tk-function",
    },
    {
        tag: [t.typeName, t.className, t.namespace, t.definition(t.typeName)],
        class: "dd-tk-type",
    },
    {
        tag: [t.propertyName, t.attributeName, t.labelName],
        class: "dd-tk-property",
    },
    { tag: [t.tagName, t.angleBracket], class: "dd-tk-tag" },
    {
        tag: [t.variableName, t.definition(t.variableName)],
        class: "dd-tk-variable",
    },
    {
        tag: [t.meta, t.processingInstruction, t.annotation],
        class: "dd-tk-meta",
    },
    { tag: [t.heading, t.strong], class: "dd-tk-heading" },
    { tag: [t.link, t.url], class: "dd-tk-link" },
    { tag: [t.invalid], class: "dd-tk-invalid" },
]);

type Loader = () => Promise<LanguageSupport | Language>;

/** Languages by file extension; each loads on first use (its own small chunk). */
const BY_EXT: Record<string, Loader> = {};
function reg(exts: string[], load: Loader) {
    for (const e of exts) BY_EXT[e] = load;
}
reg(["js", "mjs", "cjs"], async () =>
    (await import("@codemirror/lang-javascript")).javascript(),
);
reg(["jsx"], async () =>
    (await import("@codemirror/lang-javascript")).javascript({ jsx: true }),
);
reg(["ts", "mts", "cts"], async () =>
    (await import("@codemirror/lang-javascript")).javascript({
        typescript: true,
    }),
);
reg(["tsx"], async () =>
    (await import("@codemirror/lang-javascript")).javascript({
        typescript: true,
        jsx: true,
    }),
);
reg(["vue"], async () => (await import("@codemirror/lang-vue")).vue());
reg(["php"], async () => (await import("@codemirror/lang-php")).php());
reg(["html", "htm", "blade"], async () =>
    (await import("@codemirror/lang-html")).html(),
);
reg(["css", "scss", "less"], async () =>
    (await import("@codemirror/lang-css")).css(),
);
reg(["json", "jsonc", "lock"], async () =>
    (await import("@codemirror/lang-json")).json(),
);
reg(["py"], async () => (await import("@codemirror/lang-python")).python());
reg(["go"], async () => (await import("@codemirror/lang-go")).go());
reg(["md", "markdown"], async () =>
    (await import("@codemirror/lang-markdown")).markdown(),
);
reg(["sql"], async () => (await import("@codemirror/lang-sql")).sql());
reg(["rs"], async () => (await import("@codemirror/lang-rust")).rust());
reg(["xml", "svg", "xsd", "plist"], async () =>
    (await import("@codemirror/lang-xml")).xml(),
);
reg(["java", "kt", "dart"], async () =>
    (await import("@codemirror/lang-java")).java(),
);
reg(["c", "h", "cc", "cpp", "hpp", "ino"], async () =>
    (await import("@codemirror/lang-cpp")).cpp(),
);
reg(["yml", "yaml"], async () =>
    (await import("@codemirror/lang-yaml")).yaml(),
);

/** "app/Http/X.blade.php" → "php"; "Dockerfile" → "" (not coloured). */
export function extOf(path: string): string {
    const name = path.slice(path.lastIndexOf("/") + 1).toLowerCase();
    if (name.endsWith(".blade.php")) return "blade";
    const i = name.lastIndexOf(".");
    return i > 0 ? name.slice(i + 1) : "";
}

export function hasLanguage(path: string): boolean {
    return extOf(path) in BY_EXT;
}

const cache = new Map<string, Promise<Language | null>>();

/** The parser for a file, or null when its type is not known. */
export function languageFor(path: string): Promise<Language | null> {
    const ext = extOf(path);
    const load = BY_EXT[ext];
    if (!load) return Promise.resolve(null);
    let p = cache.get(ext);
    if (!p) {
        p = load()
            .then((l) => ("language" in l ? l.language : l))
            .catch(() => null);
        cache.set(ext, p);
    }
    return p;
}

/** Tokenises text into lines of tokens (the text is split on "\n"). */
export function tokenize(text: string, lang: Language): Token[][] {
    const lines: Token[][] = [[]];
    const tree = lang.parser.parse(text);
    highlightCode(
        text,
        tree,
        classes,
        (s, cls) => {
            if (s) lines.at(-1)!.push({ text: s, cls });
        },
        () => lines.push([]),
    );
    return lines;
}

/** Above this many characters a hunk side is left plain (parsing cost). */
const MAX_SIDE = 200_000;

/**
 * Token lines for every line of a hunk, keyed by the line object: context and
 * removed lines come from the "before" text, context and added from the "after".
 */
export function hunkTokens<L extends Hunk["lines"][number]>(
    h: { lines: L[] },
    lang: Language,
): Map<L, Token[]> {
    const out = new Map<L, Token[]>();
    // "before" first, so a context line (in both texts) keeps the "after" colours
    for (const kind of ["add", "del"] as const) {
        const lines = h.lines.filter((l) => l.kind !== kind);
        const text = lines.map((l) => l.text).join("\n");
        if (!lines.length || text.length > MAX_SIDE) continue;
        const toks = tokenize(text, lang);
        lines.forEach((l, i) => out.set(l, toks[i] ?? []));
    }
    return out;
}

/**
 * Lays word-diff marks over syntax tokens: each piece of the line carries the token
 * class and whether it is inside a changed word.
 */
export function mergeMarks(
    tokens: Token[],
    marks: { text: string; mark: boolean }[] | undefined,
): { text: string; cls: string; mark: boolean }[] {
    if (!marks?.length) return tokens.map((tk) => ({ ...tk, mark: false }));
    const out: { text: string; cls: string; mark: boolean }[] = [];
    let ti = 0;
    let tOff = 0;
    for (const m of marks) {
        let left = m.text.length;
        while (left > 0 && ti < tokens.length) {
            const tk = tokens[ti]!;
            const take = Math.min(left, tk.text.length - tOff);
            out.push({
                text: tk.text.slice(tOff, tOff + take),
                cls: tk.cls,
                mark: m.mark,
            });
            left -= take;
            tOff += take;
            if (tOff >= tk.text.length) {
                ti++;
                tOff = 0;
            }
        }
        // tokens ran short (should not happen): the rest of the mark is plain
        if (left > 0)
            out.push({
                text: m.text.slice(m.text.length - left),
                cls: "",
                mark: m.mark,
            });
    }
    return out;
}
