// Browser session helpers. The admin JWT lives in an HttpOnly cookie set by the
// Go backend; JavaScript never reads or stores it. Only a legacy localStorage
// entry from older releases is cleaned up on logout/upgrade.
const LEGACY_TOKEN_KEY = "artex_token";

export interface CurrentUser {
  id: string;
  name: string;
  username: string;
  email: string;
  avatar: string;
  role: string;
}

const SINGLE_USER: CurrentUser = {
  id: "1",
  name: "ARTEX",
  username: "ARTEX",
  email: "",
  avatar: "",
  role: "operator",
};

export const auth = {
  async isAuthenticated(): Promise<boolean> {
    if (process.env.NEXT_PUBLIC_MOCK === "1") return true;
    try {
      const response = await fetch("/api/auth/session", {
        credentials: "same-origin",
        cache: "no-store",
      });
      if (!response.ok) return false;
      const payload = (await response.json()) as { authenticated?: boolean };
      return payload.authenticated === true;
    } catch {
      return false;
    }
  },

  // Clears the server-side HttpOnly cookie (and any legacy JS-readable token).
  async logout(): Promise<void> {
    this.clearLegacyToken();
    try {
      await fetch("/api/auth/logout", {
        method: "POST",
        credentials: "same-origin",
        keepalive: true,
      });
    } catch {
      // Navigation still proceeds; an unreachable server will reject requests.
    }
  },

  clearLegacyToken(): void {
    if (typeof window !== "undefined") localStorage.removeItem(LEGACY_TOKEN_KEY);
  },

  // The deployment is single-user; keep the account label stable without
  // decoding a token that is no longer available to JavaScript.
  getCurrentUser(): CurrentUser {
    return SINGLE_USER;
  },
};
