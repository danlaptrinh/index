import { useCallback, useEffect, useId, useMemo, useRef, useState, type CSSProperties, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import {
  AlertCircle,
  CheckCircle2,
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  Link2,
  RefreshCw,
  Send,
  Settings2,
  Trash2,
  X,
} from 'lucide-react';
import {
  api,
  ApiError,
  type IndexerCampaign,
  type IndexerCampaignDetail,
  type IndexerUserInfo,
} from '../lib/api';
import { useAuth } from '../context/AuthContext';
import { formatDateTime } from '../lib/format';
import { InstantIndexerPanel } from '../components/InstantIndexerPanel';
import { IndexNowPanel } from '../components/IndexNowPanel';
import { GoogleIndexingPanel } from '../components/GoogleIndexingPanel';
import { HubQueuePanel } from '../components/HubQueuePanel';
import { UrlToolbox } from '../components/UrlToolbox';

const campaignTableLabels: CSSProperties = {
  '--label-2': '"ID"',
  '--label-3': '"Số link"',
  '--label-4': '"Ngày tạo"',
  '--label-5': '"Trạng thái"',
  '--label-6': '"Thao tác"',
} as CSSProperties;

function defaultCampaignName(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  return `Campaign ${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}`;
}

export function IndexerPage() {
  const { user, loading: authLoading } = useAuth();
  const [providerTab, setProviderTab] = useState<'instant' | 'oneindexer' | 'indexnow' | 'google' | 'hub'>('instant');

  const [statusLoading, setStatusLoading] = useState(true);
  const [connected, setConnected] = useState(false);
  const [showSwitchAccount, setShowSwitchAccount] = useState(false);
  const [userInfo, setUserInfo] = useState<IndexerUserInfo | null>(null);
  const [campaigns, setCampaigns] = useState<IndexerCampaign[]>([]);

  // 1Indexer login form state (shown once or when switching account)
  const [oiEmail, setOiEmail] = useState('');
  const [oiPassword, setOiPassword] = useState('');
  const [showOiPw, setShowOiPw] = useState(false);
  const [connecting, setConnecting] = useState(false);

  // Create campaign form state
  const [campName, setCampName] = useState(defaultCampaignName);
  const [nDays, setNDays] = useState(1);
  const [linksText, setLinksText] = useState('');
  const [submittingCamp, setSubmittingCamp] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [deletingId, setDeletingId] = useState<number | null>(null);

  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // Campaign detail modal (<dialog>)
  const [detail, setDetail] = useState<IndexerCampaignDetail | null>(null);
  const [loadingDetailId, setLoadingDetailId] = useState<number | null>(null);
  const [copiedUrls, setCopiedUrls] = useState(false);
  const dialogRef = useRef<HTMLDialogElement>(null);
  const detailTitleId = useId();

  const validLinks = useMemo(() => {
    const lines = linksText.split(/\r?\n/);
    const seen = new Set<string>();
    const out: string[] = [];
    for (const line of lines) {
      const s = line.trim();
      if (!s) continue;
      if (/^https?:\/\/\S+$/i.test(s) && !seen.has(s)) {
        seen.add(s);
        out.push(s);
      }
    }
    return out;
  }, [linksText]);

  const loadAll = useCallback(async () => {
    if (!user) return;
    setStatusLoading(true);
    setError('');
    try {
      const st = await api.getIndexerStatus();
      if (st.defaultEmail) {
        setOiEmail((prev) => prev || st.defaultEmail);
      }
      if (st.connected) {
        setConnected(true);
        setUserInfo(st.userInfo);
        const listRes = await api.getIndexerCampaigns();
        setUserInfo(listRes.userInfo);
        setCampaigns(listRes.campaigns);
      } else {
        setConnected(false);
        setUserInfo(null);
        setCampaigns([]);
        if (st.error) setError(st.error);
      }
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể kiểm tra trạng thái kết nối 1Indexer');
    } finally {
      setStatusLoading(false);
    }
  }, [user]);

  useEffect(() => {
    if (user) {
      void loadAll();
    } else if (!authLoading) {
      setStatusLoading(false);
    }
  }, [user, authLoading, loadAll]);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (detail) {
      if (!dialog.open) dialog.showModal();
    } else if (dialog.open) {
      dialog.close();
    }
  }, [detail]);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    const onClose = () => {
      dialog.returnValue = '';
      setDetail(null);
    };
    dialog.addEventListener('close', onClose);

    let cleanupFallback: (() => void) | undefined;
    if (!('closedBy' in HTMLDialogElement.prototype)) {
      let pressedOutside = false;
      const outside = (e: PointerEvent) => {
        const r = dialog.getBoundingClientRect();
        return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
      };
      const onDown = (e: PointerEvent) => {
        pressedOutside = outside(e);
      };
      const onUp = (e: PointerEvent) => {
        if (pressedOutside && outside(e)) dialog.close();
      };
      dialog.addEventListener('pointerdown', onDown);
      dialog.addEventListener('pointerup', onUp);
      cleanupFallback = () => {
        dialog.removeEventListener('pointerdown', onDown);
        dialog.removeEventListener('pointerup', onUp);
      };
    }

    return () => {
      dialog.removeEventListener('close', onClose);
      cleanupFallback?.();
    };
  }, []);

  const handleConnect = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setConnecting(true);
    try {
      const res = await api.connectIndexer(oiEmail, oiPassword);
      setConnected(true);
      setShowSwitchAccount(false);
      setUserInfo(res.userInfo);
      setOiPassword('');
      const listRes = await api.getIndexerCampaigns();
      setUserInfo(listRes.userInfo);
      setCampaigns(listRes.campaigns);
      setNotice('Đã kết nối và lưu phiên 1Indexer.');
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Đăng nhập 1Indexer thất bại.');
    } finally {
      setConnecting(false);
    }
  };

  const handleRefresh = async () => {
    setRefreshing(true);
    setError('');
    try {
      const res = await api.getIndexerCampaigns();
      setUserInfo(res.userInfo);
      setCampaigns(res.campaigns);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể tải lại danh sách campaign');
    } finally {
      setRefreshing(false);
    }
  };

  const handleCreateCampaign = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setSubmittingCamp(true);
    try {
      const res = await api.createIndexerCampaign({
        name: campName,
        nDays,
        linksText,
      });
      if (res.userInfo) setUserInfo(res.userInfo);
      setLinksText('');
      setCampName(defaultCampaignName());
      setNotice(`Đã đẩy ${res.linkCount} URL lên 1Indexer thành công!`);
      const listRes = await api.getIndexerCampaigns();
      setUserInfo(listRes.userInfo);
      setCampaigns(listRes.campaigns);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể tạo campaign trên 1Indexer');
    } finally {
      setSubmittingCamp(false);
    }
  };

  const handleViewDetail = async (id: number) => {
    setLoadingDetailId(id);
    setError('');
    try {
      const res = await api.getIndexerCampaignDetail(id);
      setDetail(res.campaign);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không tải được chi tiết campaign');
    } finally {
      setLoadingDetailId(null);
    }
  };

  const handleDelete = async (id: number, name: string) => {
    if (!window.confirm(`Xóa campaign "${name}" khỏi 1Indexer?`)) return;
    setDeletingId(id);
    setError('');
    try {
      await api.deleteIndexerCampaign(id);
      setCampaigns((prev) => prev.filter((c) => c.id !== id));
      setNotice(`Đã xóa campaign #${id}.`);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể xóa campaign');
    } finally {
      setDeletingId(null);
    }
  };

  const handleCopyAllLinks = async () => {
    if (!detail?.links?.length) return;
    await navigator.clipboard.writeText(detail.links.map((l) => l.url).join('\n'));
    setCopiedUrls(true);
    setTimeout(() => setCopiedUrls(false), 1800);
  };

  if (authLoading || statusLoading) {
    return (
      <main className="mx-auto max-w-7xl px-4 py-10 text-sm text-slate-500">
        Đang tải 1Indexer...
      </main>
    );
  }

  if (!user) {
    return (
      <main className="mx-auto max-w-xl px-4 py-14 text-center">
        <div className="rounded-2xl border border-slate-200 bg-white p-8 shadow-sm">
          <Link2 className="mx-auto h-10 w-10 text-emerald-600" />
          <h1 className="mt-3 text-xl font-bold text-slate-900">
            Đăng nhập để sử dụng 1Indexer
          </h1>
          <p className="mt-1.5 text-sm text-slate-600">
            Đăng nhập tài khoản để gửi danh sách URL đi index và quản lý các campaign.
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
    <main className="mx-auto max-w-7xl space-y-5 px-4 py-5 sm:px-6">
      {/* Provider Switcher */}
      <div className="flex flex-wrap items-center gap-2" role="tablist" aria-label="Chọn dịch vụ Index">
        <button
          type="button"
          role="tab"
          aria-selected={providerTab === 'instant'}
          onClick={() => setProviderTab('instant')}
          className={`rounded-xl px-4 py-2 text-sm font-semibold transition ${
            providerTab === 'instant'
              ? 'bg-emerald-600 text-white shadow-sm'
              : 'border border-slate-200 bg-white text-slate-700 hover:bg-slate-50'
          }`}
        >
          InstantIndexer (API Key)
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={providerTab === 'oneindexer'}
          onClick={() => setProviderTab('oneindexer')}
          className={`rounded-xl px-4 py-2 text-sm font-semibold transition ${
            providerTab === 'oneindexer'
              ? 'bg-indigo-600 text-white shadow-sm'
              : 'border border-slate-200 bg-white text-slate-700 hover:bg-slate-50'
          }`}
        >
          1Indexer (m.1indexer.com)
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={providerTab === 'indexnow'}
          onClick={() => setProviderTab('indexnow')}
          className={`rounded-xl px-4 py-2 text-sm font-semibold transition ${
            providerTab === 'indexnow'
              ? 'bg-sky-600 text-white shadow-sm'
              : 'border border-slate-200 bg-white text-slate-700 hover:bg-slate-50'
          }`}
        >
          IndexNow (Miễn phí)
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={providerTab === 'google'}
          onClick={() => setProviderTab('google')}
          className={`rounded-xl px-4 py-2 text-sm font-semibold transition ${
            providerTab === 'google'
              ? 'bg-blue-600 text-white shadow-sm'
              : 'border border-slate-200 bg-white text-slate-700 hover:bg-slate-50'
          }`}
        >
          Google Indexing API
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={providerTab === 'hub'}
          onClick={() => setProviderTab('hub')}
          className={`rounded-xl px-4 py-2 text-sm font-semibold transition ${
            providerTab === 'hub'
              ? 'bg-violet-600 text-white shadow-sm'
              : 'border border-slate-200 bg-white text-slate-700 hover:bg-slate-50'
          }`}
        >
          Hub &amp; Hàng đợi
        </button>
      </div>

      {providerTab === 'instant' ? (
        <InstantIndexerPanel />
      ) : providerTab === 'indexnow' ? (
        <IndexNowPanel />
      ) : providerTab === 'google' ? (
        <GoogleIndexingPanel />
      ) : providerTab === 'hub' ? (
        <HubQueuePanel />
      ) : !connected || showSwitchAccount ? (
        <section className="mx-auto max-w-lg rounded-2xl border border-slate-200 bg-white p-6 shadow-sm">
          <div className="mb-4 flex items-start justify-between gap-3">
            <div>
              <h1 className="text-xl font-bold text-slate-900">
                {connected ? 'Đổi tài khoản 1Indexer' : 'Kết nối 1Indexer (chỉ cần 1 lần)'}
              </h1>
              <p className="mt-1 text-xs text-slate-600">
                Thông tin sẽ được mã hóa lưu lại để các lần sau bạn vào thẳng trang tạo Campaign.
              </p>
            </div>
            {connected && (
              <button
                type="button"
                onClick={() => setShowSwitchAccount(false)}
                className="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                aria-label="Đóng"
              >
                <X className="h-5 w-5" />
              </button>
            )}
          </div>

          <form onSubmit={handleConnect} className="space-y-4">
            <div>
              <label htmlFor="indexer-email" className="block text-sm font-medium text-slate-700">
                Email 1Indexer
              </label>
              <input
                id="indexer-email"
                name="username"
                type="email"
                autoComplete="username"
                spellCheck={false}
                enterKeyHint="next"
                required
                value={oiEmail}
                onChange={(e) => setOiEmail(e.target.value)}
                placeholder="danlaptrinh789@gmail.com"
                className="mt-1.5 w-full rounded-lg border border-slate-300 px-3.5 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-200 focus:outline-none"
              />
            </div>

            <div>
              <label htmlFor="indexer-password" className="block text-sm font-medium text-slate-700">
                Mật khẩu 1Indexer
              </label>
              <div className="relative mt-1.5">
                <input
                  id="indexer-password"
                  name="password"
                  type={showOiPw ? 'text' : 'password'}
                  autoComplete="current-password"
                  enterKeyHint="done"
                  required
                  value={oiPassword}
                  onChange={(e) => setOiPassword(e.target.value)}
                  placeholder="Nhập mật khẩu đăng nhập m.1indexer.com"
                  className="w-full rounded-lg border border-slate-300 py-2 pr-11 pl-3.5 text-sm text-slate-900 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-200 focus:outline-none"
                />
                <button
                  type="button"
                  onClick={() => setShowOiPw((p) => !p)}
                  className="absolute inset-y-0 right-0 flex items-center px-3 text-slate-500 hover:text-slate-700"
                  aria-label={showOiPw ? 'Ẩn mật khẩu' : 'Hiện mật khẩu'}
                >
                  {showOiPw ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>
            </div>

            {error && (
              <div
                role="alert"
                className="flex items-center gap-2 rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-700"
              >
                <AlertCircle className="h-4 w-4 shrink-0" />
                <span>{error}</span>
              </div>
            )}

            <button
              type="submit"
              disabled={connecting}
              className="w-full rounded-lg bg-indigo-600 px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-indigo-700 disabled:opacity-50"
            >
              {connecting ? 'Đang kết nối...' : 'Lưu & Kết nối 1Indexer'}
            </button>
          </form>
        </section>
      ) : (
        <>
          {/* Compact top bar */}
          <section className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white px-5 py-4 shadow-sm">
            <div>
              <h1 className="text-xl font-bold text-slate-900">Đẩy link Index (1Indexer)</h1>
              <p className="text-xs text-slate-500">
                Gửi trực tiếp lên <code>m.1indexer.com</code> • 1 link = 1 credit
              </p>
            </div>

            <div className="flex items-center gap-2">
              <div className="inline-flex items-center gap-2 rounded-xl border border-indigo-200 bg-indigo-50 px-3.5 py-1.5">
                <span className="text-xs font-medium text-indigo-700">Credit:</span>
                <span className="text-lg font-extrabold text-indigo-700 tabular-nums">
                  {userInfo?.credit?.toLocaleString('vi-VN') ?? '—'}
                </span>
              </div>

              <button
                type="button"
                onClick={() => void handleRefresh()}
                disabled={refreshing}
                className="rounded-xl border border-slate-200 bg-white p-2 text-slate-600 transition hover:bg-slate-50 hover:text-slate-900 disabled:opacity-50"
                aria-label="Làm mới dữ liệu 1Indexer"
                title="Làm mới Credit & Campaign"
              >
                <RefreshCw className={`h-4 w-4 ${refreshing ? 'animate-spin' : ''}`} />
              </button>

              <button
                type="button"
                onClick={() => setShowSwitchAccount(true)}
                className="rounded-xl border border-slate-200 bg-white p-2 text-slate-500 transition hover:bg-slate-50 hover:text-slate-900"
                aria-label="Cấu hình tài khoản 1Indexer"
                title={`Đổi tài khoản (${userInfo?.email ?? '1Indexer'})`}
              >
                <Settings2 className="h-4 w-4" />
              </button>
            </div>
          </section>

          {notice && (
            <div
              role="status"
              className="flex items-center gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-sm text-emerald-900"
            >
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
              <span>{notice}</span>
            </div>
          )}

          {error && (
            <div
              role="alert"
              className="flex items-center gap-2 rounded-xl border border-red-200 bg-red-50 px-4 py-2.5 text-sm text-red-700"
            >
              <AlertCircle className="h-4 w-4 shrink-0" />
              <span>{error}</span>
            </div>
          )}

          {/* Create Campaign Form */}
          <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
            <h2 className="text-base font-bold text-slate-900">Tạo Campaign đẩy link mới</h2>

            <form onSubmit={handleCreateCampaign} className="mt-3.5 space-y-3.5">
              <div className="grid gap-3.5 sm:grid-cols-[1fr_170px]">
                <div>
                  <label htmlFor="camp-name" className="block text-sm font-medium text-slate-700">
                    Tên Campaign
                  </label>
                  <input
                    id="camp-name"
                    name="name"
                    type="text"
                    required
                    value={campName}
                    onChange={(e) => setCampName(e.target.value)}
                    placeholder="My SEO Campaign"
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-indigo-500 focus:ring-2 focus:ring-indigo-200 focus:outline-none"
                  />
                </div>

                <div>
                  <label htmlFor="camp-days" className="block text-sm font-medium text-slate-700">
                    Drip feed (ngày)
                  </label>
                  <input
                    id="camp-days"
                    name="nDays"
                    type="number"
                    min={1}
                    required
                    value={nDays}
                    onChange={(e) => setNDays(Math.max(1, Number.parseInt(e.target.value, 10) || 1))}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold tabular-nums focus:border-indigo-500 focus:ring-2 focus:ring-indigo-200 focus:outline-none"
                  />
                </div>
              </div>

              <UrlToolbox linksText={linksText} onChangeLinks={setLinksText} />

              <div>
                <div className="flex items-center justify-between">
                  <label htmlFor="camp-links" className="block text-sm font-medium text-slate-700">
                    Danh sách URL (mỗi dòng 1 link)
                  </label>
                  <span className="text-xs font-medium text-slate-500 tabular-nums">
                    Hợp lệ: <strong className="text-indigo-700">{validLinks.length}</strong> URL (~{validLinks.length} credit)
                  </span>
                </div>
                <textarea
                  id="camp-links"
                  name="links"
                  rows={5}
                  required
                  spellCheck={false}
                  value={linksText}
                  onChange={(e) => setLinksText(e.target.value)}
                  placeholder={"https://example.com/bai-viet-1\nhttps://example.com/bai-viet-2"}
                  className="mt-1 w-full rounded-lg border border-slate-300 p-3 font-mono text-xs text-slate-900 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-200 focus:outline-none"
                />
              </div>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={submittingCamp || validLinks.length === 0}
                  className="inline-flex items-center gap-2 rounded-xl bg-indigo-600 px-5 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-indigo-700 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  <Send className="h-4 w-4" />
                  {submittingCamp ? 'Đang gửi...' : `Gửi ${validLinks.length} link lên 1Indexer`}
                </button>
              </div>
            </form>
          </section>

          {/* Campaigns Table */}
          <section className="space-y-2.5">
            <h2 className="text-base font-bold text-slate-900">
              Danh sách Campaign ({campaigns.length})
            </h2>

            {campaigns.length === 0 ? (
              <div className="rounded-2xl border border-slate-200 bg-white p-8 text-center text-sm text-slate-500">
                Chưa có campaign nào trên tài khoản 1Indexer.
              </div>
            ) : (
              <div
                tabIndex={0}
                role="region"
                aria-labelledby="indexer-campaigns-caption"
                className="table-wrapper"
              >
                <table
                  className="responsive-table indexer-campaigns-table"
                  style={campaignTableLabels}
                >
                  <caption id="indexer-campaigns-caption">
                    Danh sách các chiến dịch đẩy link trên tài khoản 1Indexer
                  </caption>
                  <thead>
                    <tr>
                      <th scope="col">Tên Campaign</th>
                      <th scope="col">ID</th>
                      <th scope="col">Số link</th>
                      <th scope="col">Ngày tạo</th>
                      <th scope="col">Trạng thái</th>
                      <th scope="col">Thao tác</th>
                    </tr>
                  </thead>
                  <tbody>
                    {campaigns.map((c) => (
                      <tr key={c.id}>
                        <th scope="row" className="max-w-md break-words">
                          {c.name}
                        </th>
                        <td className="font-mono text-xs tabular-nums">#{c.id}</td>
                        <td className="font-semibold tabular-nums">{c.nlinks}</td>
                        <td className="whitespace-nowrap text-xs text-slate-500">
                          {formatDateTime(c.date_added)}
                        </td>
                        <td>
                          <span
                            className={`inline-flex rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                              c.submitted
                                ? 'bg-emerald-50 text-emerald-700'
                                : 'bg-amber-50 text-amber-700'
                            }`}
                          >
                            {c.submitted ? 'Submitted' : 'Scheduled'}
                          </span>
                        </td>
                        <td>
                          <div className="flex items-center justify-end gap-2 sm:justify-start">
                            <button
                              type="button"
                              onClick={() => void handleViewDetail(c.id)}
                              disabled={loadingDetailId === c.id}
                              className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                            >
                              <ExternalLink className="h-3.5 w-3.5" />
                              {loadingDetailId === c.id ? 'Đang tải...' : 'Xem link'}
                            </button>
                            <button
                              type="button"
                              onClick={() => void handleDelete(c.id, c.name)}
                              disabled={deletingId === c.id}
                              className="inline-flex items-center gap-1 rounded-lg border border-rose-200 px-2.5 py-1 text-xs font-semibold text-rose-700 hover:bg-rose-50 disabled:opacity-50"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                              Xóa
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </>
      )}

      {/* Campaign Detail Native Modal Dialog */}
      <dialog
        ref={dialogRef}
        aria-labelledby={detailTitleId}
        {...({ closedby: 'any' } as Record<string, string>)}
        className="m-auto w-[min(94vw,680px)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-900 shadow-2xl"
      >
        {detail && (
          <div className="flex max-h-[82vh] flex-col">
            <div className="flex items-start justify-between gap-4 border-b border-slate-100 px-6 py-4">
              <div>
                <span className="font-mono text-xs font-semibold text-indigo-700">
                  Campaign #{detail.id} • {detail.links.length} URL
                </span>
                <h1 id={detailTitleId} className="mt-1 text-base font-bold text-slate-900 break-words">
                  {detail.name}
                </h1>
              </div>
              <button
                type="button"
                onClick={() => dialogRef.current?.close('cancel')}
                className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                aria-label="Đóng chi tiết campaign"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            <div className="flex items-center justify-between border-b border-slate-100 bg-slate-50 px-6 py-2.5">
              <span className="text-xs text-slate-600">
                Ngày tạo: {formatDateTime(detail.date_added)}
              </span>
              <button
                type="button"
                onClick={() => void handleCopyAllLinks()}
                className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3 py-1 text-xs font-semibold text-white hover:bg-slate-800"
              >
                <Copy className="h-3.5 w-3.5" />
                {copiedUrls ? 'Đã chép toàn bộ URL' : 'Sao chép toàn bộ URL'}
              </button>
            </div>

            <div className="overflow-y-auto px-6 py-4">
              {detail.links.length === 0 ? (
                <p className="text-sm text-slate-500">Không có dữ liệu URL chi tiết.</p>
              ) : (
                <ul className="divide-y divide-slate-100 text-xs">
                  {detail.links.map((item, idx) => (
                    <li key={`${item.url}-${idx}`} className="flex items-center justify-between gap-3 py-2">
                      <a
                        href={item.url}
                        target="_blank"
                        rel="noreferrer"
                        className="truncate font-mono text-slate-800 hover:text-indigo-700 hover:underline"
                      >
                        {item.url}
                      </a>
                      <span className="shrink-0 rounded bg-slate-100 px-2 py-0.5 font-medium text-slate-700">
                        {item.status}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        )}
      </dialog>
    </main>
  );
}
