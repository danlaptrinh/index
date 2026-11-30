import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { AlertCircle, CheckCircle2, ShieldCheck, X } from 'lucide-react';
import { api, ApiError, type Order, type Product } from '../lib/api';
import { useAuth } from '../context/AuthContext';
import { formatDuration, formatVND } from '../lib/format';

interface PurchaseDialogProps {
  product: Product | null;
  orderMode: string;
  onClose: () => void;
  onOpenDeposit: () => void;
  onSuccess: (order: Order) => void;
}

export function PurchaseDialog({
  product,
  orderMode,
  onClose,
  onOpenDeposit,
  onSuccess,
}: PurchaseDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const { user, balanceSource, updateBalance } = useAuth();

  const [quantity, setQuantity] = useState(1);
  const [note, setNote] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    if (product) {
      setQuantity(1);
      setNote('');
      setError('');
      if (!dialog.open) {
        dialog.showModal();
      }
    } else if (dialog.open) {
      dialog.close();
    }
  }, [product]);

  // Handle close event, reset returnValue, and Safari light-dismiss fallback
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

  const totalAmount = product ? product.price * quantity : 0;
  const insufficient = Boolean(user && totalAmount > user.balance);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!product || !user) return;
    setError('');
    setSubmitting(true);
    try {
      const res = await api.createOrder({
        productId: product.id,
        quantity,
        note,
      });
      updateBalance(res.balance);
      dialogRef.current?.close('purchased');
      onSuccess(res.order);
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Không thể xử lý đơn hàng. Vui lòng thử lại.');
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={titleId}
      {...({ closedby: 'any' } as Record<string, string>)}
      className="m-auto w-[min(94vw,540px)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-900 shadow-2xl"
    >
      {product && (
        <div className="flex flex-col">
          <div className="flex items-start justify-between gap-4 border-b border-slate-100 px-6 py-4">
            <div>
              <span
                className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                  product.categoryType === 2
                    ? 'bg-indigo-50 text-indigo-700'
                    : 'bg-sky-50 text-sky-700'
                }`}
              >
                {product.typeLabel} • {product.provider || 'VN'}
              </span>
              <h1 id={titleId} className="mt-1.5 text-lg font-bold text-slate-900">
                {product.name}
              </h1>
            </div>
            <button
              type="button"
              onClick={() => dialogRef.current?.close('cancel')}
              className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"
              aria-label="Đóng hộp thoại mua proxy"
            >
              <X className="h-5 w-5" />
            </button>
          </div>

          <form onSubmit={handleSubmit} className="space-y-4 px-6 py-5">
            <div className="grid grid-cols-2 gap-3 rounded-xl border border-slate-200 bg-slate-50 p-3.5 text-sm">
              <div>
                <div className="text-xs text-slate-500">Danh mục</div>
                <div className="font-semibold text-slate-800">{product.categoryName || product.typeLabel}</div>
              </div>
              <div>
                <div className="text-xs text-slate-500">Thời hạn gói</div>
                <div className="font-semibold text-slate-800">
                  {formatDuration(product.period, product.unit)}
                </div>
              </div>
              <div>
                <div className="text-xs text-slate-500">Nhà mạng / Khu vực</div>
                <div className="font-semibold text-slate-800">{product.provider || 'HomeProxy'}</div>
              </div>
              <div>
                <div className="text-xs text-slate-500">Đơn giá</div>
                <div className="font-bold text-emerald-700 tabular-nums">{formatVND(product.price)}</div>
              </div>
            </div>

            <p className="text-sm leading-relaxed text-slate-600">{product.description}</p>

            {orderMode === 'sandbox' && (
              <div className="flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-800">
                <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
                <span>
                  Hệ thống đang chạy ở chế độ <strong>Sandbox</strong> (chờ gắn API <code>POST Tạo đơn</code>{' '}
                  của HomeProxy). Giao dịch sẽ trừ ví và lưu đơn vào PostgreSQL để đối soát.
                </span>
              </div>
            )}

            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label htmlFor="buy-quantity" className="block text-sm font-medium text-slate-700">
                  Số lượng (1 – 50)
                </label>
                <input
                  id="buy-quantity"
                  type="number"
                  min={1}
                  max={50}
                  value={quantity}
                  autoFocus
                  onChange={(e) => {
                    const val = Number.parseInt(e.target.value, 10);
                    setQuantity(Number.isNaN(val) ? 1 : Math.max(1, Math.min(50, val)));
                  }}
                  className="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold tabular-nums focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 focus:outline-none"
                />
              </div>

              <div>
                <label htmlFor="buy-note" className="block text-sm font-medium text-slate-700">
                  Ghi chú đơn (tuỳ chọn)
                </label>
                <input
                  id="buy-note"
                  type="text"
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  placeholder="VD: Dùng cho tool SEO..."
                  className="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 focus:outline-none"
                />
              </div>
            </div>

            <div className="flex items-center justify-between rounded-xl bg-slate-900 px-4 py-3 text-white">
              <span className="text-sm text-slate-300">Tổng thanh toán</span>
              <span className="text-xl font-bold text-emerald-400 tabular-nums">
                {formatVND(totalAmount)}
              </span>
            </div>

            {user ? (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 px-3.5 py-2.5 text-sm">
                <span className="text-slate-600">
                  {balanceSource === 'homeproxy' ? 'Số dư HomeProxy hiện tại:' : 'Số dư ví hiện tại:'}{' '}
                  <strong className="text-slate-900 tabular-nums">{formatVND(user.balance)}</strong>
                </span>
                {insufficient ? (
                  <button
                    type="button"
                    onClick={() => {
                      dialogRef.current?.close('topup');
                      onOpenDeposit();
                    }}
                    className="font-semibold text-emerald-700 underline hover:text-emerald-800"
                  >
                    Thiếu {formatVND(totalAmount - user.balance)} — Nạp tiền ngay
                  </button>
                ) : (
                  <span className="inline-flex items-center gap-1 text-xs font-medium text-emerald-700">
                    <CheckCircle2 className="h-4 w-4" /> Đủ số dư
                  </span>
                )}
              </div>
            ) : (
              <div className="rounded-xl border border-sky-200 bg-sky-50 px-4 py-3 text-sm text-sky-900">
                Vui lòng{' '}
                <Link
                  to="/login"
                  onClick={() => dialogRef.current?.close('login')}
                  className="font-semibold underline"
                >
                  Đăng nhập
                </Link>{' '}
                hoặc{' '}
                <Link
                  to="/register"
                  onClick={() => dialogRef.current?.close('register')}
                  className="font-semibold underline"
                >
                  Đăng ký tài khoản
                </Link>{' '}
                để thanh toán và nhận proxy.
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

            <div className="flex items-center justify-end gap-2.5 border-t border-slate-100 pt-3">
              <button
                type="button"
                onClick={() => dialogRef.current?.close('cancel')}
                className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 transition hover:bg-slate-50"
              >
                Hủy
              </button>
              {user && (
                <button
                  type="submit"
                  disabled={submitting || insufficient}
                  className="rounded-lg bg-emerald-600 px-5 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-emerald-700 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {submitting ? 'Đang xử lý...' : 'Xác nhận mua'}
                </button>
              )}
            </div>
          </form>
        </div>
      )}
    </dialog>
  );
}
