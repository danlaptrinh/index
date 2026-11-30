import type { CSSProperties } from 'react';
import type { Order } from '../lib/api';
import { formatDateTime, formatDuration, formatVND } from '../lib/format';

interface OrdersTableProps {
  orders: Order[];
}

const tableLabels: CSSProperties = {
  '--label-2': '"Gói Proxy"',
  '--label-3': '"Nhà mạng"',
  '--label-4': '"SL"',
  '--label-5': '"Tổng tiền"',
  '--label-6': '"Trạng thái"',
  '--label-7': '"Thời gian"',
} as CSSProperties;

function statusBadge(status: string) {
  switch (status) {
    case 'completed':
      return (
        <span className="inline-flex rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-700">
          Hoàn tất
        </span>
      );
    case 'pending_upstream':
      return (
        <span className="inline-flex rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-semibold text-amber-700">
          Chờ cấp (Sandbox)
        </span>
      );
    default:
      return (
        <span className="inline-flex rounded-full bg-slate-100 px-2.5 py-0.5 text-xs font-semibold text-slate-700">
          {status}
        </span>
      );
  }
}

export function OrdersTable({ orders }: OrdersTableProps) {
  return (
    <div tabIndex={0} role="region" aria-labelledby="orders-table-caption" className="table-wrapper">
      <table className="responsive-table orders-spec-table" style={tableLabels}>
        <caption id="orders-table-caption">Danh sách đơn hàng mua Proxy của tài khoản</caption>
        <thead>
          <tr>
            <th scope="col">Mã đơn</th>
            <th scope="col">Gói Proxy</th>
            <th scope="col">Nhà mạng</th>
            <th scope="col">SL</th>
            <th scope="col">Tổng tiền</th>
            <th scope="col">Trạng thái</th>
            <th scope="col">Thời gian</th>
          </tr>
        </thead>
        <tbody>
          {orders.map((o) => (
            <tr key={o.id}>
              <th scope="row" className="font-mono text-xs">
                {o.orderCode}
              </th>
              <td>
                <div className="font-medium text-slate-900">{o.productName}</div>
                <div className="text-xs text-slate-500">
                  {o.categoryType === 2 ? 'Proxy Xoay' : 'Proxy Tĩnh'} •{' '}
                  {formatDuration(o.period, o.unit)}
                </div>
                {o.note && <div className="mt-1 text-xs text-slate-500">{o.note}</div>}
              </td>
              <td>{o.provider || 'VN'}</td>
              <td className="tabular-nums font-semibold">{o.quantity}</td>
              <td className="tabular-nums font-bold text-slate-900">{formatVND(o.totalAmount)}</td>
              <td>{statusBadge(o.status)}</td>
              <td className="whitespace-nowrap text-xs text-slate-500">
                {formatDateTime(o.createdAt)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
