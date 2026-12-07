# Lịch Sử Phiên Bản — MOD X · H TEAM Auto Up CSKB

## v2.5.1 (2026-12-07)

### Giao diện In-Game HUD mới & Ẩn Chat Thế Giới
- **HUD Obsidian Glass Responsive (`ModHudRenderer`)**: Thiết kế lại toàn bộ khung thông số in-game sắc nét, tương phản cao (không bóng chữ nhòe), tự động thay đổi bố cục theo kích thước cửa sổ (`Micro <235px`, `Compact 235..449px`, `Wide >=450px`, và bảng `Blackout` căn giữa).
- **Ẩn mặc định Chat Thế Giới**: Tắt kênh chat thế giới (`GameScr.info2` & nút `R`) giúp màn hình sạch gọn và giải phóng góc trên bên phải cho HUD; gõ `/chat` hoặc `/ctg` trong game để bật/tắt lại bất cứ lúc nào.
- **Tối ưu nền `MapOnly` (`EcoRender`)**: Chỉnh bảng màu nền tối dịu mắt, viền địa hình và cổng dịch chuyển dễ quan sát khi treo nhiều tab nhỏ.

### Chiến đấu, Radar Boss & Quản lý đa tab
- **Combo 27 Skill đủ 3 Hành Tinh (Trái Đất · Namek · Xayda)**: Chọn thứ tự bộ chiêu trực tiếp trên QLTK, đồng bộ 2 engine `.NET 10` (Hiện tab) và `Rust IOCP` (Ẩn tab), canh nhịp GCD TeaMobi (`320ms`/`360ms`) + chống spam `selectSkill` (`750ms`).
- **Radar Boss toàn dàn (`CskbBossRadar` + QLTK)**: Đồng bộ khu có Boss giữa các Acc Up cùng server để tự tách khu vắng hiệu quả.
- **Cửa sổ siêu gọn & Auto Xếp Cửa Sổ**: Hỗ trợ thu nhỏ cửa sổ xuống tới `120×90` (preset gọn `300×195`) và tự xếp lưới đều trên màn hình.

### Captcha & Bản vá ổn định 24/7
- **Tự lưu & giải lại Captcha (`Pending Captcha Auto-Retry`)**: Giữ ảnh Captcha đang chờ và tự động gửi giải lại ngay khi lưu API Key mới hoặc quá `8s` timeout trên cả Go QLTK, C# và Rust.
- **Ổn định thực chiến**: Sửa khôi phục đồ họa `EcoRender` (`MapOnly`/`Blackout -> Full`) & lệnh `toggle_black_screen`, sửa race `_noMobSince` khi đổi khu, giới hạn chu kỳ tab ẩn `24ms`, timeout/cooldown `45s` mua TĐLT Santa & đồng bộ gói `buy_item` 3-byte trên Rust.

---

## v2.5.0 (2026-12-06)

### Phát hành Clean-Room Hybrid Multi-Session
- **Kiến trúc lai 100% Clean-Room**: Go QLTK + `.NET 10` Win32 (`game\NroClient250.exe`) + Rust Win32 IOCP Multi-Session (`game\nro-swarm.exe`, `~1 MB RAM/acc`, `0% GPU`).
- **Chọn nhanh 2 chế độ khi bấm Chạy**: `[1] 👁 Chạy hiện tab` hoặc `[2] 👻 Chạy ẩn tab (Siêu nhẹ)`.
- **Điều phối TradeHub 3 vai trò khép kín**: `Acc Up` Tương Lai (`92..103`), `Acc Chứa` & `Acc Bơm` tự ngủ đông chỉ dậy khi có đơn giao CSKB (`380`) hoặc bơm Máy Dò (`379`), khóa đối tác 1-1 theo `PartnerCharID` và xác minh vật phẩm trước khi xác nhận.
- **Bảo mật & 24/7**: Truyền thông số qua `--stdin-launch`, mã hóa mật khẩu cục bộ `AES-256-GCM`, tự tách khu vắng, tự mua TĐLT Santa, Auto Captcha & Telegram.

### Bản vá ổn định v2.5.0 (Clean-Room Sync)
- **Fix treo giao dịch ở bản Hiện tab (`.NET 10`)**: Xử lý lời mời giao dịch (`action == 0`) đúng `PartnerCharID` và đóng hộp thoại trước khi chấp nhận.
- **Di chuyển & Xmap đồng bộ 2 engine (C# + Rust)**: `TilePathfinder` BFS vuông góc vượt vách đá, bước nhảy an toàn `<= 96px`, hỗ trợ Capsule kỳ bí (`194`/`193`) khóa an toàn không tụt map Cold, giữ vật lý tránh giật trọng lực & chờ tàu vũ trụ (`TransportScr` / `-105`).
- **Đánh quái & né Boss Tương Lai**: Tự chọn chiêu đã hồi, không kéo quái bay xuống đất, watchdog blacklist quái lỗi `8s`, tự chuyển khu vắng khi phát hiện Boss (`charID < 0 && cTypePk == 5`) và sửa tách khu lần đầu ở bản Ẩn tab.
- **An toàn hành trang & QLTK**: Kiểm tra ô trống hành trang + khớp menu cửa hàng trước khi mua TĐLT Santa; xử lý khóa tạm/bảo trì không loop reconnect; chống race callback swarm khi chuyển chế độ Hiện/Ẩn tab.
