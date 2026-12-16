// Called from the main JCEF frame before Coddy reads its browser-wide defaults.
((project) => {
  if (!project || new URLSearchParams(location.search).get("embed") !== "intellij" ||
      window.foxxycodeWorkspaceBound) return;
  window.foxxycodeWorkspaceBound = true;

  // A desktop_workspace handoff is consumed once. On every subsequent new
  // chat Coddy reads the local folder from this cookie, shared across ports.
  const cookie = Object.getOwnPropertyDescriptor(Document.prototype, "cookie");
  if (cookie?.get && cookie.set) {
    const name = "coddy_workspace_dir=";
    Object.defineProperty(document, "cookie", {
      configurable: true,
      get() {
        const parts = cookie.get.call(this).split(/;\s*/).filter(Boolean);
        const index = parts.findIndex((part) => part.startsWith(name));
        let dirs = {};
        if (index >= 0) {
          try {
            dirs = JSON.parse(decodeURIComponent(parts[index].slice(name.length)));
          } catch { /* Treat damaged preferences like an empty folder list. */ }
        }
        const value = name + encodeURIComponent(JSON.stringify({ ...dirs, local: project }));
        parts[index < 0 ? parts.length : index] = value;
        return parts.join("; ");
      },
      set(value) { cookie.set.call(this, value); },
    });
  }

  // An inherited worktree normally redirects to the main checkout. Scope
  // this exception to our own home lookup. Session requests carry headers.
  const url = "/coddy/workspace/context";
  const lookup = url + "?path=" + encodeURIComponent(project);
  const fetch = window.fetch.bind(window);
  window.fetch = (input, init) => {
    if (init || (input !== lookup && input !== url)) return fetch(input, init);
    return fetch(lookup).then(async (response) => {
      // Coddy treats 400 as permission to fall back to the daemon's cwd.
      // A missing IDE project must never send into a different project.
      if (response.status === 400) return new Response(null, { status: 404 });
      if (!response.ok) return response;
      const ctx = await response.clone().json();
      if (!ctx.is_worktree || !ctx.path || ctx.path === ctx.repo_root) return response;
      return new Response(JSON.stringify({ ...ctx, repo_root: ctx.path }), {
        headers: { "Content-Type": "application/json" },
      });
    });
  };
})
