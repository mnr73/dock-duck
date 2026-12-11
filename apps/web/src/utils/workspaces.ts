import type { Component } from "vue";

import { IconContainer, IconDatabases, IconGit, IconPackages } from "@/icons";

export type WorkspaceId = "docker" | "packages" | "git" | "databases";

export interface WorkspaceDef {
    id: WorkspaceId;
    label: string;
    icon: Component;
    /** where the tab goes when nothing was visited in that workspace yet */
    to: string;
    /** announced but not built: shown disabled with a "soon" pill */
    soon?: boolean;
}

/**
 * The top-level areas of the app, in tab order. A new area (databases, ...) is one
 * entry here plus its routes; the tab bar, rail and sidebar read this list.
 */
export const WORKSPACES: WorkspaceDef[] = [
    { id: "docker", label: "Docker", icon: IconContainer, to: "/" },
    { id: "packages", label: "Packages", icon: IconPackages, to: "/packages" },
    { id: "git", label: "Git", icon: IconGit, to: "/git" },
    {
        id: "databases",
        label: "Databases",
        icon: IconDatabases,
        to: "/databases",
        soon: true,
    },
];

const DOCKER_PREFIXES = ["/projects", "/contexts", "/ports", "/registries"];

/**
 * The workspace a route belongs to, or `null` for a page both share (project roots,
 * settings): those keep whichever workspace the user came from.
 */
export function workspaceFor(path: string): WorkspaceId | null {
    if (path === "/" || DOCKER_PREFIXES.some((p) => isUnder(path, p)))
        return "docker";
    if (isUnder(path, "/packages")) return "packages";
    if (isUnder(path, "/git")) return "git";
    return null;
}

function isUnder(path: string, prefix: string): boolean {
    return path === prefix || path.startsWith(`${prefix}/`);
}
