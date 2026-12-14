/** Wire types of the DockDuck API (doc/05-api.md). */

export interface Health {
    ok: boolean;
    version: string;
    home: string;
    /** "server": the dockduck binary and a browser; "desktop": the app with its own window */
    mode: "server" | "desktop";
}

export interface About {
    name: string;
    version: string;
    mode: "server" | "desktop";
    author: string;
    license: string;
    repo: string;
    releases: string;
    issues: string;
    docs: string;
    os: string;
    arch: string;
    go: string;
    /** where the server answers */
    listen: string;
    /** the command that installs and updates this kind of build */
    update_command: string;
    config_path: string;
    /** desktop only: gtk, webkit, display, desktop */
    runtime: Record<string, string>;
}

export interface DesktopSettings {
    /** the desktop session starts DockDuck at login */
    autostart: boolean;
}

export interface ContextInfo {
    name: string;
    description: string;
    endpoint: string;
    /** the Docker CLI's active context */
    current: boolean;
    /** the context DockDuck uses right now */
    selected: boolean;
    available: boolean;
    version?: string;
    error?: string;
}

export interface Root {
    id: string;
    path: string;
}

export type ProjectStatus = "running" | "partial" | "stopped" | "unknown";

export interface ProjectSummary {
    id: string;
    name: string;
    dir: string;
    files: string[];
    env_file?: string;
    /** empty: known only to Docker (outside the scanned roots) */
    root?: string;
    status: ProjectStatus;
    running: number;
    total: number;
}

export interface Port {
    host_ip?: string;
    host_port?: number;
    container_port: number;
    proto: string;
}

export interface ContainerInfo {
    id: string;
    name: string;
    state: string;
    status: string;
    health?: string;
    exit_code: number;
    image: string;
    ports: Port[];
}

export type ServiceStatus =
    | "running"
    | "starting"
    | "restarting"
    | "unhealthy"
    | "paused"
    | "exited"
    | "error"
    | "stopped";

export interface ServiceInfo {
    name: string;
    image: string;
    status: ServiceStatus;
    health?: string;
    containers: ContainerInfo[];
    ports: Port[];
    /** has a `build:` section (can be built; its image is not pulled from a registry) */
    buildable: boolean;
}

export interface ProjectDetail {
    project: ProjectSummary;
    services: ServiceInfo[];
    config_error: string;
    active_job?: { id: string; action: string };
}

export interface ContainerEvent {
    type: "container";
    action: string;
    project: string;
    service: string;
    container: string;
    id: string;
    time: number;
}

export interface Usage {
    cpu_percent: number;
    mem_usage: string;
    mem_bytes: number;
    mem_percent: number;
}

export type JobStatus = "running" | "succeeded" | "failed";

export interface JobInfo {
    id: string;
    project: string;
    action: string;
    services?: string[];
    status: JobStatus;
    error?: string;
    started_at: string;
    ended_at?: string;
}

export interface DownPreview {
    project: string;
    containers: string[];
    networks: string[];
    volumes: string[];
}

export interface PortEntry {
    host_ips: string[];
    host_port: number;
    container_port: number;
    proto: string;
    project?: string;
    service?: string;
    container: string;
    container_id: string;
    image: string;
}

export interface ContainerDetail {
    id: string;
    name: string;
    image: string;
    created: string;
    command: string;
    entrypoint?: string;
    working_dir?: string;
    user?: string;
    state: string;
    exit_code: number;
    error?: string;
    oom_killed: boolean;
    started_at?: string;
    finished_at?: string;
    restart_count: number;
    restart_policy: string;
    privileged: boolean;
    health?: string;
    health_output?: string;
    mounts: {
        type: string;
        name?: string;
        source: string;
        destination: string;
        rw: boolean;
    }[];
    networks: { name: string; ip: string; aliases?: string[] }[];
    ports: Port[];
}

export interface FileRef {
    id: string;
    kind: "compose" | "env";
    name: string;
    path: string;
    exists: boolean;
}

export interface FileContent extends FileRef {
    content: string;
    etag: string;
    mode: string;
}

export interface Problem {
    severity: "error" | "warning";
    line?: number;
    message: string;
}

export interface Validation {
    ok: boolean;
    problems: Problem[];
}

export interface EnvLine {
    kind: "var" | "comment" | "blank" | "invalid";
    key?: string;
    value?: string;
    quote?: "" | '"' | "'";
    export?: boolean;
    raw?: string;
    secret?: boolean;
    masked?: boolean;
    set?: boolean;
}

export interface EnvView {
    file: FileRef;
    etag: string;
    mode: string;
    lines: EnvLine[];
    revealed: boolean;
    example: {
        name: string;
        count: number;
        missing: { key: string; value: string }[];
    } | null;
    usage: { services: string[]; interpolated: string[] };
}

export interface TerminalInfo {
    id: string;
    project: string;
    project_name: string;
    service: string;
    container: string;
    user: string;
    shell: string;
    command: string;
    display: string;
    cols: number;
    rows: number;
    started: string;
    state: "running" | "exited";
    exit_code?: number;
    attached: boolean;
    /** "exec" (a shell in a container) or "script" (a package script on the host) */
    kind?: "exec" | "script" | "git";
    /** script sessions: ids of the package scan and what the tab shows */
    repo?: string;
    repo_name?: string;
    package?: string;
    tool?: string;
    script?: string;
    title?: string;
    dir?: string;
}

export interface TerminalOpenRequest {
    service: string;
    container?: string;
    user?: string;
    shell?: string;
    command?: string;
    workdir?: string;
    cols?: number;
    rows?: number;
}

export interface SystemTerminalStatus {
    available: boolean;
    name?: string;
    reason?: string;
}

export interface AuthStatus {
    configured: boolean;
    /** the server is reachable from the network, so it never runs without a password */
    required: boolean;
    authenticated: boolean;
    /** a first password can be set from this browser (it is on the server's own machine) */
    setup_here: boolean;
    csrf?: string;
}

export interface RegistryEntry {
    server: string;
    name: string;
    hub: boolean;
    username?: string;
    store: string;
}

export interface RegistryState {
    config_path: string;
    store: string;
    /** docker keeps secrets unencrypted in config.json (no credential helper) */
    plaintext: boolean;
    entries: RegistryEntry[];
}

export interface RegistryLoginRequest {
    /** empty = Docker Hub */
    server: string;
    username: string;
    password: string;
}

export interface ServerSettings {
    /** "" = the context used last */
    default_context: string;
    sync_cli: boolean;
    scan_depth: number;
    max_scan_depth: number;
    /** the Packages workspace (scripts run on this machine) is on */
    packages_enabled: boolean;
    /** the Git tab may change repositories (commit, checkout, push, terminal) */
    git_write_enabled: boolean;
    /** what "behind · ahead" compares a branch with */
    git_base: "default" | "develop" | "upstream";
    /** "" when `docker compose version` is unavailable */
    compose_version: string;
    config_path: string;
}

export type ServerSettingsPatch = Partial<
    Pick<
        ServerSettings,
        | "default_context"
        | "scan_depth"
        | "sync_cli"
        | "packages_enabled"
        | "git_write_enabled"
        | "git_base"
    >
>;

export interface UpdateStatus {
    current: string;
    latest?: string;
    available: boolean;
    url?: string;
    notes?: string;
    date?: string;
    can_install: boolean;
    reason?: string;
    /** a service manager restarts DockDuck after an update */
    managed: boolean;
    /** what to run in a terminal to update this installation */
    command: string;
    /** set instead of the rest once an update is on disk and a restart is pending */
    installed?: string;
}

export interface PackageScript {
    name: string;
    label: string;
    /** the exact command line that runs, for display only */
    command: string;
    body?: string;
    runnable: boolean;
}

export interface PackageTool {
    /** npm | composer | artisan | python | flutter | dart | cargo | go | make */
    id: string;
    /** what the UI calls it: pnpm, Composer, uv, ... */
    label: string;
    file: string;
    manager?: string;
    info?: string;
    bin: string;
    installed: boolean;
    scripts: PackageScript[];
    install?: string;
    problem?: string;
    note?: string;
}

export interface PackageUnit {
    id: string;
    dir: string;
    /** "." for the repository root, else relative to it */
    rel: string;
    tools: PackageTool[];
}

export interface PackageRepo {
    id: string;
    name: string;
    dir: string;
    root: string;
    git: boolean;
    branch?: string;
    tools: string[];
    script_count: number;
    packages: PackageUnit[];
}

export interface Toolchain {
    bin: string;
    installed: boolean;
    version?: string;
}

export interface PackagesView {
    repos: PackageRepo[];
    tool_counts: Record<string, number>;
    toolchains: Toolchain[];
    scanned_at: string;
    roots: number;
    /** where the PATH scripts run with came from: the login shell or DockDuck's own */
    path_source: "shell" | "server";
    path_problem?: string;
}

// ---- Git (phase 16/17) ----

export interface GitCommit {
    hash: string;
    short: string;
    subject: string;
    author: string;
    email: string;
    /** author time, unix seconds */
    time: number;
}

export interface GitProgress {
    kind: "rebase" | "merge" | "cherry-pick" | "revert" | "am" | "bisect";
    step?: number;
    total?: number;
    branch?: string;
    onto?: string;
}

export interface GitRepo {
    id: string;
    name: string;
    dir: string;
    root: string;
    /** "" when HEAD is detached */
    branch: string;
    detached: boolean;
    /** short commit; "" before the first commit */
    head?: string;
    upstream?: string;
    upstream_gone?: boolean;
    ahead: number;
    behind: number;
    base?: string;
    base_ahead: number;
    base_behind: number;
    staged: number;
    modified: number;
    untracked: number;
    conflicts: number;
    stashes: number;
    last?: GitCommit;
    progress?: GitProgress;
    fetched_at?: string;
    /** the last "Fetch all" of this repository failed (git's reason) */
    fetch_error?: string;
    /** local branches; those with commits to push / pull (≤20 each); with no upstream */
    branches: number;
    branches_ahead?: GitBranchSync[];
    branches_behind?: GitBranchSync[];
    branches_local_only: number;
    problem?: "not_owned" | "unreadable" | "timeout";
}

export interface GitOverview {
    repos: GitRepo[];
    git_version: string;
    problem?: "no_git";
    read_at: string;
    roots: number;
    write_enabled: boolean;
    base: GitBaseMode;
}

export type GitBaseMode = "default" | "develop" | "upstream";

export interface GitFileChange {
    path: string;
    orig?: string;
    status: "M" | "A" | "D" | "R" | "C" | "T" | "U" | "?";
}

export interface GitChanges {
    staged: GitFileChange[];
    unstaged: GitFileChange[];
    untracked: GitFileChange[];
    conflicts: GitFileChange[];
}

export interface GitBranch {
    name: string;
    remote: boolean;
    current: boolean;
    upstream?: string;
    upstream_gone?: boolean;
    ahead: number;
    behind: number;
    base_ahead: number;
    base_behind: number;
    merged: boolean;
    last: GitCommit;
}

export interface GitTag {
    name: string;
    hash: string;
    subject: string;
    time: number;
}

export interface GitStash {
    index: number;
    message: string;
    branch: string;
    hash: string;
    time: number;
    files: number;
}

export interface GitRemote {
    name: string;
    /** the URL git fetches and pulls from (after url.*.insteadOf rules) */
    url: string;
    /** as written in .git/config, when a rule makes git use `url` instead */
    stored_url?: string;
    /** where push goes, in order (git pushes to every one); empty: to `url` */
    push: GitPushURL[];
}

export interface GitPushURL {
    url: string;
    /** as written in .git/config, when a rewrite rule changes it */
    stored?: string;
}

export interface GitRepoDetail {
    repo: GitRepo;
    changes: GitChanges;
    branches: GitBranch[];
    tags: GitTag[];
    stashes: GitStash[];
    remotes: GitRemote[];
    commits: number;
    write_enabled: boolean;
}

export interface GitDiff {
    path: string;
    binary: boolean;
    patch: string;
    truncated: boolean;
    digest: string;
}

export type GitDiffKind =
    "unstaged" | "staged" | "untracked" | "commit" | "range";

export interface GitWriteAnswer {
    changes: GitChanges;
    repo: GitRepo;
}

export interface GitIdentity {
    name: string;
    email: string;
    scope: string;
}

export interface GitRef {
    kind: "head" | "local" | "remote" | "tag";
    name: string;
}

export interface GitLogCommit extends GitCommit {
    parents: string[];
    refs: GitRef[];
}

export interface GitLogPage {
    commits: GitLogCommit[];
    more: boolean;
}

export interface GitFileStat {
    path: string;
    orig?: string;
    status: string;
    /** -1 for a binary file */
    added: number;
    removed: number;
}

export interface GitCommitDetail extends GitLogCommit {
    body: string;
    committer: string;
    commit_time: number;
    files: GitFileStat[];
}

export interface GitComparison {
    from: string;
    to: string;
    ahead: number;
    behind: number;
    commits: GitCommit[];
    /** the commits only in `from` (the other side), newest first */
    behind_commits: GitCommit[];
    files: GitFileStat[];
    merge_base: string;
    /** files are from → to as they are, not since the merge base */
    direct: boolean;
}

/** what merging `from` into HEAD would do; nothing is changed to find out */
export interface GitMergePreview {
    into: string;
    from: string;
    commits: number;
    up_to_date: boolean;
    fast_forward: boolean;
    conflicts: string[];
    /** the conflict check ran (git 2.38+) */
    checked: boolean;
}

export type GitMergeMode = "" | "ff-only" | "no-ff" | "squash";

export interface GitSearchResult {
    hashes: string[];
    truncated: boolean;
}

export type GitOp =
    | "fetch"
    | "pull"
    | "push"
    | "merge"
    | "rebase"
    | "continue"
    | "shell"
    | "cherry-pick"
    | "revert"
    | "push-tag"
    | "delete-remote-tag";

export interface GitOpOptions {
    rebase?: boolean;
    force?: boolean;
    rev?: string;
    remote?: string;
    follow_tags?: boolean;
    tag?: string;
    mode?: GitMergeMode;
    message?: string;
}

export interface GitFetchResult {
    id: string;
    ok: boolean;
    error?: string;
}

/** one commit that touched a file, with the file's name in it (renames) */
export interface GitFileCommit extends GitCommit {
    path: string;
    old_path?: string;
    /** -1 = binary */
    added: number;
    removed: number;
}

export interface GitFileHistory {
    commits: GitFileCommit[];
    more: boolean;
}

export interface GitBlameCommit {
    hash: string;
    author: string;
    email: string;
    time: number;
    subject: string;
    /** the file's name in that commit when it differs */
    path?: string;
    boundary?: boolean;
}

export interface GitBlameLine {
    hash: string;
    /** line number in that commit */
    orig: number;
    text: string;
}

export interface GitBlame {
    path: string;
    rev: string;
    lines: GitBlameLine[];
    commits: Record<string, GitBlameCommit>;
    binary?: boolean;
    truncated?: boolean;
}

export interface GitFileList {
    rev: string;
    files: string[];
    truncated?: boolean;
}

export interface GitContributor {
    name: string;
    email: string;
    commits: number;
    first: number;
    last: number;
}

export interface GitActivity {
    rev: string;
    /** unix seconds of the first week's Monday (UTC) */
    since: number;
    weeks: number[];
    total: number;
    contributors: GitContributor[];
    /** 0 = Monday */
    weekdays: number[];
    hours: number[];
    truncated?: boolean;
}

/** Settings → Git: git on this machine (names only, nothing secret) */
export interface GitEnvironment {
    git_version: string;
    git_path: string;
    name: string;
    email: string;
    identity_from: string;
    ssh_agent: boolean;
    ssh_agent_note?: string;
    ssh_keys: string[];
    known_hosts: string[];
    known_hosts_hashed: number;
    user: string;
    home: string;
    fetch_parallel: number;
}

export interface GitBranchSync {
    name: string;
    ahead: number;
    behind: number;
}
