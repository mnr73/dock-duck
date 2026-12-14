import { api } from "./client";
import type { About, DesktopSettings } from "./types";

export const aboutApi = {
    get: () => api.get<About>("/about"),
};

export const desktopApi = {
    get: () => api.get<DesktopSettings>("/desktop"),
    update: (patch: Partial<DesktopSettings>) =>
        api.put<DesktopSettings>("/desktop", patch),
};
