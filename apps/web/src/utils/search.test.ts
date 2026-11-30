import { describe, expect, it } from "vitest";

import type {
    ContainerInfo,
    ProjectDetail,
    ProjectSummary,
    ServiceInfo,
} from "@/api/types";

import { GROUP_LIMIT, buildResults, matchParts } from "./search";

const project = (id: string, name: string): ProjectSummary => ({
    id,
    name,
    dir: `/home/me/Code/${name}`,
    files: [],
    root: "/home/me/Code",
    status: "running",
    running: 1,
    total: 1,
});

const container = (id: string, name: string): ContainerInfo => ({
    id,
    name,
    state: "running",
    status: "Up",
    exit_code: 0,
    image: "x",
    ports: [],
});

const service = (name: string, containers: ContainerInfo[]): ServiceInfo => ({
    name,
    image: "x",
    status: "running",
    containers,
    ports: [],
    buildable: false,
});

const detail = (p: ProjectSummary, services: ServiceInfo[]): ProjectDetail => ({
    project: p,
    services,
    config_error: "",
});

const short = (p: string) => p.replace("/home/me", "~");

describe("matchParts", () => {
    it("splits around the first match, ignoring case", () => {
        expect(matchParts("Laravel-ERP", "erp")).toEqual({
            pre: "Laravel-",
            hit: "ERP",
            post: "",
        });
    });

    it("keeps the original casing of the hit", () => {
        // the hit is the text as written, not the query as typed
        expect(matchParts("queue-Worker", "WORK")?.hit).toBe("Work");
    });

    it("is null without a match or with an empty query", () => {
        expect(matchParts("redis", "mysql")).toBeNull();
        expect(matchParts("redis", "  ")).toBeNull();
    });
});

describe("buildResults", () => {
    const erp = project("a", "laravel-erp");
    const shop = project("b", "shop");
    const details = {
        a: detail(erp, [
            service("app", [container("c1", "laravel-erp-app-1")]),
            service("queue", [
                container("c2", "laravel-erp-queue-1"),
                container("c3", "laravel-erp-queue-2"),
            ]),
        ]),
        b: detail(shop, [service("web", [container("c4", "shop-web-1")])]),
    };

    it("returns nothing for an empty query", () => {
        expect(buildResults("", [erp, shop], details, short)).toEqual([]);
        expect(buildResults("   ", [erp, shop], details, short)).toEqual([]);
    });

    it("groups projects, services and containers in that order", () => {
        const g = buildResults("que", [erp, shop], details, short);
        expect(g.map((x) => x.title)).toEqual(["Services", "Containers"]);
        expect(g[0]!.items.map((i) => i.title)).toEqual(["queue"]);
        expect(g[1]!.items.map((i) => i.title)).toEqual([
            "laravel-erp-queue-1",
            "laravel-erp-queue-2",
        ]);
    });

    it("tells where a service or container lives", () => {
        const g = buildResults("queue", [erp], details, short);
        expect(g[0]!.items[0]!.crumb).toBe("laravel-erp");
        expect(g[1]!.items[0]!.crumb).toBe("laravel-erp › queue");
    });

    it("links a project to its page and a service to the services tab", () => {
        const proj = buildResults("shop", [erp, shop], details, short);
        expect(proj[0]!.items[0]!.to).toBe("/projects/b");
        const svc = buildResults("web", [shop], details, short);
        expect(svc[0]!.items[0]!.to).toBe("/projects/b/services?service=web");
    });

    it("ranks an exact name before a prefix before a word start before the middle", () => {
        const ps = [
            project("1", "my-app"),
            project("2", "app"),
            project("3", "application"),
            project("4", "snapp"),
        ];
        const g = buildResults("app", ps, {}, short);
        expect(g[0]!.items.map((i) => i.title)).toEqual([
            "app",
            "application",
            "my-app",
            "snapp",
        ]);
    });

    it("finds a service only in projects whose detail is loaded", () => {
        const g = buildResults("queue", [erp, shop], { b: details.b }, short);
        expect(g).toEqual([]);
    });

    it("caps a group but reports the full count", () => {
        const many = Array.from({ length: GROUP_LIMIT + 5 }, (_, i) =>
            project(`p${i}`, `svc-${String(i).padStart(3, "0")}`),
        );
        const g = buildResults("svc", many, {}, short);
        expect(g[0]!.count).toBe(GROUP_LIMIT + 5);
        expect(g[0]!.items).toHaveLength(GROUP_LIMIT);
    });

    it("gives every item a unique key", () => {
        const g = buildResults("e", [erp, shop], details, short);
        const keys = g.flatMap((x) => x.items.map((i) => i.key));
        expect(new Set(keys).size).toBe(keys.length);
    });
});

describe("buildResults with two projects of the same name", () => {
    it("labels their services with the folder so the rows can be told apart", () => {
        const a = project("a", "megabin");
        const b = {
            ...project("b", "megabin"),
            dir: "/home/me/Code/mnr/megabin",
        };
        const d = {
            a: detail(a, [service("queue", [])]),
            b: detail(b, [service("queue", [])]),
        };
        const label = (p: ProjectSummary) =>
            p.id === "b" ? `${p.name} · mnr/megabin` : p.name;
        const g = buildResults("queue", [a, b], d, short, label);
        expect(g[0]!.items.map((i) => i.crumb)).toEqual([
            "megabin",
            "megabin · mnr/megabin",
        ]);
    });
});
