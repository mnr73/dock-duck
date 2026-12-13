import { api } from "./client";
import type {
    GitActivity,
    GitBlame,
    GitCommitDetail,
    GitComparison,
    GitDiff,
    GitDiffKind,
    GitEnvironment,
    GitFetchResult,
    GitFileHistory,
    GitFileList,
    GitIdentity,
    GitLogPage,
    GitMergePreview,
    GitOp,
    GitOpOptions,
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
    compare: (id: string, from: string, to: string, direct = false) =>
        api.get<GitComparison>(
            `${repo(id)}/compare?${new URLSearchParams({ from, to, ...(direct ? { mode: "direct" } : {}) })}`,
        ),
    mergePreview: (id: string, from: string) =>
        api.get<GitMergePreview>(
            `${repo(id)}/merge-preview?${new URLSearchParams({ from })}`,
        ),
    env: () => api.get<GitEnvironment>("/git-env"),
    identity: (id: string) => api.get<GitIdentity>(`${repo(id)}/identity`),
    fileLog: (
        id: string,
        path: string,
        o: { skip?: number; limit?: number; rev?: string } = {},
    ) =>
        api.get<GitFileHistory>(
            `${repo(id)}/file-log?${new URLSearchParams({
                path,
                skip: String(o.skip ?? 0),
                limit: String(o.limit ?? 100),
                ...(o.rev ? { rev: o.rev } : {}),
            })}`,
        ),
    blame: (id: string, path: string, rev = "") =>
        api.get<GitBlame>(
            `${repo(id)}/blame?${new URLSearchParams({ path, ...(rev ? { rev } : {}) })}`,
        ),
    files: (id: string, rev = "") =>
        api.get<GitFileList>(
            `${repo(id)}/files${rev ? `?${new URLSearchParams({ rev })}` : ""}`,
        ),
    activity: (id: string, weeks: number, rev = "") =>
        api.get<GitActivity>(
            `${repo(id)}/activity?${new URLSearchParams({ weeks: String(weeks), ...(rev ? { rev } : {}) })}`,
        ),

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
    addRemote: (id: string, name: string, url: string, push: string[] = []) =>
        api.post<GitRepoDetail>(`${repo(id)}/remotes`, { name, url, push }),
    editRemote: (
        id: string,
        name: string,
        e: { new_name: string; url: string; push: string[] },
    ) => api.post<GitRepoDetail>(`${repo(id)}/remotes/edit`, { name, ...e }),
    removeRemote: (id: string, name: string, confirm: string) =>
        api.post<GitRepoDetail>(`${repo(id)}/remotes/remove`, {
            name,
            confirm,
        }),
    createTag: (id: string, name: string, at = "", message = "") =>
        api.post<GitRepoDetail>(`${repo(id)}/tags`, { name, at, message }),
    deleteTag: (id: string, name: string, confirm: string) =>
        api.post<GitRepoDetail>(`${repo(id)}/tags/delete`, { name, confirm }),
    // everyday commands; quick ones answer the fresh repository detail
    checkout: (
        id: string,
        branch: string,
        o: { stash?: boolean; carry?: boolean; detach?: boolean } = {},
    ) => api.post<GitRepoDetail>(`${repo(id)}/checkout`, { branch, ...o }),
    createBranch: (id: string, name: string, from: string, checkout: boolean) =>
        api.post<GitRepoDetail>(`${repo(id)}/branches`, {
            name,
            from,
            checkout,
        }),
    renameBranch: (id: string, from: string, to: string) =>
        api.post<GitRepoDetail>(`${repo(id)}/branches/rename`, { from, to }),
    deleteBranch: (id: string, name: string, confirm = "") =>
        api.post<GitRepoDetail>(`${repo(id)}/branches/delete`, {
            name,
            confirm,
        }),
    stashSave: (id: string, message: string, untracked: boolean) =>
        api.post<GitRepoDetail>(`${repo(id)}/stash`, { message, untracked }),
    stashAction: (
        id: string,
        action: "apply" | "pop" | "drop",
        index: number,
        hash: string,
    ) =>
        api.post<GitRepoDetail>(`${repo(id)}/stash/action`, {
            action,
            index,
            hash,
            confirm: action === "drop",
        }),
    reset: (
        id: string,
        sha: string,
        mode: "soft" | "mixed" | "hard",
        confirm = "",
    ) => api.post<GitRepoDetail>(`${repo(id)}/reset`, { sha, mode, confirm }),
    abort: (id: string) => api.post<GitRepoDetail>(`${repo(id)}/abort`),
    run: (
        id: string,
        op: GitOp,
        o: GitOpOptions = {},
        size?: { cols: number; rows: number },
    ) => api.post<TerminalInfo>(`${repo(id)}/run/${op}`, { ...o, ...size }),
    fetchAll: () => api.post<{ results: GitFetchResult[] }>("/git-fetch-all"),
    sessions: (id: string) => api.get<TerminalInfo[]>(`${repo(id)}/sessions`),
    setBase: (id: string, branch: string) =>
        api.put<GitRepo>(`${repo(id)}/base`, { branch }),
};
