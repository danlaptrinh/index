export interface User {
  id: string;
  fullName: string;
  email: string;
  phone: string;
  role: string;
  balance: number;
  createdAt: string;
}

export interface HomeProxyAccount {
  id: string;
  userName: string;
  email: string;
  phone: string;
  fullName: string;
  balance: number;
  merchantId: string;
  merchantCode: string;
  syncedAt: string;
}

export interface AuthResponse {
  user: User;
  balanceSource?: string;
  homeproxyAccount?: HomeProxyAccount;
}

export interface Product {
  id: string;
  name: string;
  slug: string;
  description: string;
  provider: string;
  imageUrl: string;
  price: number;
  originPrice: number;
  categoryId: string;
  categoryName: string;
  categoryType: number;
  typeLabel: string;
  period: string;
  unit: string;
  status: string;
}

export interface ProductsResponse {
  products: Product[];
  summary: {
    total: number;
    staticCount: number;
    rotateCount: number;
    providers: string[];
    syncedAt: string;
    markupPercent: number;
    orderMode: string;
  };
}

export interface Order {
  id: string;
  orderCode: string;
  productId: string;
  productName: string;
  categoryType: number;
  categoryName: string;
  provider: string;
  unit: string;
  period: string;
  quantity: number;
  unitPrice: number;
  totalAmount: number;
  status: string;
  fulfillmentMode: string;
  proxyCredentials: string[];
  note: string;
  createdAt: string;
}

export interface WalletTransaction {
  id: string;
  txCode: string;
  type: string;
  amount: number;
  balanceBefore: number;
  balanceAfter: number;
  status: string;
  description: string;
  refId: string;
  createdAt: string;
}

export interface DepositIntent {
  source?: string;
  code?: string;
  status?: string;
  amount: number;
  bankCode: string;
  bankName: string;
  accountNo: string;
  accountName: string;
  transferMemo: string;
  qrUrl: string;
  sandboxEnabled: boolean;
}

export interface RotateResult {
  status: string;
  message: string;
  proxy: string;
  location: string;
  provider: string;
  lastRotate: string;
  timeRemaining: number;
}

export interface IndexerUserInfo {
  email: string;
  token: string;
  credit: number;
}

export interface IndexerStatus {
  connected: boolean;
  configuredInEnv: boolean;
  defaultEmail: string;
  email: string;
  userInfo: IndexerUserInfo | null;
  error?: string;
}

export interface IndexerCampaign {
  id: number;
  name: string;
  nlinks: number;
  progress: number;
  date_added: string;
  submitted: boolean;
}

export interface IndexerCampaignLink {
  url: string;
  status: string;
}

export interface IndexerCampaignDetail extends IndexerCampaign {
  links: IndexerCampaignLink[];
}

export interface InstantIndexerBalance {
  configured: boolean;
  credits: number;
  keyName: string;
}

export interface InstantIndexerSubmitResult {
  status: string;
  message: string;
  project: string;
  type: string;
  urls_submitted: number;
  credit_per_url: number;
  credits_used: number;
  credits_remaining: number;
}

export interface InstantIndexerLog {
  id: string;
  project: string;
  mode: string;
  urlsSubmitted: number;
  creditPerUrl: number;
  creditsUsed: number;
  creditsRemaining: number;
  urls: string[];
  createdAt: string;
}

export interface IndexNowSite {
  id: string;
  host: string;
  apiKey: string;
  keyLocation: string;
  verified: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface IndexNowVerifyResult {
  verified: boolean;
  statusCode: number;
  detail: string;
  keyLocation: string;
}

export interface IndexNowSubmitResult {
  endpoint: string;
  host: string;
  urlCount: number;
  httpStatus: number;
  message: string;
}

export interface IndexNowLog {
  id: string;
  host: string;
  endpoint: string;
  urlCount: number;
  httpStatus: number;
  message: string;
  urls: string[];
  createdAt: string;
}

export interface UrlCheckResult {
  url: string;
  finalUrl: string;
  httpStatus: number;
  indexable: boolean;
  noIndex: boolean;
  canonicalMismatch: boolean;
  redirectedToRoot: boolean;
  reason: string;
  durationMs: number;
}

export interface PrecheckResponse {
  total: number;
  indexableCount: number;
  blockedCount: number;
  results: UrlCheckResult[];
  cleanLinksText: string;
}

export interface ParseSitemapResponse {
  totalFound: number;
  urls: Array<{ loc: string; lastmod?: string }>;
  linksText: string;
}

export interface GenerateHubResponse {
  filename: string;
  contentType: string;
  content: string;
  urlCount: number;
}

export interface GoogleServiceAccount {
  id: string;
  label: string;
  clientEmail: string;
  projectId: string;
  dailyLimit: number;
  usedToday: number;
  remaining: number;
  createdAt: string;
}

export interface GoogleAccountsResponse {
  accounts: GoogleServiceAccount[];
  totalDailyLimit: number;
  totalUsedToday: number;
  totalRemaining: number;
}

export interface GooglePublishResponse {
  submitted: number;
  succeeded: number;
  failed: number;
  quotaExhausted: boolean;
  results: Array<{
    url: string;
    accountEmail: string;
    httpStatus: number;
    success: boolean;
    message: string;
  }>;
}

export interface GoogleIndexingLog {
  id: string;
  accountEmail: string;
  url: string;
  actionType: string;
  httpStatus: number;
  message: string;
  createdAt: string;
}

export interface QueueJob {
  id: string;
  provider: string;
  targetUrl: string;
  status: string;
  attempts: number;
  lastHttpStatus: number;
  lastMessage: string;
  nextRunAt: string;
  createdAt: string;
  updatedAt: string;
}

export interface QueueJobsResponse {
  counts: {
    pending: number;
    quotaWait: number;
    done: number;
    failed: number;
  };
  jobs: QueueJob[];
}

export class ApiError extends Error {
  status: number;
  data?: Record<string, unknown>;

  constructor(message: string, status: number, data?: Record<string, unknown>) {
    super(message);
    this.status = status;
    this.data = data;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  });

  const data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
  if (!res.ok) {
    const msg = typeof data.error === 'string' ? data.error : `Lỗi HTTP ${res.status}`;
    throw new ApiError(msg, res.status, data);
  }
  return data as T;
}

export const api = {
  register(payload: { fullName: string; email: string; phone: string; password: string }) {
    return request<AuthResponse>('/api/auth/register', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  login(payload: { email: string; password: string }) {
    return request<AuthResponse>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  logout() {
    return request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' });
  },
  me() {
    return request<AuthResponse>('/api/auth/me');
  },
  getHomeProxyAccount(refresh = false) {
    const params = new URLSearchParams();
    if (refresh) params.set('refresh', '1');
    const qs = params.toString();
    return request<{ account: HomeProxyAccount }>(`/api/homeproxy/account${qs ? `?${qs}` : ''}`);
  },
  getProducts(type = 'all', refresh = false) {
    const params = new URLSearchParams({ type });
    if (refresh) params.set('refresh', '1');
    return request<ProductsResponse>(`/api/products?${params.toString()}`);
  },
  createOrder(payload: { productId: string; quantity: number; note: string }) {
    return request<{ order: Order; balance: number }>('/api/orders', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  getOrders() {
    return request<{ orders: Order[] }>('/api/orders');
  },
  getWalletTransactions() {
    return request<{ transactions: WalletTransaction[] }>('/api/wallet/transactions');
  },
  createDepositIntent(amount: number) {
    return request<DepositIntent>('/api/wallet/deposit-intent', {
      method: 'POST',
      body: JSON.stringify({ amount }),
    });
  },
  sandboxTopup(amount: number) {
    return request<{ balance: number; transaction: WalletTransaction }>('/api/wallet/sandbox-topup', {
      method: 'POST',
      body: JSON.stringify({ amount }),
    });
  },
  rotateKey(key: string, checkOnly: boolean) {
    const params = new URLSearchParams({
      key,
      checkOnly: checkOnly ? 'true' : 'false',
    });
    return request<RotateResult>(`/api/proxy/rotate?${params.toString()}`);
  },
  getIndexerStatus() {
    return request<IndexerStatus>('/api/indexer/status');
  },
  connectIndexer(email: string, password: string) {
    return request<{ connected: boolean; userInfo: IndexerUserInfo }>('/api/indexer/connect', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    });
  },
  disconnectIndexer() {
    return request<{ connected: boolean }>('/api/indexer/disconnect', {
      method: 'POST',
    });
  },
  getIndexerCampaigns() {
    return request<{ userInfo: IndexerUserInfo; campaigns: IndexerCampaign[] }>('/api/indexer/campaigns');
  },
  getIndexerCampaignDetail(id: number) {
    return request<{ campaign: IndexerCampaignDetail }>(`/api/indexer/campaigns/${id}`);
  },
  createIndexerCampaign(payload: { name: string; nDays: number; linksText: string }) {
    return request<{ ok: boolean; linkCount: number; userInfo?: IndexerUserInfo }>('/api/indexer/campaigns', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  deleteIndexerCampaign(id: number) {
    return request<{ ok: boolean }>(`/api/indexer/campaigns/${id}`, {
      method: 'DELETE',
    });
  },
  getInstantIndexerBalance() {
    return request<InstantIndexerBalance>('/api/instant-indexer/balance');
  },
  getInstantIndexerHistory() {
    return request<{ logs: InstantIndexerLog[] }>('/api/instant-indexer/history');
  },
  submitInstantIndexer(payload: { project: string; linksText: string; instant: boolean }) {
    return request<{ result: InstantIndexerSubmitResult; log: InstantIndexerLog }>(
      '/api/instant-indexer/submit',
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
    );
  },
  getIndexNowSites() {
    return request<{ sites: IndexNowSite[] }>('/api/indexnow/sites');
  },
  saveIndexNowSite(payload: { host: string; apiKey: string; keyLocation: string }) {
    return request<{ site: IndexNowSite }>('/api/indexnow/sites', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  deleteIndexNowSite(id: string) {
    return request<{ ok: boolean }>(`/api/indexnow/sites/${id}`, {
      method: 'DELETE',
    });
  },
  verifyIndexNowKey(payload: { siteId?: string; host: string; apiKey: string; keyLocation: string }) {
    return request<IndexNowVerifyResult>('/api/indexnow/verify-key', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  submitIndexNow(payload: {
    host: string;
    apiKey: string;
    keyLocation: string;
    engine: string;
    linksText: string;
  }) {
    return request<{ result: IndexNowSubmitResult; skippedCount: number; log: IndexNowLog }>(
      '/api/indexnow/submit',
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
    );
  },
  getIndexNowHistory() {
    return request<{ logs: IndexNowLog[] }>('/api/indexnow/history');
  },
  precheckUrls(linksText: string) {
    return request<PrecheckResponse>('/api/tools/precheck', {
      method: 'POST',
      body: JSON.stringify({ linksText }),
    });
  },
  parseSitemap(payload: { sitemapUrl: string; maxUrls?: number; recentDays?: number }) {
    return request<ParseSitemapResponse>('/api/tools/parse-sitemap', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  generateHub(payload: { format: 'html' | 'rss' | 'sitemap'; title: string; hubUrl: string; linksText: string }) {
    return request<GenerateHubResponse>('/api/tools/generate-hub', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  getGoogleAccounts() {
    return request<GoogleAccountsResponse>('/api/google-index/accounts');
  },
  addGoogleAccount(payload: { label: string; serviceAccountJson: string; dailyLimit: number }) {
    return request<{ account: GoogleServiceAccount }>('/api/google-index/accounts', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  deleteGoogleAccount(id: string) {
    return request<{ ok: boolean }>(`/api/google-index/accounts/${id}`, {
      method: 'DELETE',
    });
  },
  publishGoogleUrls(payload: { linksText: string; actionType: 'URL_UPDATED' | 'URL_DELETED' }) {
    return request<GooglePublishResponse>('/api/google-index/publish', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  getGoogleLogs() {
    return request<{ logs: GoogleIndexingLog[] }>('/api/google-index/logs');
  },
  enqueueJobs(payload: { provider: 'google' | 'instantindexer' | 'indexnow'; linksText: string; options?: Record<string, unknown> }) {
    return request<{ queuedCount: number }>('/api/queue/enqueue', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
  getQueueJobs() {
    return request<QueueJobsResponse>('/api/queue/jobs');
  },
  retryFailedJobs() {
    return request<{ retriedCount: number }>('/api/queue/retry-failed', {
      method: 'POST',
    });
  },
  clearCompletedJobs() {
    return request<{ deletedCount: number }>('/api/queue/jobs/completed', {
      method: 'DELETE',
    });
  },
};
