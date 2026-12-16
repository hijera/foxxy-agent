// Only this JCEF document belongs to the project. The server already has its
// --cwd, but Coddy prefers the browser's last folder, shared across ports.
(() => {
  if (new URLSearchParams(location.search).get("embed") !== "intellij" ||
      window.foxxycodeWorkspaceBound) return;
  window.foxxycodeWorkspaceBound = true;

  const cookie = Object.getOwnPropertyDescriptor(Document.prototype, "cookie");
  if (cookie?.get && cookie.set) {
    Object.defineProperty(document, "cookie", {
      configurable: true,
      get() {
        return cookie.get.call(this).replace(/(^|;\s*)coddy_workspace_dir=([^;]*)/, (all, prefix, value) => {
          try {
            const dirs = JSON.parse(decodeURIComponent(value));
            if (!dirs?.local) return all;
            delete dirs.local;
            return prefix + "coddy_workspace_dir=" + encodeURIComponent(JSON.stringify(dirs));
          } catch {
            return all;
          }
        });
      },
      set(value) { cookie.set.call(this, value); },
    });
  }

  // Coddy moves inherited worktrees to their main checkout. Keep the IDE's
  // checkout for the home lookup only. Session reads have a header, explicit
  // picks a query string, and the remote transport uses absolute URLs.
  const fetch = window.fetch.bind(window);
  window.fetch = (input, init) => {
    const result = fetch(input, init);
    if (input !== "/coddy/workspace/context" || init) return result;
    return result.then(async (response) => {
      if (!response.ok) return response;
      const ctx = await response.clone().json();
      if (!ctx.is_worktree || !ctx.path || ctx.path === ctx.repo_root) return response;
      return new Response(JSON.stringify({ ...ctx, repo_root: ctx.path }), {
        headers: { "Content-Type": "application/json" },
      });
    });
  };
})();
