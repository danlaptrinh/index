import { useEffect, useState, type FormEvent } from 'react';
import { AlertCircle, CheckCircle2, Clock, Copy, Eye, RefreshCw } from 'lucide-react';
import { api, ApiError, type RotateResult } from '../lib/api';
import { formatDateTime } from '../lib/format';

export function RotatePage() {
  const [key, setKey] = useState('');
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<RotateResult | null>(null);
  const [countdown, setCountdown] = useState(0);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (countdown <= 0) return;
    const timer = setInterval(() => {
      setCountdown((prev) => (prev > 0 ? prev - 1 : 0));
    }, 1000);
    return () => clearInterval(timer);
  }, [countdown]);

  const runAction = async (checkOnly: boolean) => {
    setError('');
    setLoading(true);
    try {
      const res = await api.rotateKey(key, checkOnly);
      setResult(res);
      setCountdown(res.timeRemaining ?? 0);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể kết nối tới API xoay IP HomeProxy');
    } finally {
      setLoading(false);
    }
  };

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    void runAction(false);
  };

  const copyProxy = async () => {
    if (!result?.proxy) return;
    await navigator.clipboard.writeText(result.proxy);
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  };

  return (
    <main className="mx-auto max-w-3xl space-y-6 px-4 py-8 sm:px-6">
      <section className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm">
        <h1 className="text-2xl font-bold text-slate-900">Công cụ Kiểm tra &amp; Xoay IP (Key API)</h1>
        <p className="mt-1.5 text-sm text-slate-600">
          Kết nối trực tiếp API <code>/api/v3/users/rotatev2</code> của HomeProxy. Bạn có thể kiểm
          tra thông tin proxy hiện tại (không xoay IP) hoặc yêu cầu cấp IP mới.
        </p>

        <form onSubmit={handleSubmit} className="mt-5 space-y-4">
          <div>
            <label htmlFor="rotate-key" className="block text-sm font-medium text-slate-700">
              Key Xoay Proxy
            </label>
            <input
              id="rotate-key"
              type="text"
              required
              spellCheck={false}
              value={key}
              onChange={(e) => setKey(e.target.value)}
              placeholder="Nhập Key Xoay được cấp sau khi mua..."
              className="mt-1.5 w-full rounded-lg border border-slate-300 px-3.5 py-2.5 font-mono text-sm text-slate-900 focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 focus:outline-none"
            />
          </div>

          <div className="flex flex-wrap gap-3">
            <button
              type="button"
              onClick={() => void runAction(true)}
              disabled={loading || !key.trim()}
              className="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-sm font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            >
              <Eye className="h-4 w-4" />
              Xem thông tin (Không xoay)
            </button>
            <button
              type="submit"
              disabled={loading || !key.trim()}
              className="inline-flex items-center gap-2 rounded-lg bg-emerald-600 px-5 py-2.5 text-sm font-semibold text-white shadow-sm hover:bg-emerald-700 disabled:opacity-50"
            >
              <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} />
              {loading ? 'Đang gọi HomeProxy...' : 'Xoay IP mới'}
            </button>
          </div>
        </form>

        {error && (
          <div
            role="alert"
            className="mt-4 flex items-center gap-2 rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-700"
          >
            <AlertCircle className="h-4 w-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        {result && (
          <div className="mt-6 rounded-xl border border-emerald-200 bg-emerald-50/70 p-5">
            <div className="flex items-center gap-2 text-sm font-semibold text-emerald-800">
              <CheckCircle2 className="h-5 w-5 text-emerald-600" />
              <span>{result.message || 'Thành công'}</span>
            </div>

            <div className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-emerald-200 bg-white px-4 py-3">
              <code className="font-mono text-base font-bold text-slate-900">{result.proxy}</code>
              <button
                type="button"
                onClick={copyProxy}
                className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3 py-1.5 text-xs font-semibold text-white hover:bg-slate-800"
              >
                <Copy className="h-3.5 w-3.5" />
                {copied ? 'Đã sao chép' : 'Sao chép Proxy'}
              </button>
            </div>

            <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-3">
              <div className="rounded-lg bg-white p-3">
                <dt className="text-xs text-slate-500">Khu vực / Nhà mạng</dt>
                <dd className="mt-0.5 font-semibold text-slate-900">
                  {result.location || '—'} • {result.provider || '—'}
                </dd>
              </div>
              <div className="rounded-lg bg-white p-3">
                <dt className="text-xs text-slate-500">Lần xoay gần nhất</dt>
                <dd className="mt-0.5 font-semibold text-slate-900">
                  {formatDateTime(result.lastRotate)}
                </dd>
              </div>
              <div className="rounded-lg bg-white p-3">
                <dt className="flex items-center gap-1 text-xs text-slate-500">
                  <Clock className="h-3.5 w-3.5" /> Chờ xoay tiếp
                </dt>
                <dd className="mt-0.5 font-bold text-emerald-700 tabular-nums">{countdown} giây</dd>
              </div>
            </dl>
          </div>
        )}
      </section>
    </main>
  );
}
