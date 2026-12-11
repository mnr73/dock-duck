import { api } from "./client";
import type {
    GitCommitDetail,
    GitComparison,
    GitDiff,
    GitDiffKind,
    GitIdentity,
    GitLogPage,
    GitOverview,
    GitRepo,
    GitRepoDetail,
    GitSearchResult,
    GitWriteAnswer,
    TerminalInfo,
} from "./types";

const repo = (id: string) => `/git/${encodeURIComponent(id)}`;

/** The Git workspace. Reading only (writes come with the write switch). */
export const gitApi = {
    overview: (rescan = false) =>
        api.get<GitOverview>(rescan ? "/git?rescan=1" : "/git"),
    repo: (id: string) => api.get<GitRepoDetail>(repo(id)),
    diff: (
        id: string,
        kind: GitDiffKind,
        path: string,
        extra: { from?: string; to?: string } = {},
    ) =>
        api.get<GitDiff>(
            `${repo(id)}/diff?${new URLSearchParams({ kind, path, ...extra })}`,
        ),
    log: (
        id: string,
        o: { skip: number; limit: number; rev?: string; remotes: boolean },
    ) =>
        api.get<GitLogPage>(
            `${repo(id)}/log?${new URLSearchParams({
                skip: String(o.skip),
                limit: String(o.limit),
                ...(o.rev ? { rev: o.rev } : {}),
                ...(o.remotes ? {} : { remotes: "0" }),
            })}`,
        ),
    search: (id: string, q: string, o: { rev?: string; remotes: boolean }) =>
        api.get<GitSearchResult>(
            `${repo(id)}/search?${new URLSearchParams({
                q,
                ...(o.rev ? { rev: o.rev } : {}),
                ...(o.remotes ? {} : { remotes: "0" }),
            })}`,
        ),
    show: (id: string, sha: string) =>
        api.get<GitCommitDetail>(
            `${repo(id)}/commits/${encodeURIComponent(sha)}`,
        ),
    compare: (id: string, from: string, to: string) =>
        api.get<GitComparison>(
            `${repo(id)}/compare?${new URLSearchParams({ from, to })}`,
        ),
    identity: (id: string) => api.get<GitIdentity>(`${repo(id)}/identity`),

    // writes: refused with 403 git_read_only until Settings → Git allows changes
    stage: (id: string, paths: string[], all = false) =>
        api.post<GitWriteAnswer>(`${repo(id)}/stage`, { paths, all }),
    unstage: (id: string, paths: string[], all = false) =>
        api.post<GitWriteAnswer>(`${repo(id)}/unstage`, { paths, all }),
    discard: (id: string, paths: string[]) =>
        api.post<GitWriteAnswer>(`${repo(id)}/discard`, {
            paths,
            confirm: true,
        }),
    hunk: (
        id: string,
        path: string,
        index: number,
        digest: string,
        action: "stage" | "unstage" | "discard",
    ) =>
        api.post<GitWriteAnswer>(`${repo(id)}/hunk`, {
            path,
            index,
            digest,
            action,
            confirm: action === "discard",
        }),
    commit: (
        id: string,
        message: string,
        amend: boolean,
        size?: { cols: number; rows: number },
    ) =>
        api.post<TerminalInfo>(`${repo(id)}/commit`, {
            message,
            amend,
            ...size,
        }),
    sessions: (id: string) => api.get<TerminalInfo[]>(`${repo(id)}/sessions`),
    setBase: (id: string, branch: string) =>
        api.put<GitRepo>(`${repo(id)}/base`, { branch }),
};
