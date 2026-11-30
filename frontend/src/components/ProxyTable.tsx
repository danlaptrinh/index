import type { CSSProperties } from 'react';
import { ShoppingCart } from 'lucide-react';
import type { Product } from '../lib/api';
import { formatDuration, formatVND } from '../lib/format';

interface ProxyTableProps {
  products: Product[];
  onSelect: (product: Product) => void;
}

const tableLabels: CSSProperties = {
  '--label-2': '"Loại"',
  '--label-3': '"Nhà mạng"',
  '--label-4': '"Thời hạn"',
  '--label-5': '"Giá bán"',
  '--label-6': '"Thao tác"',
} as CSSProperties;

export function ProxyTable({ products, onSelect }: ProxyTableProps) {
  return (
    <div tabIndex={0} role="region" aria-labelledby="proxy-table-caption" className="table-wrapper">
      <table className="responsive-table proxy-spec-table" style={tableLabels}>
        <caption id="proxy-table-caption">
          Bảng giá chi tiết các gói Proxy Tĩnh và Proxy Xoay từ HomeProxy
        </caption>
        <thead>
          <tr>
            <th scope="col">Tên gói Proxy</th>
            <th scope="col">Loại</th>
            <th scope="col">Nhà mạng</th>
            <th scope="col">Thời hạn</th>
            <th scope="col">Giá bán</th>
            <th scope="col">Thao tác</th>
          </tr>
        </thead>
        <tbody>
          {products.map((p) => (
            <tr key={p.id}>
              <th scope="row">
                <div className="font-semibold text-slate-900">{p.name}</div>
                <div className="mt-0.5 text-xs font-normal text-slate-500">{p.description}</div>
              </th>
              <td>
                <span
                  className={`inline-flex rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                    p.categoryType === 2
                      ? 'bg-indigo-50 text-indigo-700'
                      : 'bg-sky-50 text-sky-700'
                  }`}
                >
                  {p.typeLabel}
                </span>
              </td>
              <td>
                <span className="rounded bg-slate-100 px-2 py-0.5 text-xs font-semibold text-slate-700">
                  {p.provider || 'VN'}
                </span>
              </td>
              <td className="whitespace-nowrap">{formatDuration(p.period, p.unit)}</td>
              <td className="whitespace-nowrap">
                <span className="font-bold text-emerald-700 tabular-nums">{formatVND(p.price)}</span>
                {p.originPrice > p.price && (
                  <span className="ml-1.5 text-xs text-slate-400 line-through tabular-nums">
                    {formatVND(p.originPrice)}
                  </span>
                )}
              </td>
              <td>
                <button
                  type="button"
                  onClick={() => onSelect(p)}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-emerald-700"
                >
                  <ShoppingCart className="h-3.5 w-3.5" />
                  Mua gói
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
