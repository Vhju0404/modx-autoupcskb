# MOD X · H TEAM — Auto Up CSKB v2.5.0 (Hybrid Multi-Session)

Hệ thống treo **Auto Up Capsule Kì Bí (CSKB 380)** tại hành tinh Tương Lai **24/7**, điều phối 3 vai trò (**Acc Up · Acc Chứa · Acc Bơm**) với kiến trúc lai **v2.5.0 Clean-Room**:

- **Chạy hiện tab**: Client `.NET 10` Win32 (`game\NroClient250.exe`) tự viết sạch — không phụ thuộc runtime cũ, truyền thông số an toàn qua `--stdin-launch`.
- **Chạy ẩn tab (Siêu nhẹ)**: Engine Rust Win32 IOCP (`game\nro-swarm.exe`) — **~1 MB RAM/acc · 0% GPU**, treo đồng thời nhiều acc trên VPS yếu 24/7.
- **Điều phối TradeHub 3 vai**: Acc Chứa & Acc Bơm tự ngủ đông, chỉ đánh thức đúng lúc có đơn giao CSKB (380) hoặc bơm Máy Dò (379), tự chốt khu vắng điểm hẹn (Đảo Kame / Siêu Thị), khóa đối tác 1-1 theo `PartnerCharID` và xác minh vật phẩm trước khi xác nhận.
- **Phân khu thông minh & Mua TĐLT Santa**: Tự tách khu vắng không trùng giữa các Acc Up, tự dùng Máy Dò (379) / TĐLT (521/1523/1524), tự mua TĐLT tại Santa khi bật.
- **Web QLTK hiện đại**: Cổng mặc định Web `:20299` · Socket Hub `:20298`, hỗ trợ chọn trực tiếp 2 chế độ **Hiện tab / Ẩn tab** ngay khi bấm Chạy, tự giải Captcha và cảnh báo Telegram.

## Cấu trúc chạy nhanh
1. Giải nén gói `ModX_HTeam_AutoUpCSKB_v250_Public.zip`.
2. Mở `ModX_HTeam_AutoUpCSKB.exe` (tự bật bảng điều khiển QLTK).
3. Thêm tài khoản 3 vai (`Acc Up`, `Acc Chứa`, `Acc Bơm`) và Proxy riêng (nếu có).
4. Bấm **Chạy Tất Cả Acc Up** → chọn **👁 Chạy hiện tab** hoặc **👻 Chạy ẩn tab (Siêu nhẹ)**.

## Build từ mã nguồn
Chạy `build.bat` (yêu cầu `.NET 10 SDK`, `Rust/Cargo`, `Go 1.24+`).
