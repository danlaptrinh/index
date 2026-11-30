import { useCallback, useEffect, useId, useMemo, useRef, useState, type CSSProperties, type FormEvent } from 'react';
import { AlertCircle, CheckCircle2, Copy, ExternalLink, RefreshCw, Send, X, Zap } from 'lucide-react';
import {
  api,
  ApiError,
  type InstantIndexerBalance,
  type InstantIndexerLog,
} from '../lib/api';
import { formatDateTime } from '../lib/format';
import { UrlToolbox } from './UrlToolbox';

const instantTableLabels: CSSProperties = {
  '--label-2': '"Loại"',
  '--label-3': '"Số URL"',
  '--label-4': '"Credit dùng"',
  '--label-5': '"Thời gian"',
  '--label-6': '"Chi tiết"',
} as CSSProperties;

function defaultProjectName(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  return `instant_${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}_${pad(now.getHours())}${pad(now.getMinutes())}`;
}

export function InstantIndexerPanel() {
  const [balance, setBalance] = useState<InstantIndexerBalance | null>(null);
  const [logs, setLogs] = useState<InstantIndexerLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);

  const [project, setProject] = useState(defaultProjectName);
  const [instantMode, setInstantMode] = useState(false);
  const [linksText, setLinksText] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const [activeLog, setActiveLog] = useState<InstantIndexerLog | null>(null);
  const [copiedUrls, setCopiedUrls] = useState(false);
  const dialogRef = useRef<HTMLDialogElement>(null);
  const modalTitleId = useId();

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

  const loadData = useCallback(async (isRefresh = false) => {
    if (isRefresh) setRefreshing(true);
    else setLoading(true);
    setError('');
    try {
      const [balRes, histRes] = await Promise.all([
        api.getInstantIndexerBalance(),
        api.getInstantIndexerHistory(),
      ]);
      setBalance(balRes);
      setLogs(histRes.logs);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể tải dữ liệu InstantIndexer');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void loadData(false);
  }, [loadData]);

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

  const estimatedCredits = validLinks.length * (instantMode ? 10 : 1);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setSubmitting(true);
    try {
      const res = await api.submitInstantIndexer({
        project,
        linksText,
        instant: instantMode,
      });
      setBalance((prev) =>
        prev ? { ...prev, credits: res.result.credits_remaining } : prev,
      );
      setLogs((prev) => [res.log, ...prev]);
      setLinksText('');
      setProject(defaultProjectName());
      setNotice(
        `Đã gửi ${res.result.urls_submitted} URL lên InstantIndexer (dùng ${res.result.credits_used} credit, còn ${res.result.credits_remaining.toLocaleString('vi-VN')} credit).`,
      );
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể gửi link lên InstantIndexer');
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
        Đang đồng bộ số dư InstantIndexer...
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {/* Compact Header */}
      <section className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white px-5 py-4 shadow-sm">
        <div>
          <h1 className="text-xl font-bold text-slate-900">Đẩy link Index (InstantIndexer)</h1>
          <p className="text-xs text-slate-500">
            Kết nối qua API Key ({balance?.keyName ? `Key: ${balance.keyName}` : 'instantindexer.org'}) • Normal 1 credit / Instant 10 credit
          </p>
        </div>

        <div className="flex items-center gap-2">
          <div className="inline-flex items-center gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 py-1.5">
            <span className="text-xs font-medium text-emerald-800">Credit:</span>
            <span className="text-lg font-extrabold text-emerald-700 tabular-nums">
              {balance ? balance.credits.toLocaleString('vi-VN') : '—'}
            </span>
          </div>

          <button
            type="button"
            onClick={() => void loadData(true)}
            disabled={refreshing}
            className="rounded-xl border border-slate-200 bg-white p-2 text-slate-600 transition hover:bg-slate-50 hover:text-slate-900 disabled:opacity-50"
            aria-label="Làm mới số dư InstantIndexer"
            title="Làm mới số dư & lịch sử"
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

      {/* Submit Form */}
      <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <h2 className="text-base font-bold text-slate-900">Gửi URL lên InstantIndexer</h2>

        <form onSubmit={handleSubmit} className="mt-3.5 space-y-3.5">
          <div className="grid gap-3.5 sm:grid-cols-2">
            <div>
              <label htmlFor="ii-project" className="block text-sm font-medium text-slate-700">
                Tên Project / Campaign
              </label>
              <input
                id="ii-project"
                name="project"
                type="text"
                value={project}
                onChange={(e) => setProject(e.target.value)}
                placeholder="my_campaign"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 focus:outline-none"
              />
            </div>

            <div>
              <span className="block text-sm font-medium text-slate-700">Chế độ Index</span>
              <div className="mt-1 grid grid-cols-2 gap-2" role="group" aria-label="Chế độ Index">
                <button
                  type="button"
                  onClick={() => setInstantMode(false)}
                  className={`rounded-lg border px-3 py-2 text-xs font-semibold transition ${
                    !instantMode
                      ? 'border-emerald-600 bg-emerald-50 text-emerald-800'
                      : 'border-slate-200 text-slate-600 hover:bg-slate-50'
                  }`}
                >
                  Thường (1 credit/URL)
                </button>
                <button
                  type="button"
                  onClick={() => setInstantMode(true)}
                  className={`inline-flex items-center justify-center gap-1 rounded-lg border px-3 py-2 text-xs font-semibold transition ${
                    instantMode
                      ? 'border-amber-500 bg-amber-50 text-amber-800'
                      : 'border-slate-200 text-slate-600 hover:bg-slate-50'
                  }`}
                >
                  <Zap className="h-3.5 w-3.5" />
                  Instant (10 credit/URL)
                </button>
              </div>
            </div>
          </div>

          <UrlToolbox linksText={linksText} onChangeLinks={setLinksText} />

          <div>
            <div className="flex items-center justify-between">
              <label htmlFor="ii-links" className="block text-sm font-medium text-slate-700">
                Danh sách URL (mỗi dòng 1 link, tối đa 1.000)
              </label>
              <span className="text-xs font-medium text-slate-500 tabular-nums">
                Hợp lệ: <strong className="text-emerald-700">{validLinks.length}</strong> URL (~
                {estimatedCredits.toLocaleString('vi-VN')} credit)
              </span>
            </div>
            <textarea
              id="ii-links"
              name="links"
              rows={5}
              required
              spellCheck={false}
              value={linksText}
              onChange={(e) => setLinksText(e.target.value)}
              placeholder={"https://example.com/page-1\nhttps://example.com/page-2"}
              className="mt-1 w-full rounded-lg border border-slate-300 p-3 font-mono text-xs text-slate-900 focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 focus:outline-none"
            />
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={submitting || validLinks.length === 0 || validLinks.length > 1000}
              className="inline-flex items-center gap-2 rounded-xl bg-emerald-600 px-5 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-emerald-700 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Send className="h-4 w-4" />
              {submitting
                ? 'Đang gửi...'
                : `Gửi ${validLinks.length} link lên InstantIndexer`}
            </button>
          </div>
        </form>
      </section>

      {/* Submission History Table */}
      <section className="space-y-2.5">
        <h2 className="text-base font-bold text-slate-900">
          Lịch sử đã gửi trên InstantIndexer ({logs.length})
        </h2>

        {logs.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 bg-white p-8 text-center text-sm text-slate-500">
            Chưa có lượt gửi URL nào qua InstantIndexer trên hệ thống.
          </div>
        ) : (
          <div
            tabIndex={0}
            role="region"
            aria-labelledby="instant-logs-caption"
            className="table-wrapper"
          >
            <table className="responsive-table instant-logs-table" style={instantTableLabels}>
              <caption id="instant-logs-caption">
                Lịch sử các lượt đẩy link qua InstantIndexer
              </caption>
              <thead>
                <tr>
                  <th scope="col">Project</th>
                  <th scope="col">Loại</th>
                  <th scope="col">Số URL</th>
                  <th scope="col">Credit dùng</th>
                  <th scope="col">Thời gian</th>
                  <th scope="col">Chi tiết</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((log) => (
                  <tr key={log.id}>
                    <th scope="row">{log.project}</th>
                    <td>
                      <span
                        className={`inline-flex rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                          log.mode === 'instant'
                            ? 'bg-amber-50 text-amber-700'
                            : 'bg-emerald-50 text-emerald-700'
                        }`}
                      >
                        {log.mode}
                      </span>
                    </td>
                    <td className="font-semibold tabular-nums">{log.urlsSubmitted}</td>
                    <td className="tabular-nums">-{log.creditsUsed.toLocaleString('vi-VN')}</td>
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

      {/* Submitted URLs Native Modal Dialog */}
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
                <span className="text-xs font-semibold text-emerald-700">
                  {activeLog.mode.toUpperCase()} • {activeLog.urlsSubmitted} URL • -{activeLog.creditsUsed} credit
                </span>
                <h1 id={modalTitleId} className="mt-1 text-base font-bold text-slate-900">
                  {activeLog.project}
                </h1>
              </div>
              <button
                type="button"
                onClick={() => dialogRef.current?.close('cancel')}
                className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                aria-label="Đóng chi tiết URL"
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
                      className="block truncate font-mono text-slate-800 hover:text-emerald-700 hover:underline"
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
