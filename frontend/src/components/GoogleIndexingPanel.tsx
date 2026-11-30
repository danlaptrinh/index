import { useCallback, useEffect, useMemo, useState, type CSSProperties, type ChangeEvent, type FormEvent } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  Clock,
  HelpCircle,
  Plus,
  RefreshCw,
  Send,
  Trash2,
  Upload,
} from 'lucide-react';
import {
  api,
  ApiError,
  type GoogleAccountsResponse,
  type GoogleIndexingLog,
  type GooglePublishResponse,
} from '../lib/api';
import { formatDateTime } from '../lib/format';
import { UrlToolbox } from './UrlToolbox';

const googleTableLabels: CSSProperties = {
  '--label-2': '"Service Account"',
  '--label-3': '"Loại"',
  '--label-4': '"HTTP"',
  '--label-5': '"Thời gian"',
} as CSSProperties;

export function GoogleIndexingPanel() {
  const [accountsData, setAccountsData] = useState<GoogleAccountsResponse | null>(null);
  const [logs, setLogs] = useState<GoogleIndexingLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [showGuide, setShowGuide] = useState(false);

  // Add service account form
  const [label, setLabel] = useState('');
  const [dailyLimit, setDailyLimit] = useState(200);
  const [saJSON, setSaJSON] = useState('');
  const [addingSA, setAddingSA] = useState(false);

  // Publish form
  const [actionType, setActionType] = useState<'URL_UPDATED' | 'URL_DELETED'>('URL_UPDATED');
  const [linksText, setLinksText] = useState('');
  const [publishing, setPublishing] = useState(false);
  const [queueing, setQueueing] = useState(false);
  const [lastBatch, setLastBatch] = useState<GooglePublishResponse | null>(null);

  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const validLinks = useMemo(() => {
    const seen = new Set<string>();
    const out: string[] = [];
    for (const line of linksText.split(/\r?\n/)) {
      const s = line.trim();
      if (s && /^https?:\/\/\S+$/i.test(s) && !seen.has(s)) {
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
      const [accRes, logsRes] = await Promise.all([
        api.getGoogleAccounts(),
        api.getGoogleLogs(),
      ]);
      setAccountsData(accRes);
      setLogs(logsRes.logs);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không tải được dữ liệu Google Indexing API');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void loadData(false);
  }, [loadData]);

  const handleFileUpload = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        setSaJSON(reader.result);
        if (!label) {
          setLabel(file.name.replace(/\.json$/i, ''));
        }
      }
    };
    reader.readAsText(file);
  };

  const handleAddSA = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setAddingSA(true);
    try {
      const res = await api.addGoogleAccount({
        label,
        serviceAccountJson: saJSON,
        dailyLimit,
      });
      setSaJSON('');
      setLabel('');
      setNotice(`Đã thêm Service Account: ${res.account.clientEmail}`);
      await loadData(true);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể thêm Service Account JSON');
    } finally {
      setAddingSA(false);
    }
  };

  const handleDeleteSA = async (id: string, email: string) => {
    if (!window.confirm(`Xóa Service Account "${email}"?`)) return;
    setError('');
    try {
      await api.deleteGoogleAccount(id);
      await loadData(true);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không xóa được Service Account');
    }
  };

  const handlePublishNow = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setLastBatch(null);
    setPublishing(true);
    try {
      const res = await api.publishGoogleUrls({ linksText, actionType });
      setLastBatch(res);
      setNotice(
        `Đã xử lý ${res.submitted} URL: thành công ${res.succeeded}, lỗi ${res.failed}${
          res.quotaExhausted ? ' (hết quota ngày hiện tại)' : ''
        }.`,
      );
      if (res.succeeded > 0 && res.failed === 0) {
        setLinksText('');
      }
      await loadData(true);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không gửi được Google Indexing API');
    } finally {
      setPublishing(false);
    }
  };

  const handleEnqueue = async () => {
    setError('');
    setNotice('');
    setQueueing(true);
    try {
      const res = await api.enqueueJobs({
        provider: 'google',
        linksText,
        options: { actionType },
      });
      setLinksText('');
      setNotice(
        `Đã đưa ${res.queuedCount} URL vào Hàng đợi chạy nền (tự xoay Service Account & tự chờ nếu hết quota ngày).`,
      );
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không đưa được vào hàng đợi');
    } finally {
      setQueueing(false);
    }
  };

  if (loading) {
    return (
      <div className="rounded-2xl border border-slate-200 bg-white p-8 text-center text-sm text-slate-500">
        Đang tải Google Indexing API...
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {/* Compact Header */}
      <section className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white px-5 py-4 shadow-sm">
        <div>
          <h1 className="text-xl font-bold text-slate-900">Google Indexing API (Xoay nhiều Key)</h1>
          <p className="text-xs text-slate-500">
            Tự xoay nhiều Google Service Account JSON (200 URL/ngày/key) cho website bạn sở hữu trên Search Console
          </p>
        </div>

        <div className="flex items-center gap-2">
          <div className="inline-flex items-center gap-2 rounded-xl border border-blue-200 bg-blue-50 px-3.5 py-1.5">
            <span className="text-xs font-medium text-blue-800">Quota còn hôm nay:</span>
            <span className="text-lg font-extrabold text-blue-700 tabular-nums">
              {accountsData?.totalRemaining ?? 0} / {accountsData?.totalDailyLimit ?? 0}
            </span>
          </div>

          <button
            type="button"
            onClick={() => setShowGuide((g) => !g)}
            className="rounded-xl border border-slate-200 bg-white p-2 text-slate-600 hover:bg-slate-50"
            title="Hướng dẫn lấy file JSON & cấp quyền Owner"
            aria-label="Hướng dẫn Google Indexing API"
          >
            <HelpCircle className="h-4 w-4" />
          </button>

          <button
            type="button"
            onClick={() => void loadData(true)}
            disabled={refreshing}
            className="rounded-xl border border-slate-200 bg-white p-2 text-slate-600 hover:bg-slate-50 disabled:opacity-50"
            aria-label="Làm mới Google Indexing"
          >
            <RefreshCw className={`h-4 w-4 ${refreshing ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </section>

      {showGuide && (
        <div className="rounded-2xl border border-blue-200 bg-blue-50/70 p-4 text-xs leading-relaxed text-blue-950">
          <strong className="block text-sm">Cách bật Google Indexing API miễn phí (200 link/ngày/key):</strong>
          <ol className="mt-1.5 list-decimal space-y-1 pl-5">
            <li>Vào Google Cloud Console → bật <strong>Web Search Indexing API</strong> → tạo <strong>Service Account</strong> và tải file <code>service_account.json</code>.</li>
            <li>Upload nhiều file <code>.json</code> từ các Project khác nhau xuống bên dưới để gộp quota (VD: 5 key = 1.000 link/ngày).</li>
            <li>Copy từng <code>client_email</code> (đuôi <code>@....iam.gserviceaccount.com</code>) và thêm làm <strong>Chủ sở hữu (Owner)</strong> trong Google Search Console của website bạn.</li>
          </ol>
        </div>
      )}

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

      {/* Service Accounts Manager */}
      <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-bold text-slate-900">
            1. Danh sách Google Service Account ({accountsData?.accounts.length ?? 0})
          </h2>
          <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-blue-200 bg-blue-50 px-3 py-1.5 text-xs font-semibold text-blue-700 hover:bg-blue-100">
            <Upload className="h-3.5 w-3.5" />
            Chọn file .json
            <input type="file" accept=".json,application/json" onChange={handleFileUpload} className="hidden" />
          </label>
        </div>

        <form onSubmit={handleAddSA} className="mt-3.5 space-y-3">
          <div className="grid gap-3 sm:grid-cols-[1fr_160px]">
            <div>
              <label htmlFor="gi-label" className="block text-xs font-medium text-slate-600">
                Tên gợi nhớ (tuỳ chọn)
              </label>
              <input
                id="gi-label"
                type="text"
                value={label}
                onChange={(e) => setLabel(e.target.value)}
                placeholder="VD: GCP Project 1"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none"
              />
            </div>

            <div>
              <label htmlFor="gi-limit" className="block text-xs font-medium text-slate-600">
                Quota / ngày
              </label>
              <input
                id="gi-limit"
                type="number"
                min={1}
                max={5000}
                value={dailyLimit}
                onChange={(e) => setDailyLimit(Number(e.target.value) || 200)}
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold tabular-nums focus:border-blue-500 focus:outline-none"
              />
            </div>
          </div>

          <div>
            <label htmlFor="gi-json" className="block text-xs font-medium text-slate-600">
              Nội dung Service Account JSON (được mã hóa AES-256-GCM khi lưu)
            </label>
            <textarea
              id="gi-json"
              rows={3}
              required
              spellCheck={false}
              value={saJSON}
              onChange={(e) => setSaJSON(e.target.value)}
              placeholder='{"type": "service_account", "project_id": "...", "private_key": "...", "client_email": "..."}'
              className="mt-1 w-full rounded-lg border border-slate-300 p-2.5 font-mono text-xs focus:border-blue-500 focus:outline-none"
            />
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={addingSA || !saJSON.trim()}
              className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
            >
              <Plus className="h-4 w-4" />
              {addingSA ? 'Đang kiểm tra...' : 'Thêm Service Account'}
            </button>
          </div>
        </form>

        {accountsData && accountsData.accounts.length > 0 && (
          <div className="mt-4 divide-y divide-slate-100 rounded-xl border border-slate-200">
            {accountsData.accounts.map((acc) => {
              const pct = Math.min(100, Math.round((acc.usedToday / Math.max(1, acc.dailyLimit)) * 100));
              return (
                <div key={acc.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5 text-sm">
                  <div className="min-w-0">
                    <div className="font-semibold text-slate-900">
                      {acc.label || acc.projectId || 'Service Account'}
                    </div>
                    <div className="truncate font-mono text-xs text-slate-500">{acc.clientEmail}</div>
                  </div>

                  <div className="flex items-center gap-3">
                    <div className="w-36">
                      <div className="flex justify-between text-[11px] font-semibold text-slate-600 tabular-nums">
                        <span>Đã dùng: {acc.usedToday}/{acc.dailyLimit}</span>
                        <span>Còn {acc.remaining}</span>
                      </div>
                      <div className="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-slate-200">
                        <div className="h-full bg-blue-600" style={{ width: `${pct}%` }} />
                      </div>
                    </div>

                    <button
                      type="button"
                      onClick={() => void handleDeleteSA(acc.id, acc.clientEmail)}
                      className="rounded-lg border border-rose-200 p-1.5 text-rose-700 hover:bg-rose-50"
                      aria-label={`Xóa ${acc.clientEmail}`}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* Publish URLs Form */}
      <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-bold text-slate-900">2. Gửi URL qua Google Indexing API</h2>
          <select
            aria-label="Hành động Google Indexing"
            value={actionType}
            onChange={(e) => setActionType(e.target.value as 'URL_UPDATED' | 'URL_DELETED')}
            className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700"
          >
            <option value="URL_UPDATED">URL_UPDATED (Cập nhật / Index mới)</option>
            <option value="URL_DELETED">URL_DELETED (Xóa URL khỏi Google)</option>
          </select>
        </div>

        <form onSubmit={handlePublishNow} className="mt-3.5 space-y-3">
          <UrlToolbox linksText={linksText} onChangeLinks={setLinksText} />

          <div>
            <div className="flex items-center justify-between">
              <label htmlFor="gi-links" className="block text-sm font-medium text-slate-700">
                Danh sách URL (mỗi dòng 1 link)
              </label>
              <span className="text-xs font-medium text-slate-500 tabular-nums">
                Hợp lệ: <strong className="text-blue-700">{validLinks.length}</strong> URL
              </span>
            </div>
            <textarea
              id="gi-links"
              rows={5}
              required
              spellCheck={false}
              value={linksText}
              onChange={(e) => setLinksText(e.target.value)}
              placeholder={"https://domain-cua-ban.com/bai-moi-1\nhttps://domain-cua-ban.com/bai-moi-2"}
              className="mt-1 w-full rounded-lg border border-slate-300 p-3 font-mono text-xs text-slate-900 focus:border-blue-500 focus:ring-2 focus:ring-blue-200 focus:outline-none"
            />
          </div>

          <div className="flex flex-wrap justify-end gap-2">
            <button
              type="button"
              onClick={() => void handleEnqueue()}
              disabled={queueing || validLinks.length === 0}
              className="inline-flex items-center gap-1.5 rounded-xl border border-blue-200 bg-blue-50 px-4 py-2 text-sm font-semibold text-blue-800 hover:bg-blue-100 disabled:opacity-50"
            >
              <Clock className="h-4 w-4" />
              {queueing ? 'Đang đưa vào hàng đợi...' : `Đưa ${validLinks.length} link vào Hàng đợi`}
            </button>

            <button
              type="submit"
              disabled={publishing || validLinks.length === 0 || validLinks.length > 200}
              className="inline-flex items-center gap-1.5 rounded-xl bg-blue-600 px-5 py-2 text-sm font-semibold text-white shadow-sm hover:bg-blue-700 disabled:opacity-50"
            >
              <Send className="h-4 w-4" />
              {publishing ? 'Đang gửi Google...' : `Gửi ngay (${Math.min(validLinks.length, 200)} link)`}
            </button>
          </div>
        </form>

        {lastBatch && (
          <div className="mt-4 max-h-48 overflow-y-auto rounded-xl border border-slate-200 bg-slate-50 p-3 text-xs">
            <ul className="space-y-1">
              {lastBatch.results.map((r, i) => (
                <li key={`${r.url}-${i}`} className="flex items-center justify-between gap-2">
                  <span className="truncate font-mono text-slate-800">{r.url}</span>
                  <span className={`shrink-0 font-semibold ${r.success ? 'text-emerald-700' : 'text-rose-700'}`}>
                    HTTP {r.httpStatus} • {r.message}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        )}
      </section>

      {/* Logs Table */}
      <section className="space-y-2.5">
        <h2 className="text-base font-bold text-slate-900">
          Lịch sử Google Indexing API ({logs.length})
        </h2>

        {logs.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 bg-white p-8 text-center text-sm text-slate-500">
            Chưa có lượt gửi Google Indexing API nào.
          </div>
        ) : (
          <div tabIndex={0} role="region" aria-labelledby="google-logs-caption" className="table-wrapper">
            <table className="responsive-table google-logs-table" style={googleTableLabels}>
              <caption id="google-logs-caption">Lịch sử gửi URL qua Google Indexing API</caption>
              <thead>
                <tr>
                  <th scope="col">URL</th>
                  <th scope="col">Service Account</th>
                  <th scope="col">Loại</th>
                  <th scope="col">HTTP</th>
                  <th scope="col">Thời gian</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((l) => (
                  <tr key={l.id}>
                    <th scope="row" className="max-w-sm truncate font-mono text-xs">
                      {l.url}
                    </th>
                    <td className="font-mono text-xs">{l.accountEmail || '—'}</td>
                    <td className="text-xs font-semibold">{l.actionType}</td>
                    <td>
                      <span
                        className={`inline-flex rounded-full px-2 py-0.5 text-xs font-semibold tabular-nums ${
                          l.httpStatus >= 200 && l.httpStatus < 300
                            ? 'bg-emerald-50 text-emerald-700'
                            : 'bg-rose-50 text-rose-700'
                        }`}
                      >
                        {l.httpStatus}
                      </span>
                    </td>
                    <td className="whitespace-nowrap text-xs text-slate-500">
                      {formatDateTime(l.createdAt)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
