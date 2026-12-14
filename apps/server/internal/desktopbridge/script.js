(() => {
    if (window.__ddDesktop) return;
    window.__ddDesktop = true;
    const base = "/__desktop/";
    const post = (path, body) => fetch(base + path, { method: "POST", body });
    // a link that leaves DockDuck goes to the system browser; a page of ours stays here
    const external = (href) => {
        try {
            const u = new URL(href, location.href);
            return u.origin !== location.origin && /^(https?:|mailto:)$/.test(u.protocol) ? u.href : null;
        } catch {
            return null;
        }
    };
    document.addEventListener(
        "click",
        (e) => {
            const a = e.target instanceof Element ? e.target.closest("a[href]") : null;
            const url = a && external(a.getAttribute("href"));
            if (!url) return;
            e.preventDefault();
            post("open", url);
        },
        true,
    );
    window.open = (href) => {
        const url = href && external(String(href));
        if (url) post("open", url);
        return null;
    };
    // WebKit's own clipboard works inside a click and refuses outside one (and asks before a read):
    // try it first, and only when it refuses go through the host
    const clip = navigator.clipboard;
    if (clip) {
        const nativeWrite = clip.writeText.bind(clip);
        const nativeRead = clip.readText.bind(clip);
        clip.writeText = async (text) => {
            try {
                return await nativeWrite(text);
            } catch {
                const r = await post("clipboard", String(text));
                if (!r.ok) throw new Error("clipboard unavailable");
            }
        };
        clip.readText = async () => {
            try {
                return await nativeRead();
            } catch {
                const r = await fetch(base + "clipboard");
                if (!r.ok) throw new Error("clipboard unavailable");
                return r.text();
            }
        };
    }
    window.__ddLog = (msg) => post("log", String(msg)).catch(() => {});
})();
