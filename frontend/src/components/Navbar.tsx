import { useState } from 'react';
import { Link, NavLink, useNavigate } from 'react-router-dom';
import { Globe, Link2, LogOut, RefreshCw, ShoppingBag, UserPlus, Wallet } from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { formatVND } from '../lib/format';

interface NavbarProps {
  onOpenDeposit: () => void;
}

export function Navbar({ onOpenDeposit }: NavbarProps) {
  const { user, balanceSource, refreshBalance, logout } = useAuth();
  const navigate = useNavigate();
  const [syncing, setSyncing] = useState(false);

  const handleLogout = async () => {
    await logout();
    navigate('/login');
  };

  const handleRefreshBalance = async () => {
    setSyncing(true);
    try {
      await refreshBalance(true);
    } finally {
      setSyncing(false);
    }
  };

  const navLinkClass = ({ isActive }: { isActive: boolean }) =>
    `inline-flex items-center gap-1.5 whitespace-nowrap rounded-lg px-2.5 py-1.5 text-sm font-medium transition-colors ${
      isActive
        ? 'bg-emerald-50 text-emerald-700'
        : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900'
    }`;

  return (
    <header className="sticky top-0 z-30 border-b border-slate-200 bg-white/95 backdrop-blur">
      <div className="mx-auto flex max-w-7xl items-center justify-between gap-3 px-4 py-2.5 sm:px-6">
        <div className="flex items-center gap-4 lg:gap-5">
          <Link to="/" className="flex shrink-0 items-center gap-2.5">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-600 text-white shadow-sm">
              <Globe className="h-5 w-5" />
            </span>
            <div>
              <span className="block text-sm font-bold tracking-tight text-slate-900 sm:text-base">
                HomeProxy Store
              </span>
              <span className="hidden text-[11px] font-medium text-slate-500 xl:block">
                Đại lý Proxy Dân cư &amp; Datacenter
              </span>
            </div>
          </Link>

          <nav aria-label="Điều hướng chính" className="hidden items-center gap-1 md:flex">
            <NavLink to="/" end className={navLinkClass}>
              <ShoppingBag className="h-4 w-4" />
              Mua Proxy
            </NavLink>
            <NavLink to="/orders" className={navLinkClass}>
              <Wallet className="h-4 w-4" />
              Đơn hàng
            </NavLink>
            <NavLink to="/rotate" className={navLinkClass}>
              <RefreshCw className="h-4 w-4" />
              Xoay IP
            </NavLink>
            <NavLink to="/indexer" className={navLinkClass}>
              <Link2 className="h-4 w-4" />
              Index Link
            </NavLink>
          </nav>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {user ? (
            <>
              <div className="inline-flex items-center overflow-hidden rounded-lg border border-emerald-200 bg-emerald-50">
                <button
                  type="button"
                  onClick={onOpenDeposit}
                  className="inline-flex items-center gap-1.5 whitespace-nowrap px-2.5 py-1.5 text-sm font-semibold text-emerald-800 transition hover:bg-emerald-100"
                  title={
                    balanceSource === 'homeproxy'
                      ? 'Số dư thật trên tài khoản HomeProxy — bấm để nạp thêm'
                      : 'Bấm để nạp tiền vào ví'
                  }
                >
                  <Wallet className="h-4 w-4 text-emerald-600" />
                  <span className="tabular-nums">{formatVND(user.balance)}</span>
                  <span className="rounded bg-emerald-600 px-1.5 py-0.5 text-[11px] font-bold text-white">
                    + Nạp
                  </span>
                </button>
                {balanceSource === 'homeproxy' && (
                  <button
                    type="button"
                    onClick={() => void handleRefreshBalance()}
                    disabled={syncing}
                    className="border-l border-emerald-200 px-2 py-2 text-emerald-700 transition hover:bg-emerald-100 disabled:opacity-50"
                    aria-label="Đồng bộ lại số dư HomeProxy"
                    title="Đồng bộ lại số dư HomeProxy"
                  >
                    <RefreshCw className={`h-3.5 w-3.5 ${syncing ? 'animate-spin' : ''}`} />
                  </button>
                )}
              </div>

              <Link
                to="/orders"
                className="hidden max-w-[140px] truncate rounded-lg px-2 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-100 xl:inline-block"
                title={user.fullName}
              >
                {user.fullName}
              </Link>

              <button
                type="button"
                onClick={handleLogout}
                className="inline-flex items-center gap-1.5 whitespace-nowrap rounded-lg border border-slate-200 px-2.5 py-1.5 text-sm font-medium text-slate-600 transition hover:bg-slate-100 hover:text-slate-900"
                aria-label="Đăng xuất"
              >
                <LogOut className="h-4 w-4" />
                <span className="hidden lg:inline">Đăng xuất</span>
              </button>
            </>
          ) : (
            <>
              <Link
                to="/login"
                className="whitespace-nowrap rounded-lg border border-slate-200 px-3 py-1.5 text-sm font-medium text-slate-700 transition hover:bg-slate-100"
              >
                Đăng nhập
              </Link>
              <Link
                to="/register"
                className="inline-flex items-center gap-1.5 whitespace-nowrap rounded-lg bg-emerald-600 px-3 py-1.5 text-sm font-semibold text-white shadow-sm transition hover:bg-emerald-700"
              >
                <UserPlus className="h-4 w-4" />
                Đăng ký
              </Link>
            </>
          )}
        </div>
      </div>

      {/* Mobile navigation strip */}
      <nav
        aria-label="Điều hướng di động"
        className="flex items-center gap-1 overflow-x-auto border-t border-slate-100 px-4 py-1.5 md:hidden"
      >
        <NavLink to="/" end className={navLinkClass}>
          Mua Proxy
        </NavLink>
        <NavLink to="/orders" className={navLinkClass}>
          Đơn hàng
        </NavLink>
        <NavLink to="/rotate" className={navLinkClass}>
          Xoay IP
        </NavLink>
        <NavLink to="/indexer" className={navLinkClass}>
          Index Link
        </NavLink>
      </nav>
    </header>
  );
}
