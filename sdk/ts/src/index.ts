/**
 * Zeal Account — browser SDK (BFF model).
 *
 * Thin client for a Go backend that mounts the Zeal Account BFF Handler
 * (see sdk/go). The browser never touches a token: it only redirects to
 * /login and reads the Persona from /me over the session cookie.
 *
 * `sub` on the returned Persona is the PERSONA ID — the contract.
 */

export interface Persona {
  /** Persona ID — your primary key for the user. */
  sub: string;
  /** Login account that owns the persona (grouping only). */
  accountId?: string;
  name?: string;
  identity?: string | null;
  /** Trust only verified identities. */
  identityVerified?: boolean;
}

export interface ZealAuthConfig {
  /** Base path where the Go BFF Handler is mounted. Default "/auth". */
  apiBase?: string;
  /** Called when a request comes back unauthenticated (401). */
  onUnauthenticated?: () => void;
}

export interface ZealAuth {
  /** Redirect the browser to start login. Pass `next` to return there after. */
  login(next?: string): void;
  /** Fetch the current Persona (null when logged out). Caches and notifies. */
  getSession(): Promise<Persona | null>;
  /** Alias of getSession — re-fetch and notify subscribers. */
  refresh(): Promise<Persona | null>;
  /** End the session (POST /logout) and clear local state. */
  logout(): Promise<void>;
  /** Subscribe to Persona changes. Returns an unsubscribe function. */
  onAuthStateChanged(cb: (persona: Persona | null) => void): () => void;
}

export function createZealAuth(config: ZealAuthConfig = {}): ZealAuth {
  const apiBase = (config.apiBase ?? "/auth").replace(/\/$/, "");
  let persona: Persona | null = null;
  let loaded = false;
  const subs = new Set<(p: Persona | null) => void>();

  const notify = () => {
    for (const cb of subs) cb(persona);
  };

  const setPersona = (p: Persona | null) => {
    persona = p;
    loaded = true;
    notify();
  };

  const fetchMe = async (): Promise<Persona | null> => {
    const res = await fetch(`${apiBase}/me`, { credentials: "include" });
    if (res.status === 401) {
      setPersona(null);
      config.onUnauthenticated?.();
      return null;
    }
    if (!res.ok) {
      // Transient server error: keep the last known Persona rather than
      // falsely logging the user out.
      return persona;
    }
    const p = (await res.json()) as Persona;
    setPersona(p);
    return p;
  };

  // Re-fetch when the tab regains focus/visibility (the cookie may have
  // been refreshed or the session ended in another tab).
  const revalidate = () => {
    if (document.visibilityState === "visible") void fetchMe();
  };
  if (typeof window !== "undefined") {
    window.addEventListener("focus", revalidate);
    document.addEventListener("visibilitychange", revalidate);
  }

  return {
    login(next?: string) {
      const q = next ? `?next=${encodeURIComponent(next)}` : "";
      // Full navigation — /login is a Go route, not an SPA route.
      window.location.assign(`${apiBase}/login${q}`);
    },

    getSession() {
      if (loaded) return Promise.resolve(persona);
      return fetchMe();
    },

    refresh() {
      return fetchMe();
    },

    async logout() {
      await fetch(`${apiBase}/logout`, {
        method: "POST",
        credentials: "include",
        headers: { Accept: "application/json" },
      });
      setPersona(null);
    },

    onAuthStateChanged(cb) {
      subs.add(cb);
      // Emit current state immediately (null until the first getSession).
      cb(persona);
      return () => subs.delete(cb);
    },
  };
}
