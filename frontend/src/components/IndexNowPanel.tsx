import { useCallback, useEffect, useId, useMemo, useRef, useState, type CSSProperties, type FormEvent } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  Copy,
  Download,
  ExternalLink,
  KeyRound,
  Plus,
  RefreshCw,
  Send,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-react';
import { api, ApiError, type IndexNowLog, type IndexNowSite } from '../lib/api';
import { formatDateTime } from '../lib/format';
import { UrlToolbox } from './UrlToolbox';

const indexNowTableLabels: CSSProperties = {
  '--label-2': '"Cổng gửi"',
  '--label-3': '"Số URL"',
  '--label-4': '"HTTP"',
  '--label-5': '"Thời gian"',
  '--label-6': '"Chi tiết"',
} as CSSProperties;

function randomHexKey(): string {
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

function normalizeHostClient(raw: string): string {
  const s = raw.trim().toLowerCase();
  if (!s) return '';
  try {
    if (s.includes('://')) return new URL(s).hostname.toLowerCase();
    return new URL(`https://${s.split(/[/?#]/)[0]}`).hostname.toLowerCase();
  } catch {
    return '';
  }
}

export function IndexNowPanel() {
  const [sites, setSites] = useState<IndexNowSite[]>([]);
  const [logs, setLogs] = useState<IndexNowLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);

  // Add/save site form
  const [newHost, setNewHost] = useState('');
  const [newKey, setNewKey] = useState(() => randomHexKey());
  const [savingSite, setSavingSite] = useState(false);
  const [verifyingId, setVerifyingId] = useState<string | null>(null);

  // Submit form
  const [submitHost, setSubmitHost] = useState('');
  const [submitKey, setSubmitKey] = useState('');
  const [submitKeyLocation, setSubmitKeyLocation] = useState('');
  const [engine, setEngine] = useState<'global' | 'bing' | 'yandex'>('global');
  const [linksText, setLinksText] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // History modal
  const [activeLog, setActiveLog] = useState<IndexNowLog | null>(null);
  const [copiedUrls, setCopiedUrls] = useState(false);
  const dialogRef = useRef<HTMLDialogElement>(null);
  const modalTitleId = useId();

  const selectSite = useCallback((site: IndexNowSite) => {
    setSubmitHost(site.host);
    setSubmitKey(site.apiKey);
    setSubmitKeyLocation(site.keyLocation || `https://${site.host}/${site.apiKey}.txt`);
  }, []);

  const loadData = useCallback(
    async (isRefresh = false) => {
      if (isRefresh) setRefreshing(true);
      else setLoading(true);
      setError('');
      try {
        const [sitesRes, histRes] = await Promise.all([
          api.getIndexNowSites(),
          api.getIndexNowHistory(),
        ]);
        setSites(sitesRes.sites);
        setLogs(histRes.logs);
        if (sitesRes.sites.length > 0 && !submitHost) {
          selectSite(sitesRes.sites[0]);
        }
      } catch (err) {
        if (err instanceof ApiError) setError(err.message);
        else setError('Không thể tải dữ liệu IndexNow');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [selectSite, submitHost],
  );

  useEffect(() => {
    void loadData(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (activeLog) {
      if (!dialog.open) dialog.showModal();
    } else if (dialog.open) {
      dialog.close();
    }
  }, [activeLog]);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    const onClose = () => {
      dialog.returnValue = '';
      setActiveLog(null);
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

  const parsedStats = useMemo(() => {
    const hostNorm = normalizeHostClient(submitHost);
    const lines = linksText.split(/\r?\n/);
    const seen = new Set<string>();
    const valid: string[] = [];
    const matched: string[] = [];
    let skipped = 0;

    for (const line of lines) {
      const s = line.trim();
      if (!s || seen.has(s)) continue;
      if (!/^https?:\/\/\S+$/i.test(s)) continue;
      seen.add(s);
      valid.push(s);
      if (hostNorm) {
        try {
          if (new URL(s).hostname.toLowerCase() === hostNorm) {
            matched.push(s);
          } else {
            skipped++;
          }
        } catch {
          skipped++;
        }
      }
    }
    return { valid, matched, skipped, hostNorm };
  }, [linksText, submitHost]);

  const handleSaveSite = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setSavingSite(true);
    try {
      const res = await api.saveIndexNowSite({
        host: newHost,
        apiKey: newKey,
        keyLocation: '',
      });
      setSites((prev) => {
        const filtered = prev.filter((s) => s.id !== res.site.id && s.host !== res.site.host);
        return [res.site, ...filtered];
      });
      selectSite(res.site);
      setNewHost('');
      setNewKey(randomHexKey());
      setNotice(
        `Đã lưu domain ${res.site.host}. Hãy tải file ${res.site.apiKey}.txt upload lên thư mục gốc website rồi bấm "Kiểm tra key".`,
      );
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không lưu được domain IndexNow');
    } finally {
      setSavingSite(false);
    }
  };

  const handleDownloadKeyFile = (site: IndexNowSite) => {
    const blob = new Blob([site.apiKey], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${site.apiKey}.txt`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  const handleVerifySite = async (site: IndexNowSite) => {
    setVerifyingId(site.id);
    setError('');
    setNotice('');
    try {
      const res = await api.verifyIndexNowKey({
        siteId: site.id,
        host: site.host,
        apiKey: site.apiKey,
        keyLocation: site.keyLocation,
      });
      setSites((prev) =>
        prev.map((s) => (s.id === site.id ? { ...s, verified: res.verified } : s)),
      );
      if (res.verified) {
        setNotice(`${site.host}: ${res.detail}`);
      } else {
        setError(`${site.host}: ${res.detail}`);
      }
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể kiểm tra file key');
    } finally {
      setVerifyingId(null);
    }
  };

  const handleDeleteSite = async (site: IndexNowSite) => {
    if (!window.confirm(`Xóa domain "${site.host}" khỏi danh sách IndexNow?`)) return;
    setError('');
    try {
      await api.deleteIndexNowSite(site.id);
      setSites((prev) => prev.filter((s) => s.id !== site.id));
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không xóa được domain');
    }
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setSubmitting(true);
    try {
      const res = await api.submitIndexNow({
        host: submitHost,
        apiKey: submitKey,
        keyLocation: submitKeyLocation,
        engine,
        linksText,
      });
      setLogs((prev) => [res.log, ...prev]);
      setLinksText('');
      const skipNote =
        res.skippedCount > 0 ? ` (đã bỏ qua ${res.skippedCount} URL khác domain)` : '';
      setNotice(`${res.result.message}${skipNote}`);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể gửi URL lên IndexNow');
    } finally {
      setSubmitting(false);
    }
  };

  const handleCopyUrls = async () => {
    if (!activeLog?.urls?.length) return;
    await navigator.clipboard.writeText(activeLog.urls.join('\n'));
    setCopiedUrls(true);
    setTimeout(() => setCopiedUrls(false), 1800);
  };

  if (loading) {
    return (
      <div className="rounded-2xl border border-slate-200 bg-white p-8 text-center text-sm text-slate-500">
        Đang tải cấu hình IndexNow...
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {/* Compact Header */}
      <section className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white px-5 py-4 shadow-sm">
        <div>
          <h1 className="text-xl font-bold text-slate-900">Đẩy link IndexNow (Miễn phí)</h1>
          <p className="text-xs text-slate-500">
            Bing, Yandex, Naver, Seznam, Yep • Không tốn credit • Tối đa 10.000 URL/lần cho domain bạn sở hữu
          </p>
        </div>

        <div className="flex items-center gap-2">
          <span className="inline-flex items-center rounded-xl border border-sky-200 bg-sky-50 px-3.5 py-1.5 text-sm font-bold text-sky-700">
            Miễn phí 100%
          </span>
          <button
            type="button"
            onClick={() => void loadData(true)}
            disabled={refreshing}
            className="rounded-xl border border-slate-200 bg-white p-2 text-slate-600 transition hover:bg-slate-50 hover:text-slate-900 disabled:opacity-50"
            aria-label="Làm mới IndexNow"
            title="Làm mới danh sách domain & lịch sử"
          >
            <RefreshCw className={`h-4 w-4 ${refreshing ? 'animate-spin' : ''}`} />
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

      {/* Domain & Key Management */}
      <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-bold text-slate-900">1. Domain &amp; File Key xác minh</h2>
            <p className="text-xs text-slate-500">
              Upload file <code>&lt;key&gt;.txt</code> lên thư mục gốc website (VD: <code>https://domain.com/&lt;key&gt;.txt</code>).
            </p>
          </div>
        </div>

        <form onSubmit={handleSaveSite} className="mt-3.5 grid gap-3 sm:grid-cols-[1fr_1.4fr_auto]">
          <div>
            <label htmlFor="in-new-host" className="block text-xs font-medium text-slate-600">
              Domain website của bạn
            </label>
            <input
              id="in-new-host"
              type="text"
              required
              value={newHost}
              onChange={(e) => setNewHost(e.target.value)}
              placeholder="phimvuihd.net"
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-sky-500 focus:ring-2 focus:ring-sky-200 focus:outline-none"
            />
          </div>

          <div>
            <label htmlFor="in-new-key" className="block text-xs font-medium text-slate-600">
              IndexNow Key (8–128 ký tự)
            </label>
            <div className="mt-1 flex gap-1.5">
              <input
                id="in-new-key"
                type="text"
                required
                value={newKey}
                onChange={(e) => setNewKey(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs focus:border-sky-500 focus:ring-2 focus:ring-sky-200 focus:outline-none"
              />
              <button
                type="button"
                onClick={() => setNewKey(randomHexKey())}
                className="shrink-0 rounded-lg border border-slate-300 px-2.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                title="Tạo Key ngẫu nhiên mới"
              >
                <KeyRound className="h-4 w-4" />
              </button>
            </div>
          </div>

          <div className="flex items-end">
            <button
              type="submit"
              disabled={savingSite}
              className="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-slate-900 px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
            >
              <Plus className="h-4 w-4" />
              {savingSite ? 'Đang lưu...' : 'Lưu domain'}
            </button>
          </div>
        </form>

        {sites.length > 0 && (
          <div className="mt-4 divide-y divide-slate-100 rounded-xl border border-slate-200">
            {sites.map((site) => (
              <div
                key={site.id}
                className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5 text-sm"
              >
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-bold text-slate-900">{site.host}</span>
                    <span
                      className={`inline-flex rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                        site.verified
                          ? 'bg-emerald-50 text-emerald-700'
                          : 'bg-amber-50 text-amber-700'
                      }`}
                    >
                      {site.verified ? 'Đã xác minh file key' : 'Chưa xác minh'}
                    </span>
                  </div>
                  <div className="mt-0.5 truncate font-mono text-xs text-slate-500">
                    {site.keyLocation}
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => handleDownloadKeyFile(site)}
                    className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                  >
                    <Download className="h-3.5 w-3.5" />
                    Tải .txt
                  </button>
                  <button
                    type="button"
                    onClick={() => void handleVerifySite(site)}
                    disabled={verifyingId === site.id}
                    className="inline-flex items-center gap-1 rounded-lg border border-sky-200 bg-sky-50 px-2.5 py-1 text-xs font-semibold text-sky-700 hover:bg-sky-100 disabled:opacity-50"
                  >
                    <ShieldCheck className="h-3.5 w-3.5" />
                    {verifyingId === site.id ? 'Đang kiểm...' : 'Kiểm tra key'}
                  </button>
                  <button
                    type="button"
                    onClick={() => selectSite(site)}
                    className="rounded-lg bg-slate-900 px-2.5 py-1 text-xs font-semibold text-white hover:bg-slate-800"
                  >
                    Chọn gửi
                  </button>
                  <button
                    type="button"
                    onClick={() => void handleDeleteSite(site)}
                    className="rounded-lg border border-rose-200 p-1.5 text-rose-700 hover:bg-rose-50"
                    aria-label={`Xóa ${site.host}`}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Submit URLs Form */}
      <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <h2 className="text-base font-bold text-slate-900">2. Gửi URL lên IndexNow</h2>

        <form onSubmit={handleSubmit} className="mt-3.5 space-y-3.5">
          <div className="grid gap-3.5 sm:grid-cols-3">
            <div>
              <label htmlFor="in-submit-host" className="block text-sm font-medium text-slate-700">
                Domain (host)
              </label>
              <input
                id="in-submit-host"
                type="text"
                required
                value={submitHost}
                onChange={(e) => setSubmitHost(e.target.value)}
                placeholder="phimvuihd.net"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-sky-500 focus:ring-2 focus:ring-sky-200 focus:outline-none"
              />
            </div>

            <div>
              <label htmlFor="in-submit-key" className="block text-sm font-medium text-slate-700">
                IndexNow Key
              </label>
              <input
                id="in-submit-key"
                type="text"
                required
                value={submitKey}
                onChange={(e) => setSubmitKey(e.target.value)}
                placeholder="Dán key hoặc bấm Chọn gửi"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs focus:border-sky-500 focus:ring-2 focus:ring-sky-200 focus:outline-none"
              />
            </div>

            <div>
              <label htmlFor="in-engine" className="block text-sm font-medium text-slate-700">
                Cổng tiếp nhận
              </label>
              <select
                id="in-engine"
                value={engine}
                onChange={(e) => setEngine(e.target.value as 'global' | 'bing' | 'yandex')}
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm focus:border-sky-500 focus:ring-2 focus:ring-sky-200 focus:outline-none"
              >
                <option value="global">api.indexnow.org (Khuyên dùng)</option>
                <option value="bing">Bing IndexNow</option>
                <option value="yandex">Yandex IndexNow</option>
              </select>
            </div>
          </div>

          <div>
            <label htmlFor="in-key-loc" className="block text-xs font-medium text-slate-600">
              URL file xác minh Key (tuỳ chọn — mặc định https://&lt;domain&gt;/&lt;key&gt;.txt)
            </label>
            <input
              id="in-key-loc"
              type="url"
              value={submitKeyLocation}
              onChange={(e) => setSubmitKeyLocation(e.target.value)}
              placeholder={
                submitHost && submitKey
                  ? `https://${normalizeHostClient(submitHost)}/${submitKey}.txt`
                  : 'https://domain.com/your-key.txt'
              }
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs focus:border-sky-500 focus:ring-2 focus:ring-sky-200 focus:outline-none"
            />
          </div>

          <UrlToolbox linksText={linksText} onChangeLinks={setLinksText} />

          <div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <label htmlFor="in-links" className="block text-sm font-medium text-slate-700">
                Danh sách URL cùng domain (mỗi dòng 1 link)
              </label>
              <span className="text-xs font-medium text-slate-500 tabular-nums">
                Khớp domain: <strong className="text-sky-700">{parsedStats.matched.length}</strong> URL
                {parsedStats.skipped > 0 ? ` (bỏ qua ${parsedStats.skipped} URL khác domain)` : ''}
              </span>
            </div>
            <textarea
              id="in-links"
              rows={5}
              required
              spellCheck={false}
              value={linksText}
              onChange={(e) => setLinksText(e.target.value)}
              placeholder={"https://phimvuihd.net/phim-moi-1\nhttps://phimvuihd.net/phim-moi-2"}
              className="mt-1 w-full rounded-lg border border-slate-300 p-3 font-mono text-xs text-slate-900 focus:border-sky-500 focus:ring-2 focus:ring-sky-200 focus:outline-none"
            />
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={submitting || parsedStats.matched.length === 0 || !submitKey.trim()}
              className="inline-flex items-center gap-2 rounded-xl bg-sky-600 px-5 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-sky-700 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Send className="h-4 w-4" />
              {submitting
                ? 'Đang gửi...'
                : `Gửi ${parsedStats.matched.length} link lên IndexNow (Miễn phí)`}
            </button>
          </div>
        </form>
      </section>

      {/* History Table */}
      <section className="space-y-2.5">
        <h2 className="text-base font-bold text-slate-900">
          Lịch sử gửi IndexNow ({logs.length})
        </h2>

        {logs.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 bg-white p-8 text-center text-sm text-slate-500">
            Chưa có lượt gửi IndexNow nào.
          </div>
        ) : (
          <div
            tabIndex={0}
            role="region"
            aria-labelledby="indexnow-logs-caption"
            className="table-wrapper"
          >
            <table className="responsive-table indexnow-logs-table" style={indexNowTableLabels}>
              <caption id="indexnow-logs-caption">
                Lịch sử các lượt gửi URL miễn phí qua IndexNow API
              </caption>
              <thead>
                <tr>
                  <th scope="col">Domain</th>
                  <th scope="col">Cổng gửi</th>
                  <th scope="col">Số URL</th>
                  <th scope="col">HTTP</th>
                  <th scope="col">Thời gian</th>
                  <th scope="col">Chi tiết</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((log) => (
                  <tr key={log.id}>
                    <th scope="row">{log.host}</th>
                    <td className="font-mono text-xs">{log.endpoint.replace('https://', '')}</td>
                    <td className="font-semibold tabular-nums">{log.urlCount}</td>
                    <td>
                      <span className="inline-flex rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-700 tabular-nums">
                        {log.httpStatus}
                      </span>
                    </td>
                    <td className="whitespace-nowrap text-xs text-slate-500">
                      {formatDateTime(log.createdAt)}
                    </td>
                    <td>
                      <button
                        type="button"
                        onClick={() => setActiveLog(log)}
                        className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                      >
                        <ExternalLink className="h-3.5 w-3.5" />
                        Xem URL
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {/* URL List Native Modal Dialog */}
      <dialog
        ref={dialogRef}
        aria-labelledby={modalTitleId}
        {...({ closedby: 'any' } as Record<string, string>)}
        className="m-auto w-[min(94vw,640px)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-900 shadow-2xl"
      >
        {activeLog && (
          <div className="flex max-h-[82vh] flex-col">
            <div className="flex items-start justify-between gap-4 border-b border-slate-100 px-6 py-4">
              <div>
                <span className="text-xs font-semibold text-sky-700">
                  HTTP {activeLog.httpStatus} • {activeLog.urlCount} URL
                </span>
                <h1 id={modalTitleId} className="mt-1 text-base font-bold text-slate-900">
                  {activeLog.host}
                </h1>
                <p className="mt-0.5 text-xs text-slate-500">{activeLog.message}</p>
              </div>
              <button
                type="button"
                onClick={() => dialogRef.current?.close('cancel')}
                className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                aria-label="Đóng chi tiết URL IndexNow"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            <div className="flex items-center justify-between border-b border-slate-100 bg-slate-50 px-6 py-2.5">
              <span className="text-xs text-slate-600">{formatDateTime(activeLog.createdAt)}</span>
              <button
                type="button"
                onClick={() => void handleCopyUrls()}
                className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3 py-1 text-xs font-semibold text-white hover:bg-slate-800"
              >
                <Copy className="h-3.5 w-3.5" />
                {copiedUrls ? 'Đã chép toàn bộ URL' : 'Sao chép toàn bộ URL'}
              </button>
            </div>

            <div className="overflow-y-auto px-6 py-4">
              <ul className="divide-y divide-slate-100 text-xs">
                {activeLog.urls.map((u, idx) => (
                  <li key={`${u}-${idx}`} className="py-2">
                    <a
                      href={u}
                      target="_blank"
                      rel="noreferrer"
                      className="block truncate font-mono text-slate-800 hover:text-sky-700 hover:underline"
                    >
                      {u}
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          </div>
        )}
      </dialog>
    </div>
  );
}
