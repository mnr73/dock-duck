import { describe, expect, it } from "vitest";

import { WORKSPACES, workspaceFor } from "./workspaces";

describe("workspaceFor", () => {
    it("keeps every existing Docker URL in the Docker workspace", () => {
        for (const path of [
            "/",
            "/projects/abc",
            "/projects/abc/logs",
            "/contexts",
            "/ports",
            "/registries",
        ])
            expect(workspaceFor(path), path).toBe("docker");
    });

    it("puts /packages and below in Packages, not lookalikes", () => {
        expect(workspaceFor("/packages")).toBe("packages");
        expect(workspaceFor("/packages/xyz")).toBe("packages");
        expect(workspaceFor("/packages-old")).toBeNull();
        expect(workspaceFor("/projectsX")).toBeNull();
    });

    it("puts /git and below in Git", () => {
        expect(workspaceFor("/git")).toBe("git");
        expect(workspaceFor("/git/abc123")).toBe("git");
        expect(workspaceFor("/github")).toBeNull();
    });

    it("leaves shared pages to the workspace the user came from", () => {
        expect(workspaceFor("/roots")).toBeNull();
        expect(workspaceFor("/settings")).toBeNull();
    });
});

describe("WORKSPACES", () => {
    it("starts with Docker and lists Databases as not built yet", () => {
        expect(WORKSPACES[0]!.id).toBe("docker");
        expect(WORKSPACES.find((w) => w.id === "databases")?.soon).toBe(true);
        expect(WORKSPACES.find((w) => w.id === "packages")?.soon).toBeFalsy();
        expect(WORKSPACES.map((w) => w.id)).toEqual([
            "docker",
            "packages",
            "git",
            "databases",
        ]);
    });

    it("has unique ids and targets", () => {
        expect(new Set(WORKSPACES.map((w) => w.id)).size).toBe(
            WORKSPACES.length,
        );
        expect(new Set(WORKSPACES.map((w) => w.to)).size).toBe(
            WORKSPACES.length,
        );
    });
});
