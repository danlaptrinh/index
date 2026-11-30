import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowDownLeft, ArrowUpRight, PlusCircle, RefreshCw, ShoppingBag, Wallet } from 'lucide-react';
import { api, type Order, type WalletTransaction } from '../lib/api';
import { useAuth } from '../context/AuthContext';
import { formatDateTime, formatVND } from '../lib/format';
import { OrdersTable } from '../components/OrdersTable';

interface OrdersPageProps {
  onOpenDeposit: () => void;
  refreshSignal: number;
}

export function OrdersPage({ onOpenDeposit, refreshSignal }: OrdersPageProps) {
  const { user, homeproxyAccount, balanceSource, refreshBalance, loading: authLoading } = useAuth();
  const [tab, setTab] = useState<'orders' | 'wallet'>('orders');
  const [orders, setOrders] = useState<Order[]>([]);
  const [transactions, setTransactions] = useState<WalletTransaction[]>([]);
  const [loading, setLoading] = useState(false);
  const [syncingBalance, setSyncingBalance] = useState(false);

  const fetchData = useCallback(async () => {
    if (!user) return;
    setLoading(true);
    try {
      const [ordRes, txRes] = await Promise.all([api.getOrders(), api.getWalletTransactions()]);
      setOrders(ordRes.orders);
      setTransactions(txRes.transactions);
    } finally {
      setLoading(false);
    }
  }, [user]);

  useEffect(() => {
    void fetchData();
  }, [fetchData, refreshSignal]);

  const handleRefreshBalance = async () => {
    setSyncingBalance(true);
    try {
      await refreshBalance(true);
    } finally {
      setSyncingBalance(false);
    }
  };

  if (authLoading) {
    return (
      <main className="mx-auto max-w-7xl px-4 py-10 text-sm text-slate-500">
        Đang kiểm tra phiên đăng nhập...
      </main>
    );
  }

  if (!user) {
    return (
      <main className="mx-auto max-w-xl px-4 py-14 text-center">
        <div className="rounded-2xl border border-slate-200 bg-white p-8 shadow-sm">
          <Wallet className="mx-auto h-10 w-10 text-emerald-600" />
          <h1 className="mt-3 text-xl font-bold text-slate-900">Đăng nhập để xem Đơn hàng &amp; Ví</h1>
          <p className="mt-1.5 text-sm text-slate-600">
            Quản lý các gói proxy đã mua, nạp tiền VietQR và theo dõi biến động số dư.
          </p>
          <div className="mt-5 flex justify-center gap-3">
            <Link
              to="/login"
              className="rounded-lg bg-emerald-600 px-5 py-2.5 text-sm font-semibold text-white hover:bg-emerald-700"
            >
              Đăng nhập
            </Link>
            <Link
              to="/register"
              className="rounded-lg border border-slate-300 px-5 py-2.5 text-sm font-semibold text-slate-700 hover:bg-slate-50"
            >
              Tạo tài khoản
            </Link>
          </div>
        </div>
      </main>
    );
  }

  return (
    <main className="mx-auto max-w-7xl space-y-6 px-4 py-6 sm:px-6">
      <section className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm">
        <div>
          <p className="text-xs font-semibold tracking-wide text-slate-500 uppercase">
            Tài khoản: {user.fullName} ({user.email})
          </p>
          <h1 className="mt-1 text-2xl font-bold text-slate-900">Đơn hàng &amp; Ví tiền</h1>
          {balanceSource === 'homeproxy' && homeproxyAccount && (
            <p className="mt-1 text-xs text-slate-600">
              Đang đồng bộ trực tiếp từ ví HomeProxy:{' '}
              <strong className="font-mono text-slate-800">{homeproxyAccount.merchantCode}</strong> •{' '}
              {homeproxyAccount.email}
            </p>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-2.5">
            <div className="text-xs font-medium text-emerald-800">
              {balanceSource === 'homeproxy' ? 'Số dư thật trên HomeProxy' : 'Số dư khả dụng'}
            </div>
            <div className="text-xl font-extrabold text-emerald-700 tabular-nums">
              {formatVND(user.balance)}
            </div>
          </div>
          {balanceSource === 'homeproxy' && (
            <button
              type="button"
              onClick={() => void handleRefreshBalance()}
              disabled={syncingBalance}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-3 text-sm font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            >
              <RefreshCw className={`h-4 w-4 ${syncingBalance ? 'animate-spin' : ''}`} />
              Làm mới số dư
            </button>
          )}
          <button
            type="button"
            onClick={onOpenDeposit}
            className="inline-flex items-center gap-2 rounded-xl bg-emerald-600 px-4 py-3 text-sm font-semibold text-white shadow-sm hover:bg-emerald-700"
          >
            <PlusCircle className="h-4 w-4" />
            Nạp tiền vào ví
          </button>
        </div>
      </section>

      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={() => setTab('orders')}
          className={`inline-flex items-center gap-2 rounded-lg px-4 py-2 text-sm font-semibold ${
            tab === 'orders'
              ? 'bg-slate-900 text-white'
              : 'border border-slate-200 bg-white text-slate-700 hover:bg-slate-50'
          }`}
        >
          <ShoppingBag className="h-4 w-4" />
          Đơn hàng đã mua ({orders.length})
        </button>
        <button
          type="button"
          onClick={() => setTab('wallet')}
          className={`inline-flex items-center gap-2 rounded-lg px-4 py-2 text-sm font-semibold ${
            tab === 'wallet'
              ? 'bg-slate-900 text-white'
              : 'border border-slate-200 bg-white text-slate-700 hover:bg-slate-50'
          }`}
        >
          <Wallet className="h-4 w-4" />
          Biến động số dư ({transactions.length})
        </button>
      </div>

      {loading ? (
        <div className="rounded-2xl border border-slate-200 bg-white p-8 text-center text-sm text-slate-500">
          Đang tải dữ liệu...
        </div>
      ) : tab === 'orders' ? (
        orders.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 bg-white p-10 text-center">
            <p className="text-sm text-slate-600">Bạn chưa có đơn hàng mua proxy nào.</p>
            <Link
              to="/"
              className="mt-3 inline-block rounded-lg bg-emerald-600 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-700"
            >
              Xem bảng giá &amp; Mua Proxy
            </Link>
          </div>
        ) : (
          <OrdersTable orders={orders} />
        )
      ) : transactions.length === 0 ? (
        <div className="rounded-2xl border border-slate-200 bg-white p-10 text-center text-sm text-slate-500">
          Chưa có giao dịch nạp tiền hoặc thanh toán nào.
        </div>
      ) : (
        <div className="space-y-2">
          {transactions.map((tx) => {
            const isCredit = tx.amount > 0;
            return (
              <div
                key={tx.id}
                className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3.5"
              >
                <div className="flex items-center gap-3">
                  <span
                    className={`flex h-9 w-9 items-center justify-center rounded-lg ${
                      isCredit ? 'bg-emerald-50 text-emerald-600' : 'bg-rose-50 text-rose-600'
                    }`}
                  >
                    {isCredit ? (
                      <ArrowDownLeft className="h-4 w-4" />
                    ) : (
                      <ArrowUpRight className="h-4 w-4" />
                    )}
                  </span>
                  <div>
                    <div className="text-sm font-semibold text-slate-900">{tx.description}</div>
                    <div className="text-xs text-slate-500">
                      <span className="font-mono">{tx.txCode}</span> • {formatDateTime(tx.createdAt)}
                    </div>
                  </div>
                </div>
                <div className="text-right">
                  <div
                    className={`text-sm font-bold tabular-nums ${
                      isCredit ? 'text-emerald-700' : 'text-rose-600'
                    }`}
                  >
                    {isCredit ? '+' : ''}
                    {formatVND(tx.amount)}
                  </div>
                  <div className="text-xs text-slate-500 tabular-nums">
                    Số dư sau: {formatVND(tx.balanceAfter)}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </main>
  );
}
