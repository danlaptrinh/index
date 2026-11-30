import { useEffect, useId, useRef, useState } from 'react';
import { AlertCircle, CheckCircle2, Copy, QrCode, Sparkles, X } from 'lucide-react';
import { api, ApiError, type DepositIntent } from '../lib/api';
import { useAuth } from '../context/AuthContext';
import { formatVND } from '../lib/format';

interface DepositDialogProps {
  open: boolean;
  onClose: () => void;
  onTopupSuccess?: () => void;
}

const PRESET_AMOUNTS = [50000, 100000, 200000, 500000];

export function DepositDialog({ open, onClose, onTopupSuccess }: DepositDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const { updateBalance } = useAuth();

  const [amount, setAmount] = useState(100000);
  const [intent, setIntent] = useState<DepositIntent | null>(null);
  const [loadingIntent, setLoadingIntent] = useState(false);
  const [toppingUp, setToppingUp] = useState(false);
  const [copiedMemo, setCopiedMemo] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open) {
      setMessage('');
      setError('');
      if (!dialog.open) {
        dialog.showModal();
      }
      void loadIntent(amount);
    } else if (dialog.open) {
      dialog.close();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    const handleClose = () => {
      dialog.returnValue = '';
      onClose();
    };
    dialog.addEventListener('close', handleClose);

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
        if (pressedOutside && outside(e)) {
          dialog.close();
        }
      };
      dialog.addEventListener('pointerdown', onDown);
      dialog.addEventListener('pointerup', onUp);
      cleanupFallback = () => {
        dialog.removeEventListener('pointerdown', onDown);
        dialog.removeEventListener('pointerup', onUp);
      };
    }

    return () => {
      dialog.removeEventListener('close', handleClose);
      cleanupFallback?.();
    };
  }, [onClose]);

  const loadIntent = async (targetAmount: number) => {
    setLoadingIntent(true);
    setError('');
    try {
      const data = await api.createDepositIntent(targetAmount);
      setIntent(data);
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không tạo được thông tin chuyển khoản');
    } finally {
      setLoadingIntent(false);
    }
  };

  const handleSandboxTopup = async () => {
    setToppingUp(true);
    setError('');
    setMessage('');
    try {
      const res = await api.sandboxTopup(amount);
      updateBalance(res.balance);
      setMessage(`Đã nạp thành công ${formatVND(amount)} vào ví!`);
      onTopupSuccess?.();
    } catch (err) {
      if (err instanceof ApiError) setError(err.message);
      else setError('Không thể nạp thử Sandbox');
    } finally {
      setToppingUp(false);
    }
  };

  const copyMemo = async () => {
    if (!intent?.transferMemo) return;
    await navigator.clipboard.writeText(intent.transferMemo);
    setCopiedMemo(true);
    setTimeout(() => setCopiedMemo(false), 1800);
  };

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={titleId}
      {...({ closedby: 'any' } as Record<string, string>)}
      className="m-auto w-[min(94vw,520px)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-900 shadow-2xl"
    >
      <div className="flex items-center justify-between border-b border-slate-100 px-6 py-4">
        <div className="flex items-center gap-2">
          <QrCode className="h-5 w-5 text-emerald-600" />
          <h1 id={titleId} className="text-lg font-bold text-slate-900">
            Nạp tiền vào ví đại lý
          </h1>
        </div>
        <button
          type="button"
          onClick={() => dialogRef.current?.close('cancel')}
          className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"
          aria-label="Đóng hộp thoại nạp tiền"
        >
          <X className="h-5 w-5" />
        </button>
      </div>

      <div className="space-y-4 px-6 py-5">
        <div>
          <label htmlFor="deposit-amount" className="block text-sm font-medium text-slate-700">
            Chọn hoặc nhập số tiền cần nạp (VND)
          </label>
          <div className="mt-2 grid grid-cols-4 gap-2">
            {PRESET_AMOUNTS.map((preset) => (
              <button
                key={preset}
                type="button"
                onClick={() => {
                  setAmount(preset);
                  void loadIntent(preset);
                }}
                className={`rounded-lg border px-2 py-1.5 text-xs font-semibold tabular-nums transition ${
                  amount === preset
                    ? 'border-emerald-600 bg-emerald-50 text-emerald-700'
                    : 'border-slate-200 text-slate-700 hover:bg-slate-50'
                }`}
              >
                {formatVND(preset)}
              </button>
            ))}
          </div>
          <div className="mt-2.5 flex gap-2">
            <input
              id="deposit-amount"
              type="number"
              min={10000}
              step={10000}
              value={amount}
              autoFocus
              onChange={(e) => setAmount(Number(e.target.value) || 10000)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold tabular-nums focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 focus:outline-none"
            />
            <button
              type="button"
              onClick={() => void loadIntent(amount)}
              disabled={loadingIntent}
              className="shrink-0 rounded-lg border border-slate-300 px-3.5 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Tạo QR
            </button>
          </div>
        </div>

        {intent && (
          <div className="grid items-center gap-4 rounded-xl border border-slate-200 bg-slate-50 p-4 sm:grid-cols-[150px_1fr]">
            <div className="mx-auto overflow-hidden rounded-lg border border-slate-200 bg-white p-1.5">
              <img
                src={intent.qrUrl}
                alt="Mã QR chuyển khoản VietQR"
                className="h-36 w-36 object-contain"
              />
            </div>
            <div className="space-y-1.5 text-sm">
              {intent.source === 'homeproxy' && intent.code && (
                <div className="flex flex-wrap items-center gap-2 pb-1">
                  <span className="rounded bg-indigo-50 px-2 py-0.5 font-mono text-xs font-bold text-indigo-700">
                    {intent.code}
                  </span>
                  {intent.status && (
                    <span className="rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-semibold text-amber-800">
                      {intent.status}
                    </span>
                  )}
                </div>
              )}
              <div>
                <span className="text-slate-500">Ngân hàng:</span>{' '}
                <strong className="text-slate-900">{intent.bankName}</strong>
              </div>
              <div>
                <span className="text-slate-500">Số tài khoản:</span>{' '}
                <strong className="font-mono text-slate-900">{intent.accountNo}</strong>
              </div>
              <div>
                <span className="text-slate-500">Chủ tài khoản:</span>{' '}
                <strong className="text-slate-900">{intent.accountName}</strong>
              </div>
              <div>
                <span className="text-slate-500">Số tiền:</span>{' '}
                <strong className="text-emerald-700 tabular-nums">{formatVND(intent.amount)}</strong>
              </div>
              <div className="flex items-center gap-2 pt-1">
                <span className="text-slate-500">Nội dung:</span>
                <code className="rounded bg-slate-200 px-2 py-0.5 font-mono text-xs font-bold text-slate-900">
                  {intent.transferMemo}
                </code>
                <button
                  type="button"
                  onClick={copyMemo}
                  className="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-xs font-medium text-slate-700 hover:bg-slate-100"
                >
                  <Copy className="h-3 w-3" />
                  {copiedMemo ? 'Đã chép' : 'Chép'}
                </button>
              </div>
            </div>
          </div>
        )}

        {intent?.sandboxEnabled && (
          <div className="rounded-xl border border-emerald-200 bg-emerald-50 p-3.5">
            <div className="flex items-center justify-between gap-3">
              <div className="text-xs text-emerald-900">
                <div className="flex items-center gap-1.5 font-semibold">
                  <Sparkles className="h-4 w-4 text-emerald-600" />
                  Chế độ Dev Sandbox đang bật
                </div>
                <p className="mt-0.5 text-emerald-800">
                  Bấm nút bên cạnh để cộng nhanh {formatVND(amount)} vào ví để test luồng mua proxy.
                </p>
              </div>
              <button
                type="button"
                onClick={handleSandboxTopup}
                disabled={toppingUp}
                className="shrink-0 rounded-lg bg-emerald-600 px-3.5 py-2 text-xs font-semibold text-white shadow-sm hover:bg-emerald-700 disabled:opacity-50"
              >
                {toppingUp ? 'Đang cộng...' : 'Nạp thử ngay'}
              </button>
            </div>
          </div>
        )}

        {message && (
          <div className="flex items-center gap-2 rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-sm text-emerald-800">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            <span>{message}</span>
          </div>
        )}

        {error && (
          <div
            role="alert"
            className="flex items-center gap-2 rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-700"
          >
            <AlertCircle className="h-4 w-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}
      </div>
    </dialog>
  );
}
