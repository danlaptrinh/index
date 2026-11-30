import { useCallback, useEffect, useMemo, useState, type CSSProperties, type FormEvent } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  Clock,
  Copy,
  Download,
  FileCode2,
  RefreshCw,
  RotateCcw,
  Send,
  Trash2,
} from 'lucide-react';
import { api, ApiError, type GenerateHubResponse, type QueueJobsResponse } from '../lib/api';
import { formatDateTime } from '../lib/format';
import { UrlToolbox } from './UrlToolbox';

const queueTableLabels: CSSProperties = {
  '--label-2': '"Nguồn"',
  '--label-3': '"Trạng thái"',
  '--label-4': '"Kết quả"',
  '--label-5': '"Cập nhật"',
} as CSSProperties;

function queueStatusBadge(status: string) {
  switch (status) {
    case 'done':
      return <span className="inline-flex rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-700">Hoàn tất</span>;
    case 'quota_wait':
      return <span className="inline-flex rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-semibold text-amber-700">Chờ quota</span>;
    case 'failed':
      return <span className="inline-flex rounded-full bg-rose-50 px-2.5 py-0.5 text-xs font-semibold text-rose-700">Lỗi</span>;
    case 'processing':
      return <span className="inline-flex rounded-full bg-sky-50 px-2.5 py-0.5 text-xs font-semibold text-sky-700">Đang chạy</span>;
    default:
      return <span className="inline-flex rounded-full bg-slate-100 px-2.5 py-0.5 text-xs font-semibold text-slate-700">Chờ chạy</span>;
  }
}

export function HubQueuePanel() {
  // Hub Generator State
  const [hubTitle, setHubTitle] = useState('Backlink Crawl Hub');
  const [hubUrl, setHubUrl] = useState('https://domain-cua-ban.com/backlink-hub-rss.xml');
  const [hubFormat, setHubFormat] = useState<'html' | 'rss' | 'sitemap'>('html');
  const [hubLinksText, setHubLinksText] = useState('');
  const [generating, setGenerating] = useState(false);
  const [hubResult, setHubResult] = useState<GenerateHubResponse | null>(null);
  const [copiedHub, setCopiedHub] = useState(false);

  // Queue State
  const [queueProvider, setQueueProvider] = useState<'google' | 'instantindexer'>('google');
  const [queueLinksText, setQueueLinksText] = useState('');
  const [queueing, setQueueing] = useState(false);
  const [queueData, setQueueData] = useState<QueueJobsResponse | null>(null);
  const [refreshingQueue, setRefreshingQueue] = useState(false);

  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const validHubCount = useMemo(
    () =>
      hubLinksText
        .split(/\r?\n/)
        .map((s) => s.trim())
        .filter((s) => /^https?:\/\/\S+$/i.test(s)).length,
    [hubLinksText],
  );

  const validQueueCount = useMemo(
    () =>
      queueLinksText
        .split(/\r?\n/)
        .map((s) => s.trim())
        .filter((s) => /^https?:\/\/\S+$/i.test(s)).length,
    [queueLinksText],
  );

  const loadQueue = useCallback(async () => {
    setRefreshingQueue(true);
    try {
      const res = await api.getQueueJobs();
      setQueueData(res);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
    } finally {
      setRefreshingQueue(false);
    }
  }, []);

  useEffect(() => {
    void loadQueue();
  }, [loadQueue]);

  const handleGenerateHub = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setGenerating(true);
    try {
      const res = await api.generateHub({
        format: hubFormat,
        title: hubTitle,
        hubUrl,
        linksText: hubLinksText,
      });
      setHubResult(res);
      setNotice(`Đã tạo file ${res.filename} chứa ${res.urlCount} URL.`);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể tạo trang Hub');
    } finally {
      setGenerating(false);
    }
  };

  const handleDownloadHub = () => {
    if (!hubResult) return;
    const blob = new Blob([hubResult.content], { type: hubResult.contentType });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = hubResult.filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  const handleCopyHub = async () => {
    if (!hubResult) return;
    await navigator.clipboard.writeText(hubResult.content);
    setCopiedHub(true);
    setTimeout(() => setCopiedHub(false), 1800);
  };

  const handleEnqueue = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setQueueing(true);
    try {
      const res = await api.enqueueJobs({
        provider: queueProvider,
        linksText: queueLinksText,
        options: queueProvider === 'google' ? { actionType: 'URL_UPDATED' } : { instant: false, project: 'queue_batch' },
      });
      setQueueLinksText('');
      setNotice(`Đã đưa ${res.queuedCount} URL vào Hàng đợi chạy nền (Worker chạy mỗi 15 giây).`);
      await loadQueue();
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể thêm vào hàng đợi');
    } finally {
      setQueueing(false);
    }
  };

  const handleRetryFailed = async () => {
    const res = await api.retryFailedJobs();
    setNotice(`Đã kích hoạt thử lại ${res.retriedCount} job.`);
    await loadQueue();
  };

  const handleClearCompleted = async () => {
    const res = await api.clearCompletedJobs();
    setNotice(`Đã dọn ${res.deletedCount} job đã hoàn tất.`);
    await loadQueue();
  };

  return (
    <div className="space-y-6">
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

      {/* Section 1: Hub / RSS Generator */}
      <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h1 className="text-lg font-bold text-slate-900">
              1. Tạo trang HTML / RSS / Sitemap Hub kéo Googlebot (0đ)
            </h1>
            <p className="text-xs text-slate-500">
              Gom backlink thành 1 trang Hub/RSS đặt lên site vệ tinh của bạn, rồi bắn chính URL trang Hub đó qua Google Indexing API.
            </p>
          </div>
          <FileCode2 className="h-6 w-6 text-violet-600" />
        </div>

        <form onSubmit={handleGenerateHub} className="mt-4 space-y-3.5">
          <div className="grid gap-3 sm:grid-cols-3">
            <div>
              <label htmlFor="hub-title" className="block text-xs font-medium text-slate-600">
                Tiêu đề trang Hub / RSS
              </label>
              <input
                id="hub-title"
                type="text"
                value={hubTitle}
                onChange={(e) => setHubTitle(e.target.value)}
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-violet-500 focus:outline-none"
              />
            </div>

            <div>
              <label htmlFor="hub-format" className="block text-xs font-medium text-slate-600">
                Định dạng xuất
              </label>
              <select
                id="hub-format"
                value={hubFormat}
                onChange={(e) => setHubFormat(e.target.value as 'html' | 'rss' | 'sitemap')}
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm focus:border-violet-500 focus:outline-none"
              >
                <option value="html">HTML Hub Page (.html)</option>
                <option value="rss">RSS 2.0 Feed (.xml)</option>
                <option value="sitemap">XML Sitemap (.xml)</option>
              </select>
            </div>

            <div>
              <label htmlFor="hub-url" className="block text-xs font-medium text-slate-600">
                URL công khai của file RSS (cho RSS)
              </label>
              <input
                id="hub-url"
                type="url"
                value={hubUrl}
                onChange={(e) => setHubUrl(e.target.value)}
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs focus:border-violet-500 focus:outline-none"
              />
            </div>
          </div>

          <UrlToolbox linksText={hubLinksText} onChangeLinks={setHubLinksText} />

          <div>
            <div className="flex items-center justify-between">
              <label htmlFor="hub-links" className="block text-sm font-medium text-slate-700">
                Danh sách Backlink cần kéo bot ({validHubCount} URL)
              </label>
            </div>
            <textarea
              id="hub-links"
              rows={4}
              required
              spellCheck={false}
              value={hubLinksText}
              onChange={(e) => setHubLinksText(e.target.value)}
              placeholder={"https://web2.example/bai-1\nhttps://wiki.example/bai-2"}
              className="mt-1 w-full rounded-lg border border-slate-300 p-3 font-mono text-xs focus:border-violet-500 focus:outline-none"
            />
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={generating || validHubCount === 0}
              className="inline-flex items-center gap-2 rounded-xl bg-violet-600 px-5 py-2 text-sm font-semibold text-white shadow-sm hover:bg-violet-700 disabled:opacity-50"
            >
              <FileCode2 className="h-4 w-4" />
              {generating ? 'Đang tạo...' : 'Tạo & Xem trước file Hub'}
            </button>
          </div>
        </form>

        {hubResult && (
          <div className="mt-4 rounded-xl border border-violet-200 bg-slate-50 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2 pb-2.5">
              <span className="font-mono text-xs font-bold text-violet-800">
                {hubResult.filename} ({hubResult.urlCount} URL)
              </span>
              <div className="flex gap-2">
                <button
                  type="button"
                  onClick={() => void handleCopyHub()}
                  className="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-3 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-100"
                >
                  <Copy className="h-3.5 w-3.5" />
                  {copiedHub ? 'Đã sao chép' : 'Sao chép code'}
                </button>
                <button
                  type="button"
                  onClick={handleDownloadHub}
                  className="inline-flex items-center gap-1 rounded-lg bg-slate-900 px-3 py-1 text-xs font-semibold text-white hover:bg-slate-800"
                >
                  <Download className="h-3.5 w-3.5" />
                  Tải file về
                </button>
              </div>
            </div>
            <pre className="max-h-56 overflow-auto rounded-lg border border-slate-200 bg-white p-3 font-mono text-[11px] text-slate-800">
              {hubResult.content}
            </pre>
          </div>
        )}
      </section>

      {/* Section 2: Background Queue */}
      <section className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-lg font-bold text-slate-900">
              2. Hàng đợi Index chạy nền tự động (Background Worker)
            </h2>
            <p className="text-xs text-slate-500">
              Worker xử lý tự động mỗi 15 giây, tự xoay Service Account Google hoặc đợi sang ngày mới nếu hết quota.
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <span className="rounded-lg bg-slate-100 px-2.5 py-1 text-xs font-semibold text-slate-700 tabular-nums">
              Chờ: {queueData?.counts.pending ?? 0}
            </span>
            <span className="rounded-lg bg-amber-50 px-2.5 py-1 text-xs font-semibold text-amber-700 tabular-nums">
              Chờ quota: {queueData?.counts.quotaWait ?? 0}
            </span>
            <span className="rounded-lg bg-emerald-50 px-2.5 py-1 text-xs font-semibold text-emerald-700 tabular-nums">
              Xong: {queueData?.counts.done ?? 0}
            </span>
            <span className="rounded-lg bg-rose-50 px-2.5 py-1 text-xs font-semibold text-rose-700 tabular-nums">
              Lỗi: {queueData?.counts.failed ?? 0}
            </span>

            <button
              type="button"
              onClick={() => void loadQueue()}
              disabled={refreshingQueue}
              className="rounded-lg border border-slate-200 p-1.5 text-slate-600 hover:bg-slate-50"
              aria-label="Làm mới hàng đợi"
            >
              <RefreshCw className={`h-4 w-4 ${refreshingQueue ? 'animate-spin' : ''}`} />
            </button>
          </div>
        </div>

        <form onSubmit={handleEnqueue} className="space-y-3 rounded-xl border border-slate-200 bg-slate-50 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label htmlFor="q-provider" className="text-xs font-semibold text-slate-700">
              Đưa nhanh tối đa 2.000 URL vào hàng đợi:
            </label>
            <select
              id="q-provider"
              value={queueProvider}
              onChange={(e) => setQueueProvider(e.target.value as 'google' | 'instantindexer')}
              className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-800"
            >
              <option value="google">Google Indexing API (Tự xoay key)</option>
              <option value="instantindexer">InstantIndexer (1 credit/URL)</option>
            </select>
          </div>

          <textarea
            rows={3}
            required
            spellCheck={false}
            value={queueLinksText}
            onChange={(e) => setQueueLinksText(e.target.value)}
            placeholder="Dán danh sách URL cần xếp hàng đẩy nền..."
            className="w-full rounded-lg border border-slate-300 bg-white p-2.5 font-mono text-xs focus:border-slate-500 focus:outline-none"
          />

          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex gap-2">
              <button
                type="button"
                onClick={() => void handleRetryFailed()}
                className="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100"
              >
                <RotateCcw className="h-3.5 w-3.5" />
                Thử lại mục lỗi
              </button>
              <button
                type="button"
                onClick={() => void handleClearCompleted()}
                className="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100"
              >
                <Trash2 className="h-3.5 w-3.5" />
                Dọn mục xong
              </button>
            </div>

            <button
              type="submit"
              disabled={queueing || validQueueCount === 0}
              className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-4 py-1.5 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
            >
              <Clock className="h-3.5 w-3.5" />
              <Send className="h-3.5 w-3.5" />
              {queueing ? 'Đang xếp hàng...' : `Xếp hàng ${validQueueCount} URL`}
            </button>
          </div>
        </form>

        {queueData && queueData.jobs.length > 0 && (
          <div tabIndex={0} role="region" aria-labelledby="queue-jobs-caption" className="table-wrapper">
            <table className="responsive-table queue-jobs-table" style={queueTableLabels}>
              <caption id="queue-jobs-caption">Danh sách URL trong hàng đợi index chạy nền</caption>
              <thead>
                <tr>
                  <th scope="col">URL</th>
                  <th scope="col">Nguồn</th>
                  <th scope="col">Trạng thái</th>
                  <th scope="col">Kết quả</th>
                  <th scope="col">Cập nhật</th>
                </tr>
              </thead>
              <tbody>
                {queueData.jobs.map((j) => (
                  <tr key={j.id}>
                    <th scope="row" className="max-w-xs truncate font-mono text-xs">
                      {j.targetUrl}
                    </th>
                    <td className="text-xs font-semibold uppercase">{j.provider}</td>
                    <td>{queueStatusBadge(j.status)}</td>
                    <td className="max-w-xs truncate text-xs text-slate-600" title={j.lastMessage}>
                      {j.lastHttpStatus ? `[${j.lastHttpStatus}] ` : ''}
                      {j.lastMessage || 'Đang chờ'}
                    </td>
                    <td className="whitespace-nowrap text-xs text-slate-500">
                      {formatDateTime(j.updatedAt)}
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
