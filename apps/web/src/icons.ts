/**
 * All icons of the app (Iconify / Lucide) live in this one module.
 *
 *   import { IconPlay } from "@/icons";
 *
 * Need a new icon? Add it here under a *semantic* name (the concept, not the
 * glyph). Components never import from `~icons/*` directly (enforced by ESLint).
 * Each icon is a tiny module; unused re-exports are tree-shaken from the bundle.
 * Browse: https://icon-sets.iconify.design/lucide/
 */

/* ------------------------------- Status ----------------------------------- */
export { default as IconCheck } from "~icons/lucide/check";
export { default as IconClose } from "~icons/lucide/x";
export { default as IconError } from "~icons/lucide/circle-alert";
export { default as IconWarning } from "~icons/lucide/triangle-alert";
export { default as IconInfo } from "~icons/lucide/info";
export { default as IconSuccess } from "~icons/lucide/circle-check";
export { default as IconSpinner } from "~icons/lucide/loader-circle";
export { default as IconDisconnected } from "~icons/lucide/unplug";

/* ------------------------------- Actions ---------------------------------- */
export { default as IconPlay } from "~icons/lucide/play";
export { default as IconStop } from "~icons/lucide/square";
export { default as IconRestart } from "~icons/lucide/rotate-cw";
/** compose build: build images from source */
export { default as IconBuild } from "~icons/lucide/hammer";
/** compose pull: fetch images from a registry */
export { default as IconPull } from "~icons/lucide/cloud-download";
/** compose down: stop and remove */
export { default as IconDown } from "~icons/lucide/circle-arrow-down";
export { default as IconRefresh } from "~icons/lucide/refresh-cw";
export { default as IconAdd } from "~icons/lucide/plus";
export { default as IconRemove } from "~icons/lucide/trash-2";
export { default as IconMore } from "~icons/lucide/ellipsis";
export { default as IconSearch } from "~icons/lucide/search";
export { default as IconExternal } from "~icons/lucide/external-link";

export { default as IconCopy } from "~icons/lucide/copy";
export { default as IconInspect } from "~icons/lucide/scan-search";
export { default as IconPause } from "~icons/lucide/pause";
export { default as IconDownload } from "~icons/lucide/download";
/** clear visible output */
export { default as IconClear } from "~icons/lucide/eraser";
/** follow / scroll to newest */
export { default as IconFollow } from "~icons/lucide/arrow-down-to-line";
export { default as IconWrap } from "~icons/lucide/wrap-text";
export { default as IconTimestamp } from "~icons/lucide/clock";
export { default as IconRegex } from "~icons/lucide/regex";
export { default as IconFilter } from "~icons/lucide/list-filter";

/* ------------------------------- Navigation ------------------------------- */
export { default as IconChevronRight } from "~icons/lucide/chevron-right";
export { default as IconChevronDown } from "~icons/lucide/chevron-down";
export { default as IconSidebarOpen } from "~icons/lucide/panel-left-open";
export { default as IconSidebarClose } from "~icons/lucide/panel-left-close";

/* ------------------------------- Domain ----------------------------------- */
/** Compose project (stack of services) */
export { default as IconProjects } from "~icons/lucide/layers";
/** Docker context / engine */
export { default as IconContext } from "~icons/lucide/server";
/** Project root directory */
export { default as IconFolder } from "~icons/lucide/folder";
export { default as IconFolderAdd } from "~icons/lucide/folder-plus";
/** Registry credentials */
export { default as IconRegistry } from "~icons/lucide/key-round";
export { default as IconSettings } from "~icons/lucide/settings";
/** About DockDuck: version, repository, license */
export { default as IconAbout } from "~icons/lucide/info";
/** The GitHub repository */
export { default as IconGithub } from "~icons/lucide/github";
/** The documentation */
export { default as IconDocs } from "~icons/lucide/book-open";
/** Report a problem */
export { default as IconBug } from "~icons/lucide/bug";
/** Compose service */
export { default as IconService } from "~icons/lucide/box";
/** A running container instance */
export { default as IconContainer } from "~icons/lucide/container";
/** Packages workspace: repositories and their scripts */
export { default as IconBranch } from "~icons/lucide/git-branch";
export { default as IconCompare } from "~icons/lucide/git-compare-arrows";
export { default as IconLocate } from "~icons/lucide/locate-fixed";
export { default as IconTag } from "~icons/lucide/tag";
/** Git reading (phase 21): file view with blame, file history, activity */
export { default as IconFileText } from "~icons/lucide/file-text";
export { default as IconFileHistory } from "~icons/lucide/file-clock";
export { default as IconActivity } from "~icons/lucide/chart-column";
export { default as IconBlame } from "~icons/lucide/text-search";
export { default as IconPackages } from "~icons/lucide/package";
/** Databases workspace (not built yet) */
export { default as IconDatabases } from "~icons/lucide/database";
export { default as IconGit } from "~icons/lucide/git-fork";
export { default as IconFolderGit } from "~icons/lucide/folder-git-2";
export { default as IconGitFetch } from "~icons/lucide/cloud-download";
export { default as IconGitPull } from "~icons/lucide/arrow-down-to-line";
export { default as IconGitPush } from "~icons/lucide/arrow-up-from-line";
export { default as IconMerge } from "~icons/lucide/git-merge";
export { default as IconSwap } from "~icons/lucide/arrow-left-right";
export { default as IconDensityCompact } from "~icons/lucide/rows-4";
export { default as IconDensityComfy } from "~icons/lucide/rows-2";

/* ------------------------------- Theme ------------------------------------ */
export { default as IconThemeLight } from "~icons/lucide/sun";
export { default as IconThemeDark } from "~icons/lucide/moon";
export { default as IconThemeSystem } from "~icons/lucide/monitor";

/* ------------------------------- Tabs ------------------------------------- */
export { default as IconCompose } from "~icons/lucide/file-code";
export { default as IconEnv } from "~icons/lucide/file-cog";
export { default as IconLogs } from "~icons/lucide/scroll-text";
export { default as IconTerminal } from "~icons/lucide/square-terminal";
export { default as IconPorts } from "~icons/lucide/cable";

/* ------------------------------- Editors ---------------------------------- */
export { default as IconSave } from "~icons/lucide/save";
export { default as IconUndo } from "~icons/lucide/undo-2";
export { default as IconReveal } from "~icons/lucide/eye";
export { default as IconHide } from "~icons/lucide/eye-off";
export { default as IconSecret } from "~icons/lucide/lock";
export { default as IconCheckFile } from "~icons/lucide/file-check";
export { default as IconTable } from "~icons/lucide/table-2";
export { default as IconRaw } from "~icons/lucide/file-text";

/* ------------------------------- Terminal --------------------------------- */
export { default as IconOpenWindow } from "~icons/lucide/app-window";
export { default as IconUserDefault } from "~icons/lucide/user";
export { default as IconFontSmaller } from "~icons/lucide/a-arrow-down";
export { default as IconFontLarger } from "~icons/lucide/a-arrow-up";

/* ------------------------------- Account ---------------------------------- */
export { default as IconLogout } from "~icons/lucide/log-out";
export { default as IconKey } from "~icons/lucide/key-round";
export { default as IconShield } from "~icons/lucide/shield-check";

/* ------------------------------- Registries ------------------------------- */
export { default as IconSignIn } from "~icons/lucide/log-in";

/* -------------------------------- Palette --------------------------------- */
export { default as IconCommand } from "~icons/lucide/command";
export { default as IconKeyboard } from "~icons/lucide/keyboard";
export { default as IconCornerDownLeft } from "~icons/lucide/corner-down-left";
