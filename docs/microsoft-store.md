# AnyProxy cho Microsoft Store (Windows x64)

Bản `msstore` chạy gateway HTTP/SOCKS5 tại `127.0.0.1:10800` sau khi bấm **Kết nối** và xác minh giấy phép. Bản này không cần Administrator, không có WinDivert, không sửa Registry proxy và không tự cài bản cập nhật GitHub. Chỉ lưu lượng gửi tới gateway mới theo quy tắc. Không quảng cáo bản này là VPN hay công cụ kiểm soát mọi ứng dụng.

## Cấu hình Partner Center

Bản chính thức mặc định dùng **Cassau, LLC** (`CassauLLC.AnyProxy`), PFN `CassauLLC.AnyProxy_7wepttb8dd394` và [Store ID 9P8QBHLHMTHW](https://apps.microsoft.com/detail/9P8QBHLHMTHW). Không cần khai báo biến GitHub cho AnyProxy. Nếu dùng sản phẩm khác, phải ghi đè đồng thời cả bốn biến trong GitHub Actions Variables hoặc môi trường cục bộ:

| Biến | Trường Partner Center |
|---|---|
| `MSSTORE_NAME` | Package/Identity/Name, không phải Package Family Name |
| `MSSTORE_PUBLISHER` | Package/Identity/Publisher, gồm `CN=` |
| `MSSTORE_PUBLISHER_DISPLAY_NAME` | Package/Properties/PublisherDisplayName, đúng dấu câu |
| `MSSTORE_ID` | Store ID của sản phẩm, 12 ký tự |

Trong **Pricing and availability**, chọn ứng dụng trả tiền một lần và **Time-limited trial → 7 days** nếu áp dụng. Giá và thời hạn do Microsoft quản lý, không mã hóa trong ứng dụng. Kiểm tra hồ sơ thuế và nhận tiền trước khi bán. Dùng nhóm người dùng riêng để thử trước khi công khai.

## Build và kiểm tra gói

- GitHub Actions → **Microsoft Store MSIX**. Push/PR hoặc chạy thủ công mặc định tạo `AnyProxy-test-*.msix` với định danh thử, không có giấy phép giả. Để tạo gói chính thức, chạy thủ công và bật `partner_package`. Tải artifact `anyproxy-msix-x64` và gửi **`.msixupload`** ở mục Packages. Workflow không gửi gói hay thay đổi giá.
- Build cục bộ: Windows x64, PowerShell 7 trong Developer Shell x64 của Visual Studio 2022, Desktop development with C++, Windows SDK 10.0.26100 (C++/WinRT, MakeAppx), Go theo `go.mod`, Wails v2.14.0, Node 22. Từ thư mục gốc chạy `./windows/store/build.ps1 -TestPackage` hoặc `./windows/store/build.ps1` cho Partner Center. Version lấy từ `wails.json` và thêm `.0`; tăng version trước lần nộp tiếp theo.
- Gói đầu ra chưa ký, không phải bộ cài độc lập. Store ký khi phân phối. Kiểm tra WACK và WebView2 Runtime trên Windows 10 2004+ và Windows 11. Gói test không thể chứng minh mua hàng hay dùng thử. Không nộp gói test hoặc `.exe` Desktop.
- Ghi chú chứng nhận `runFullTrust`: ứng dụng Win32 Go/Wails dùng WebView2, lưu cấu hình cục bộ, mở listener loopback khi người dùng yêu cầu và xác định tiến trình của kết nối. Không cài dịch vụ, driver hoặc thay đổi proxy hệ thống. Cung cấp URL chính sách riêng tư, mã nguồn tương ứng với phiên bản AGPL, hướng dẫn và proxy thử nghiệm cho người duyệt khi cần.

## Xác minh trên Windows thật

1. Cài bằng tài khoản thử qua Microsoft Store. Mở **Cài đặt → Phiên bản**: xem trạng thái giấy phép, ngày hết hạn do Store cấp, liên kết mua và không có nút cập nhật GitHub. Thử giấy phép đầy đủ, dùng thử, hết hạn, ngoại tuyến và chuyển từ trial sang trả phí. StoreContext trả cả giấy phép cache khi khả dụng. App đọc lại khi kết nối/tiếp tục và tối đa mỗi phút khi đang xem trạng thái. Hết hạn không cắt đột ngột phiên đang mở; lần kết nối sau yêu cầu giấy phép còn hiệu lực.
2. Tắt bản Desktop để giải phóng cổng. Bấm **Kết nối**. Chạy `./windows/store/verify.ps1` trong PowerShell ngoài ứng dụng. Phải đúng tiến trình MSIX và bắt tay SOCKS5 thành công. Thử quy tắc BLOCK và PROXY bằng ứng dụng đã cấu hình proxy HTTP hoặc SOCKS5 trên cổng trên. Kiểm tra Live Flows. Dừng gateway và xác nhận cổng đóng.
3. Tùy chọn trên máy thử: ghi lại cấu hình cũ, bật gateway, vào **Settings → Network & Internet → Proxy**, đặt proxy thủ công `127.0.0.1:10800`. Chạy lại script với `-SystemProxy` để kiểm tra Windows chọn gateway cho URL thử HTTP/HTTPS. Đây là kiểm tra cấu hình, không đảm bảo từng ứng dụng tuân theo. Kiểm tra thêm bằng trình duyệt dùng proxy hệ thống và một đích bạn quản lý. **Khôi phục cấu hình cũ trước khi dừng, đóng hay gỡ AnyProxy** để không mất mạng.

Tham khảo: [Microsoft Store trials](https://learn.microsoft.com/windows/uwp/monetize/implement-a-trial-version-of-your-app), [MSIX và Registry](https://learn.microsoft.com/windows/msix/desktop/desktop-to-uwp-behind-the-scenes).
