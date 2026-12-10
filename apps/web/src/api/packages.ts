import { api } from "./client";
import type { PackagesView, TerminalInfo } from "./types";

const base = (repo: string, pkg: string, tool: string) =>
    `/packages/${encodeURIComponent(repo)}/${encodeURIComponent(pkg)}/${encodeURIComponent(tool)}`;

/**
 * The Packages workspace. Scripts are named by the ids of the last scan; the server
 * builds the command itself, so nothing here can carry a command line.
 */
export const packagesApi = {
    list: () => api.get<PackagesView>("/packages"),
    rescan: () => api.post<PackagesView>("/packages/rescan"),
    running: () => api.get<TerminalInfo[]>("/packages/running"),
    run: (
        repo: string,
        pkg: string,
        tool: string,
        script: string,
        size?: { cols: number; rows: number },
    ) =>
        api.post<TerminalInfo>(
            `${base(repo, pkg, tool)}/scripts/${encodeURIComponent(script)}/run`,
            size,
        ),
    install: (repo: string, pkg: string, tool: string) =>
        api.post<TerminalInfo>(`${base(repo, pkg, tool)}/install`),
    stop: (id: string) =>
        api.post<TerminalInfo | null>(
            `/packages/running/${encodeURIComponent(id)}/stop`,
        ),
};
