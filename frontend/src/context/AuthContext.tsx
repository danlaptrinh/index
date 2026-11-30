import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react';
import { api, type AuthResponse, type HomeProxyAccount, type User } from '../lib/api';

interface AuthContextValue {
  user: User | null;
  homeproxyAccount: HomeProxyAccount | null;
  balanceSource: string;
  loading: boolean;
  setUser: (user: User | null) => void;
  applyAuth: (res: AuthResponse) => void;
  updateBalance: (balance: number) => void;
  refreshBalance: (forceRefresh?: boolean) => Promise<void>;
  refreshUser: () => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [homeproxyAccount, setHomeproxyAccount] = useState<HomeProxyAccount | null>(null);
  const [balanceSource, setBalanceSource] = useState<string>('homeproxy');
  const [loading, setLoading] = useState(true);

  const applyAuth = useCallback((res: AuthResponse) => {
    setUser(res.user);
    setBalanceSource(res.balanceSource ?? 'local');
    setHomeproxyAccount(res.homeproxyAccount ?? null);
  }, []);

  const refreshUser = useCallback(async () => {
    try {
      const res = await api.me();
      applyAuth(res);
    } catch {
      setUser(null);
      setHomeproxyAccount(null);
    } finally {
      setLoading(false);
    }
  }, [applyAuth]);

  useEffect(() => {
    void refreshUser();
  }, [refreshUser]);

  const updateBalance = useCallback((balance: number) => {
    setUser((prev) => (prev ? { ...prev, balance } : null));
    setHomeproxyAccount((prev) => (prev ? { ...prev, balance } : null));
  }, []);

  const refreshBalance = useCallback(async (forceRefresh = true) => {
    const res = await api.getHomeProxyAccount(forceRefresh);
    setHomeproxyAccount(res.account);
    setBalanceSource('homeproxy');
    setUser((prev) => (prev ? { ...prev, balance: res.account.balance } : null));
  }, []);

  const logout = useCallback(async () => {
    try {
      await api.logout();
    } finally {
      setUser(null);
      setHomeproxyAccount(null);
    }
  }, []);

  return (
    <AuthContext.Provider
      value={{
        user,
        homeproxyAccount,
        balanceSource,
        loading,
        setUser,
        applyAuth,
        updateBalance,
        refreshBalance,
        refreshUser,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used within AuthProvider');
  return ctx;
}
