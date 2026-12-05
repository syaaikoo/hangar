import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api } from "./api";
import type { Health, User } from "./types";

interface AuthState {
  loading: boolean;
  user: User | null;
  health: Health | null;
  login: (username: string, password: string) => Promise<void>;
  setup: (username: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<void>;
}

const AuthCtx = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [loading, setLoading] = useState(true);
  const [user, setUser] = useState<User | null>(null);
  const [health, setHealth] = useState<Health | null>(null);

  const loadHealth = useCallback(async () => {
    try {
      setHealth(await api.get<Health>("/health"));
    } catch {
      /* ignore */
    }
  }, []);

  const refresh = useCallback(async () => {
    await loadHealth();
    try {
      setUser(await api.get<User>("/me"));
    } catch {
      setUser(null);
    }
    setLoading(false);
  }, [loadHealth]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const login = useCallback(async (username: string, password: string) => {
    const u = await api.post<User>("/login", { username, password });
    setUser(u);
    await loadHealth();
  }, [loadHealth]);

  const setup = useCallback(async (username: string, password: string) => {
    const u = await api.post<User>("/setup", { username, password });
    setUser(u);
    await loadHealth();
  }, [loadHealth]);

  const logout = useCallback(async () => {
    try {
      await api.post("/logout");
    } finally {
      setUser(null);
    }
  }, []);

  return (
    <AuthCtx.Provider value={{ loading, user, health, login, setup, logout, refresh }}>
      {children}
    </AuthCtx.Provider>
  );
}

export function useAuth() {
  const ctx = useContext(AuthCtx);
  if (!ctx) throw new Error("useAuth harus dipakai di dalam AuthProvider");
  return ctx;
}
