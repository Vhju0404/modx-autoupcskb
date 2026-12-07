# Hướng Dẫn Sử Dụng — MOD X · H TEAM Auto Up CSKB v2.5.1

## 1. Chuẩn bị & Khởi động
- Giải nén toàn bộ thư mục vào ổ đĩa không dấu (VD `D:\ModX_AutoUpCSKB`).
- Chạy file `ModX_HTeam_AutoUpCSKB.exe` → trình duyệt/cửa sổ QLTK mở tại `http://127.0.0.1:20299`.

## 2. Thiết lập 3 vai trò
- **⚔️ Acc Up (`farmer`)**: Chạy 24/7 ở map Tương Lai (`92..103`), tự dùng combo 27 skill theo hành tinh, bật Máy Dò (379), nhặt CSKB (380), né Boss toàn dàn và gửi yêu cầu giao dịch khi đạt mốc.
- **📦 Acc Chứa (`storage`)**: Tự ngủ đông, chỉ bật dậy khi Acc Up đủ mốc CSKB → ra Đảo Kame / Siêu Thị nhận hàng → về nhà cất rương → ngủ đông tiếp.
- **🔋 Acc Bơm (`supplier`)**: Tự ngủ đông, chỉ bật dậy khi Acc Up sắp hết Máy Dò → rút rương (nếu cần) → ra điểm hẹn bơm đúng định mức → ngủ đông tiếp.

## 3. Chọn chế độ Hiện tab / Ẩn tab & Lệnh trong game
Khi bấm **▶ Chạy** (1 acc, chọn loạt, hoặc **▶ Chạy Tất Cả Acc Up**), hộp thoại sẽ cho chọn:
1. **👁 Chạy hiện tab**: Mở cửa sổ `.NET 10` Win32 với HUD Obsidian Glass tự co giãn theo kích thước cửa sổ (hỗ trợ mini `300×195` tới `120×90`). Chat Thế Giới mặc định được ẩn cho gọn — gõ `/chat` hoặc `/ctg` trong game để bật/tắt lại.
2. **👻 Chạy ẩn tab (Siêu nhẹ)**: Chạy qua Rust IOCP `~1 MB RAM/acc`, 0% GPU — tối ưu cho VPS/treo nhiều acc.

## 4. Lưu ý Proxy, Captcha & VPS
- Gắn API Key giải Captcha tại tab **Cài Đặt CSKB** (hệ thống tự lưu và giải lại Captcha đang chờ ngay sau khi lưu Key).
- Gán Proxy tĩnh (`HTTP` hoặc `SOCKS5`) tại tab **Proxy** để hạn chế giới hạn IP máy chủ.
- Dữ liệu tài khoản lưu mã hóa cục bộ trong thư mục `data/` trên máy bạn. Khi cập nhật bản mới, chỉ cần chép đè `.exe` và thư mục `game/` (giữ nguyên `data/`).
