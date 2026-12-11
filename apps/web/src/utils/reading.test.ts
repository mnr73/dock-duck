import { describe, expect, it } from "vitest";

import type { GitBlame } from "@/api/types";

import {
    ageScale,
    blameBlocks,
    findFiles,
    fuzzyScore,
    isUncommitted,
    splitPath,
    weekLabel,
} from "./reading";

const c = (hash: string, time: number) => ({
    hash,
    author: hash.toUpperCase(),
    email: "",
    time,
    subject: `s-${hash}`,
});

function blame(hashes: string[]): GitBlame {
    const commits: GitBlame["commits"] = {
        a: c("a", 100),
        b: c("b", 200),
        d: c("d", 300),
    };
    return {
        path: "f",
        rev: "HEAD",
        lines: hashes.map((h, i) => ({ hash: h, orig: i + 1, text: `l${i}` })),
        commits,
    };
}

describe("blameBlocks", () => {
    it("joins consecutive lines of one commit", () => {
        const b = blameBlocks(blame(["a", "a", "b", "a", "a", "a"]));
        expect(b.map((x) => [x.hash, x.start, x.size])).toEqual([
            ["a", 1, 2],
            ["b", 3, 1],
            ["a", 4, 3],
        ]);
        expect(b[1]!.commit.subject).toBe("s-b");
    });
    it("handles an empty file", () => {
        expect(blameBlocks(blame([]))).toEqual([]);
    });
});

describe("ageScale", () => {
    it("ranks commits newest = 0 to oldest = 9", () => {
        const age = ageScale(blame(["a", "b", "d"]));
        expect([age("d"), age("b"), age("a")]).toEqual([0, 5, 9]);
    });
    it("one ancient commit does not flatten the rest", () => {
        const b = blame(["a"]);
        b.commits = {
            old: c("old", 1),
            x: c("x", 1000),
            y: c("y", 1001),
            z: c("z", 1002),
        };
        const age = ageScale(b);
        expect(age("y")).toBe(3);
        expect(age("old")).toBe(9);
    });
    it("uncommitted lines are the newest", () => {
        const b = blame(["a"]);
        const zero = "0".repeat(40);
        b.commits[zero] = c(zero, 0);
        expect(isUncommitted(zero)).toBe(true);
        expect(ageScale(b)(zero)).toBe(0);
    });
});

describe("file finder", () => {
    const files = [
        "app/Http/Controllers/UserController.php",
        "app/Models/User.php",
        "resources/js/user/list.vue",
        "README.md",
        "routes/web.php",
    ];
    it("matches characters in order, case-insensitive", () => {
        expect(fuzzyScore("app/Models/User.php", "mus")).toBeGreaterThan(-1);
        expect(fuzzyScore("app/Models/User.php", "zzz")).toBe(-1);
        expect(fuzzyScore("README.md", "rdm")).toBeGreaterThan(-1);
    });
    it("prefers the file name and a shorter path", () => {
        expect(findFiles(files, "user")[0]).toBe("app/Models/User.php");
        expect(findFiles(files, "userctrl")[0]).toBe(
            "app/Http/Controllers/UserController.php",
        );
        expect(findFiles(files, "web")[0]).toBe("routes/web.php");
    });
    it("lists everything for an empty query, within the limit", () => {
        expect(findFiles(files, "  ", 2)).toEqual(files.slice(0, 2));
    });
});

describe("labels", () => {
    it("weekLabel is the Monday of the week, in UTC", () => {
        // 2026-12-07 is a Monday
        const since = Date.UTC(2026, 11, 7) / 1000;
        expect(weekLabel(since, 0)).toBe("Dec 7");
        expect(weekLabel(since, 1)).toBe("Dec 14");
    });
    it("splitPath", () => {
        expect(splitPath("a/b/c.txt")).toEqual({ dir: "a/b/", name: "c.txt" });
        expect(splitPath("c.txt")).toEqual({ dir: "", name: "c.txt" });
    });
});
