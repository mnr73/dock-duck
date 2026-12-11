import { api } from "./client";
import type { GitOverview, GitRepo, GitRepoDetail } from "./types";

const repo = (id: string) => `/git/${encodeURIComponent(id)}`;

/** The Git workspace. Reading only (writes come with the write switch). */
export const gitApi = {
    overview: (rescan = false) =>
        api.get<GitOverview>(rescan ? "/git?rescan=1" : "/git"),
    repo: (id: string) => api.get<GitRepoDetail>(repo(id)),
    setBase: (id: string, branch: string) =>
        api.put<GitRepo>(`${repo(id)}/base`, { branch }),
};
