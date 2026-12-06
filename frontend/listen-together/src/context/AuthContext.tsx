import { createContext, useCallback, useMemo, useState, type ReactNode } from "react";

export type AuthContextValue = {
  isAuthenticated: boolean;
  token: string | null;
  username: string | null;
  login: (token: string, username: string) => void;
  logout: () => void;
};

export const AuthContext = createContext<AuthContextValue | null>(null);

function getUsableSession() {
  const token = sessionStorage.getItem("auth_token");
  if (!token) return null;
  try {
    const encoded = token.split(".")[1];
    if (!encoded) throw new Error("Malformed token");
    const payload = JSON.parse(atob(encoded.replace(/-/g, "+").replace(/_/g, "/"))) as { exp?: unknown };
    if (typeof payload.exp !== "number" || payload.exp * 1000 <= Date.now()) throw new Error("Expired token");
    return token;
  } catch {
    sessionStorage.removeItem("auth_token");
    sessionStorage.removeItem("auth_username");
    return null;
  }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [token, setToken] = useState(getUsableSession);
  const [username, setUsername] = useState(() => sessionStorage.getItem("auth_username"));

  const login = useCallback((nextToken: string, nextUsername: string) => {
    sessionStorage.setItem("auth_token", nextToken);
    sessionStorage.setItem("auth_username", nextUsername);
    setToken(nextToken);
    setUsername(nextUsername);
  }, []);

  const logout = useCallback(() => {
    sessionStorage.removeItem("auth_token");
    sessionStorage.removeItem("auth_username");
    setToken(null);
    setUsername(null);
  }, []);

  const value = useMemo(() => ({ isAuthenticated: Boolean(token), token, username, login, logout }), [token, username, login, logout]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
