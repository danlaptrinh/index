import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  CheckCircle2,
  LayoutGrid,
  RefreshCw,
  Search,
  Server,
  Shield,
  ShoppingCart,
  Table2,
  Zap,
} from 'lucide-react';
import { api, ApiError, type Order, type Product, type ProductsResponse } from '../lib/api';
import { formatDateTime, formatDuration, formatVND } from '../lib/format';
import { PurchaseDialog } from '../components/PurchaseDialog';
import { ProxyTable } from '../components/ProxyTable';

interface StorePageProps {
  onOpenDeposit: () => void;
}

export function StorePage({ onOpenDeposit }: StorePageProps) {
  const [data, setData] = useState<ProductsResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState('');

  const [typeFilter, setTypeFilter] = useState<'all' | 'static' | 'rotate'>('all');
  const [providerFilter, setProviderFilter] = useState<string>('ALL');
  const [searchQuery, setSearchQuery] = useState('');
  const [viewMode, setViewMode] = useState<'cards' | 'table'>('cards');

  const [selectedProduct, setSelectedProduct] = useState<Product | null>(null);
  const [recentOrder, setRecentOrder] = useState<Order | null>(null);

  const loadProducts = async (forceRefresh = false) => {
    if (forceRefresh) setRefreshing(true);
    else setLoading(true);
    setError('');
    try {
      const res = await api.getProducts('all', forceRefresh);
      setData(res);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể tải danh sách gói proxy từ hệ thống');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    void loadProducts(false);
  }, []);

  const filteredProducts = useMemo(() => {
    const list = data?.products ?? [];
    const q = searchQuery.trim().toLowerCase();
    return list.filter((p) => {
      if (typeFilter === 'static' && p.categoryType !== 1) return false;
      if (typeFilter === 'rotate' && p.categoryType !== 2) return false;
      if (providerFilter !== 'ALL' && p.provider !== providerFilter) return false;
      if (q) {
        const hay = `${p.name} ${p.description} ${p.provider} ${p.categoryName}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [data, typeFilter, providerFilter, searchQuery]);

  const summary = data?.summary;

  return (
    <main className="mx-auto max-w-7xl space-y-6 px-4 py-6 sm:px-6">
      {/* Compact Storefront Banner */}
      <section className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm">
        <div className="flex flex-col justify-between gap-6 lg:flex-row lg:items-center">
          <div className="max-w-2xl space-y-2">
            <div className="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-700">
              <Zap className="h-3.5 w-3.5" />
              Đồng bộ bảng giá trực tiếp từ HomeProxy
            </div>
            <h1 className="text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">
              Thông tin &amp; Bảng giá mua Proxy
            </h1>
            <p className="text-sm leading-relaxed text-slate-600">
              Cung cấp đầy đủ Proxy Dân Cư Tĩnh, Proxy Datacenter VN/US và Proxy Xoay IP tự động
              qua Key API. Hỗ trợ HTTP/SOCKS5, IP sạch chuyên chạy tool, nuôi tài khoản và SEO.
            </p>
          </div>

          <div className="grid grid-cols-3 gap-3 text-center sm:min-w-[340px]">
            <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-3">
              <div className="text-xs font-medium text-slate-500">Tổng gói</div>
              <div className="mt-1 text-xl font-bold text-slate-900 tabular-nums">
                {summary?.total ?? '—'}
              </div>
            </div>
            <div className="rounded-xl border border-sky-200 bg-sky-50 px-3 py-3">
              <div className="text-xs font-medium text-sky-700">Proxy Tĩnh</div>
              <div className="mt-1 text-xl font-bold text-sky-900 tabular-nums">
                {summary?.staticCount ?? '—'}
              </div>
            </div>
            <div className="rounded-xl border border-indigo-200 bg-indigo-50 px-3 py-3">
              <div className="text-xs font-medium text-indigo-700">Proxy Xoay</div>
              <div className="mt-1 text-xl font-bold text-indigo-900 tabular-nums">
                {summary?.rotateCount ?? '—'}
              </div>
            </div>
          </div>
        </div>

        {/* Highlights row */}
        <div className="mt-5 grid gap-3 border-t border-slate-100 pt-4 text-xs text-slate-600 sm:grid-cols-3">
          <div className="flex items-center gap-2">
            <Server className="h-4 w-4 shrink-0 text-emerald-600" />
            <span>Đa dạng nhà mạng: VNPT, Mobifone, CMC, US &amp; HomeProxy</span>
          </div>
          <div className="flex items-center gap-2">
            <Shield className="h-4 w-4 shrink-0 text-emerald-600" />
            <span>Thanh toán qua ví nội bộ, trừ tiền an toàn theo giao dịch</span>
          </div>
          <div className="flex items-center justify-between gap-2 sm:justify-end">
            <span>
              Cập nhật: {summary?.syncedAt ? formatDateTime(summary.syncedAt) : 'Đang đồng bộ...'}
            </span>
            <button
              type="button"
              onClick={() => void loadProducts(true)}
              disabled={refreshing}
              className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />
              Làm mới
            </button>
          </div>
        </div>
      </section>

      {recentOrder && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900"
        >
          <div className="flex items-center gap-2">
            <CheckCircle2 className="h-5 w-5 shrink-0 text-emerald-600" />
            <span>
              Đã tạo đơn <strong className="font-mono">{recentOrder.orderCode}</strong> (
              {recentOrder.productName} × {recentOrder.quantity}) — Tổng{' '}
              <strong className="tabular-nums">{formatVND(recentOrder.totalAmount)}</strong>.
            </span>
          </div>
          <Link to="/orders" className="font-semibold text-emerald-700 underline">
            Xem trong Đơn hàng &amp; Ví
          </Link>
        </div>
      )}

      {/* Filters & View Switch */}
      <section className="flex flex-col gap-3 rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="Lọc theo loại proxy">
            {[
              { key: 'all', label: 'Tất cả gói' },
              { key: 'static', label: 'Proxy Tĩnh' },
              { key: 'rotate', label: 'Proxy Xoay' },
            ].map((tab) => (
              <button
                key={tab.key}
                type="button"
                onClick={() => setTypeFilter(tab.key as 'all' | 'static' | 'rotate')}
                className={`rounded-lg px-3.5 py-2 text-sm font-semibold transition ${
                  typeFilter === tab.key
                    ? 'bg-slate-900 text-white'
                    : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
                }`}
              >
                {tab.label}
              </button>
            ))}
          </div>

          <div className="flex flex-1 items-center justify-end gap-2 sm:flex-initial">
            <div className="relative w-full sm:w-64">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-400" />
              <input
                id="proxy-search"
                name="search"
                type="search"
                enterKeyHint="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder="Tìm gói, nhà mạng..."
                aria-label="Tìm kiếm gói proxy"
                className="w-full rounded-lg border border-slate-300 py-2 pr-3 pl-9 text-sm focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 focus:outline-none"
              />
            </div>

            <div className="inline-flex rounded-lg border border-slate-200 p-0.5">
              <button
                type="button"
                onClick={() => setViewMode('cards')}
                className={`rounded-md p-1.5 ${
                  viewMode === 'cards' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
                }`}
                aria-label="Hiển thị dạng thẻ"
                title="Dạng thẻ"
              >
                <LayoutGrid className="h-4 w-4" />
              </button>
              <button
                type="button"
                onClick={() => setViewMode('table')}
                className={`rounded-md p-1.5 ${
                  viewMode === 'table' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100'
                }`}
                aria-label="Hiển thị dạng bảng chi tiết"
                title="Bảng giá chi tiết"
              >
                <Table2 className="h-4 w-4" />
              </button>
            </div>
          </div>
        </div>

        {summary && summary.providers.length > 0 && (
          <div className="flex flex-wrap items-center gap-1.5 border-t border-slate-100 pt-3">
            <span className="mr-1 text-xs font-medium text-slate-500">Nhà mạng:</span>
            <button
              type="button"
              onClick={() => setProviderFilter('ALL')}
              className={`rounded-full px-2.5 py-1 text-xs font-semibold transition ${
                providerFilter === 'ALL'
                  ? 'bg-emerald-600 text-white'
                  : 'bg-slate-100 text-slate-600 hover:bg-slate-200'
              }`}
            >
              Tất cả
            </button>
            {summary.providers.map((prov) => (
              <button
                key={prov}
                type="button"
                onClick={() => setProviderFilter(prov)}
                className={`rounded-full px-2.5 py-1 text-xs font-semibold transition ${
                  providerFilter === prov
                    ? 'bg-emerald-600 text-white'
                    : 'bg-slate-100 text-slate-600 hover:bg-slate-200'
                }`}
              >
                {prov}
              </button>
            ))}
          </div>
        )}
      </section>

      {/* Catalog Body */}
      {loading ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {[1, 2, 3, 4, 5, 6].map((i) => (
            <div
              key={i}
              className="h-56 animate-pulse rounded-2xl border border-slate-200 bg-white p-5"
            />
          ))}
        </div>
      ) : error ? (
        <div className="rounded-2xl border border-red-200 bg-red-50 p-6 text-center text-sm text-red-700">
          <p className="font-semibold">{error}</p>
          <button
            type="button"
            onClick={() => void loadProducts(true)}
            className="mt-3 rounded-lg bg-red-600 px-4 py-2 text-xs font-semibold text-white hover:bg-red-700"
          >
            Thử tải lại
          </button>
        </div>
      ) : filteredProducts.length === 0 ? (
        <div className="rounded-2xl border border-slate-200 bg-white p-10 text-center text-sm text-slate-500">
          Không có gói proxy nào khớp với bộ lọc hiện tại.
        </div>
      ) : viewMode === 'table' ? (
        <ProxyTable products={filteredProducts} onSelect={setSelectedProduct} />
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {filteredProducts.map((p) => {
            const discountPct =
              p.originPrice > p.price
                ? Math.round(((p.originPrice - p.price) / p.originPrice) * 100)
                : 0;
            return (
              <article
                key={p.id}
                className="flex flex-col justify-between rounded-2xl border border-slate-200 bg-white p-5 shadow-sm transition hover:border-emerald-300 hover:shadow-md"
              >
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span
                      className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                        p.categoryType === 2
                          ? 'bg-indigo-50 text-indigo-700'
                          : 'bg-sky-50 text-sky-700'
                      }`}
                    >
                      {p.typeLabel}
                    </span>
                    <span className="rounded-md bg-slate-100 px-2 py-0.5 text-xs font-bold text-slate-700">
                      {p.provider || 'VN'}
                    </span>
                  </div>

                  <h2 className="mt-3 text-lg font-bold text-slate-900">{p.name}</h2>
                  <p className="mt-1 text-sm text-slate-600">{p.description}</p>

                  <dl className="mt-4 grid grid-cols-2 gap-2 rounded-xl bg-slate-50 p-3 text-xs">
                    <div>
                      <dt className="text-slate-500">Danh mục</dt>
                      <dd className="mt-0.5 font-semibold text-slate-800">
                        {p.categoryName || p.typeLabel}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-slate-500">Chu kỳ sử dụng</dt>
                      <dd className="mt-0.5 font-semibold text-slate-800">
                        {formatDuration(p.period, p.unit)}
                      </dd>
                    </div>
                  </dl>
                </div>

                <div className="mt-5 flex items-end justify-between gap-3 border-t border-slate-100 pt-4">
                  <div>
                    <div className="flex items-baseline gap-2">
                      <span className="text-xl font-extrabold text-emerald-700 tabular-nums">
                        {formatVND(p.price)}
                      </span>
                      <span className="text-xs text-slate-500">
                        / {formatDuration(p.period, p.unit)}
                      </span>
                    </div>
                    {discountPct > 0 && (
                      <div className="mt-0.5 flex items-center gap-1.5 text-xs">
                        <span className="text-slate-400 line-through tabular-nums">
                          {formatVND(p.originPrice)}
                        </span>
                        <span className="rounded bg-rose-50 px-1.5 py-0.5 font-semibold text-rose-600">
                          -{discountPct}%
                        </span>
                      </div>
                    )}
                  </div>

                  <button
                    type="button"
                    onClick={() => setSelectedProduct(p)}
                    className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-emerald-700"
                  >
                    <ShoppingCart className="h-4 w-4" />
                    Mua ngay
                  </button>
                </div>
              </article>
            );
          })}
        </div>
      )}

      <PurchaseDialog
        product={selectedProduct}
        orderMode={summary?.orderMode ?? 'sandbox'}
        onClose={() => setSelectedProduct(null)}
        onOpenDeposit={onOpenDeposit}
        onSuccess={(order) => setRecentOrder(order)}
      />
    </main>
  );
}
