import { useState } from 'react';
import { CheckCircle2, FileSearch, Filter, Globe, XCircle } from 'lucide-react';
import { api, ApiError, type PrecheckResponse } from '../lib/api';

interface UrlToolboxProps {
  linksText: string;
  onChangeLinks: (next: string) => void;
}

export function UrlToolbox({ linksText, onChangeLinks }: UrlToolboxProps) {
  const [showSitemap, setShowSitemap] = useState(false);
  const [sitemapUrl, setSitemapUrl] = useState('');
  const [recentDays, setRecentDays] = useState(0);
  const [loadingSitemap, setLoadingSitemap] = useState(false);

  const [checking, setChecking] = useState(false);
  const [checkRes, setCheckRes] = useState<PrecheckResponse | null>(null);
  const [showDetails, setShowDetails] = useState(false);
  const [toolError, setToolError] = useState('');
  const [toolNotice, setToolNotice] = useState('');

  const handleLoadSitemap = async () => {
    if (!sitemapUrl.trim()) return;
    setLoadingSitemap(true);
    setToolError('');
    setToolNotice('');
    try {
      const res = await api.parseSitemap({
        sitemapUrl: sitemapUrl.trim(),
        maxUrls: 500,
        recentDays,
      });
      if (res.totalFound === 0) {
        setToolNotice('Không tìm thấy URL nào phù hợp trong sitemap này.');
        return;
      }
      const existing = linksText.trim();
      onChangeLinks(existing ? `${existing}\n${res.linksText}` : res.linksText);
      setToolNotice(`Đã nhập ${res.totalFound} URL từ sitemap.`);
      setShowSitemap(false);
    } catch (err) {
      if (err instanceof ApiError) setToolError(err.message);
      else setToolError('Không đọc được sitemap.xml');
    } finally {
      setLoadingSitemap(false);
    }
  };

  const handlePrecheck = async () => {
    if (!linksText.trim()) return;
    setChecking(true);
    setToolError('');
    setToolNotice('');
    try {
      const res = await api.precheckUrls(linksText);
      setCheckRes(res);
      setShowDetails(res.blockedCount > 0);
    } catch (err) {
      if (err instanceof ApiError) setToolError(err.message);
      else setToolError('Không thể kiểm tra URL');
    } finally {
      setChecking(false);
    }
  };

  const applyCleanLinks = () => {
    if (!checkRes) return;
    onChangeLinks(checkRes.cleanLinksText);
    setToolNotice(`Đã lọc giữ lại ${checkRes.indexableCount} URL sống & hợp lệ.`);
    setCheckRes(null);
    setShowDetails(false);
  };

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          onClick={() => setShowSitemap((s) => !s)}
          className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-100"
        >
          <Globe className="h-3.5 w-3.5 text-sky-600" />
          Nhập từ Sitemap.xml
        </button>

        <button
          type="button"
          onClick={() => void handlePrecheck()}
          disabled={checking || !linksText.trim()}
          className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-100 disabled:opacity-50"
        >
          <FileSearch className="h-3.5 w-3.5 text-emerald-600" />
          {checking ? 'Đang quét URL...' : 'Lọc URL sống / noindex'}
        </button>
      </div>

      {showSitemap && (
        <div className="flex flex-wrap items-end gap-2 rounded-xl border border-sky-200 bg-sky-50/70 p-3">
          <div className="min-w-[220px] flex-1">
            <label htmlFor="tb-sitemap-url" className="block text-[11px] font-semibold text-slate-700">
              Link sitemap.xml / sitemap_index.xml
            </label>
            <input
              id="tb-sitemap-url"
              type="url"
              value={sitemapUrl}
              onChange={(e) => setSitemapUrl(e.target.value)}
              placeholder="https://domain.com/sitemap.xml"
              className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-sky-500 focus:outline-none"
            />
          </div>

          <div className="w-36">
            <label htmlFor="tb-sitemap-days" className="block text-[11px] font-semibold text-slate-700">
              Lọc theo ngày
            </label>
            <select
              id="tb-sitemap-days"
              value={recentDays}
              onChange={(e) => setRecentDays(Number(e.target.value))}
              className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs focus:border-sky-500 focus:outline-none"
            >
              <option value={0}>Tất cả URL</option>
              <option value={1}>24 giờ qua</option>
              <option value={7}>7 ngày qua</option>
              <option value={30}>30 ngày qua</option>
            </select>
          </div>

          <button
            type="button"
            onClick={() => void handleLoadSitemap()}
            disabled={loadingSitemap || !sitemapUrl.trim()}
            className="rounded-lg bg-sky-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-sky-700 disabled:opacity-50"
          >
            {loadingSitemap ? 'Đang đọc...' : 'Lấy URL'}
          </button>
        </div>
      )}

      {checkRes && (
        <div className="rounded-xl border border-slate-200 bg-slate-50 p-3 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-3">
              <span className="inline-flex items-center gap-1 font-semibold text-emerald-700">
                <CheckCircle2 className="h-3.5 w-3.5" />
                Sống / Index được: {checkRes.indexableCount}
              </span>
              <span className="inline-flex items-center gap-1 font-semibold text-rose-700">
                <XCircle className="h-3.5 w-3.5" />
                Chết / Noindex: {checkRes.blockedCount}
              </span>
            </div>

            <div className="flex items-center gap-2">
              {checkRes.blockedCount > 0 && (
                <button
                  type="button"
                  onClick={applyCleanLinks}
                  className="inline-flex items-center gap-1 rounded-lg bg-emerald-600 px-2.5 py-1 font-semibold text-white hover:bg-emerald-700"
                >
                  <Filter className="h-3 w-3" />
                  Chỉ giữ {checkRes.indexableCount} link sạch
                </button>
              )}
              <button
                type="button"
                onClick={() => setShowDetails((d) => !d)}
                className="font-semibold text-slate-600 underline"
              >
                {showDetails ? 'Ẩn chi tiết' : 'Xem chi tiết'}
              </button>
            </div>
          </div>

          {showDetails && (
            <ul className="mt-2.5 max-h-44 space-y-1 overflow-y-auto border-t border-slate-200 pt-2">
              {checkRes.results.map((r) => (
                <li key={r.url} className="flex items-center justify-between gap-2">
                  <span className="truncate font-mono text-[11px] text-slate-700">{r.url}</span>
                  <span
                    className={`shrink-0 rounded px-1.5 py-0.5 text-[11px] font-semibold ${
                      r.indexable
                        ? 'bg-emerald-100 text-emerald-800'
                        : 'bg-rose-100 text-rose-800'
                    }`}
                  >
                    {r.reason}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      {toolNotice && <p className="text-xs font-medium text-emerald-700">{toolNotice}</p>}
      {toolError && <p className="text-xs font-medium text-rose-600">{toolError}</p>}
    </div>
  );
}
