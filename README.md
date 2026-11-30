# HomeProxy Reseller Portal

Trang web bán lẻ Proxy cho đại lý HomeProxy với kiến trúc **React (Vite + TypeScript + Tailwind CSS v4) + Go (`chi` + `pgx/v5`) + PostgreSQL**.

## Tính năng đã triển khai

1. **Đăng ký & Đăng nhập (`/register`, `/login`)**:
   - Xác thực bằng `bcrypt` + JWT (`HttpOnly` cookie `proxy_session`).
   - Hỗ trợ đầy đủ autofill trình duyệt, tên tiếng Việt Unicode, hiển thị/ẩn mật khẩu.
2. **Trang thông tin mua Proxy (`/`)**:
   - Đồng bộ trực tiếp danh sách sản phẩm **Proxy Tĩnh** (`categorytype.id = 1`) và **Proxy Xoay** (`categorytype.id = 2`) từ API thật của HomeProxy (`https://app.homeproxy.vn/api/v2/products`).
   - Hỗ trợ cấu hình % lợi nhuận đại lý (`HOMEPROXY_MARKUP_PERCENT`), lọc theo loại/nhà mạng/từ khóa, chuyển đổi giữa dạng Thẻ sản phẩm & Bảng giá chi tiết.
   - Modal xác nhận mua proxy (`<dialog>` gốc trình duyệt): chọn số lượng, kiểm tra số dư ví, tính tổng tiền phía server với khóa dòng PostgreSQL (`SELECT ... FOR UPDATE`).
3. **Đơn hàng & Ví tiền (`/orders`)**:
   - Xem lịch sử đơn hàng đã mua và biến động số dư.
   - Modal nạp tiền tạo mã VietQR tự động (và nút nạp thử Sandbox khi `APP_ENV=development`).
4. **Công cụ Kiểm tra & Xoay IP (`/rotate`)**:
   - Tích hợp trực tiếp endpoint `GET /api/v3/users/rotatev2` (hỗ trợ cả `checkOnly=true` và xoay IP mới + đếm ngược `timeRemaining`).

## Chạy ở máy local

### 1. Database (PostgreSQL)
Có thể dùng PostgreSQL 18 cài sẵn (cổng `5433`) hoặc chạy Docker Compose:
```bash
docker compose up -d
```

### 2. Backend Go
```bash
cd backend
go run ./cmd/server
```
Server mặc định chạy tại `http://localhost:8095` và tự đọc `.env` ở thư mục gốc hoặc thư mục hiện tại.

### 3. Frontend React (Dev hoặc Build tĩnh)
```bash
cd frontend
npm install
npm run dev      # chạy Vite dev server ở http://localhost:5174
npm run build    # build ra frontend/dist để Go serve trực tiếp
```

## Chuyển sang đặt đơn thật (`HOMEPROXY_ORDER_MODE=live`)

Hiện tại API **Lấy DS sản phẩm** và **Key xoay** đang kết nối trực tiếp tới HomeProxy. Khi bạn có tài liệu endpoint **`POST Tạo đơn`** của Proxy Tĩnh và Proxy Xoay:
1. Điền đường dẫn vào `HOMEPROXY_STATIC_ORDER_PATH` và `HOMEPROXY_ROTATE_ORDER_PATH` trong `.env`.
2. Đổi `HOMEPROXY_ORDER_MODE=live`.
3. Cập nhật payload/parser trong `backend/internal/homeproxy/client.go` (`FulfillOrder`) cho khớp chính xác body yêu cầu của HomeProxy.
