# AnyProxy cho Mac App Store

[AnyProxy trên App Store Connect](https://appstoreconnect.apple.com/apps/6848738766) · Cassau, LLC · macOS 11+ · Apple Silicon và Intel. Bản `mas` bán theo hình thức **mua ứng dụng một lần**, không phải đăng ký hoặc mua trong ứng dụng. Không có dùng thử 7 ngày trên Mac.

## Trạng thái hiện tại (20/12/2026)

- **App Review:** Đã gửi xét duyệt phiên bản `1.1.1` (build `2`), trạng thái **Waiting for Review**, chế độ **Manually release this version**. Giá $9.99, mở **173 thị trường** (đã loại Pháp và Trung Quốc đại lục), Age Rating **4+**, App Privacy **Data Not Collected** (`https://anytools.world/en/privacy`, đã Publish), 3 ảnh Retina 2560x1600, EU DSA **Active** (27 nước EU).
- **Đang chờ (Chặn mở bán thu tiền):**
  1. **Apple Tax Support (Form W-8BEN):** Đã gửi ticket ngày 20/12/2026 (Vendor ID `95105683`, Team `25C8SNXS6Q`, phản hồi về `chaunguyen19041998@gmail.com`) yêu cầu mở Form **W-8BEN** cho Cassau, LLC (foreign-owned single-member disregarded LLC, chủ sở hữu cư trú tại Việt Nam). Không nộp Form W-9.
  2. **Bank Account & Paid Apps Agreement:** Đã ký đồng ý Paid Apps Agreement (trạng thái `Pending User Info`). Cần hoàn tất thêm tài khoản ngân hàng (nếu chưa lưu xong) và hoàn tất W-8BEN để chuyển sang **Active**.
  3. **Kết quả App Review:** Thường trong vòng 48 giờ. Sau khi cả App Review **Ready for Distribution** và Paid Apps Agreement **Active**, vào App Store Connect bấm **Release This Version** để mở bán.
  4. **Build 3 (tùy chọn cho bản cập nhật sau):** Đã sửa lỗi log kết nối thất bại trong working tree (chưa commit / chưa đóng gói build `3` vì shell bị chặn quyền đọc `~/Downloads/*.provisionprofile`).
  5. **Trang Privacy Policy (`https://anytools.world/en/privacy`):** Nên bổ sung 1 đoạn ngắn nhắc rõ AnyProxy (xử lý cục bộ, không thu thập dữ liệu).
  6. **Microsoft Store (`9P8QBHLHMTHW`):** Vẫn ở `Submission 1: In draft` (`Not submitted`), cần test gói `.msixupload` thật trên Windows và hoàn tất Payout/Tax trên Partner Center.

## Mốc bàn giao 1.1.1 (2)

- [TestFlight → macOS](https://appstoreconnect.apple.com/apps/6848738766/testflight/macos): build `2` đã xử lý xong, nhóm `Cassau Internal` báo **Ready to Test**. Nhóm nhận build thủ công. Chưa mời tester, chưa gửi App Review, chưa mở bán.
- [Pricing and Availability](https://appstoreconnect.apple.com/apps/6848738766/distribution/pricing) → **Current Price**: đã lưu giá gốc Mỹ **9,99 USD**. Giá Việt Nam khi kiểm tra là **299.000 ₫**; Apple có thể điều chỉnh giá quy đổi. Giá và phạm vi bán là hai cài đặt riêng.
- **Chưa chọn thị trường.** Đã trả lời **No** cho câu hỏi phân phối tại Pháp trong khai báo mã hóa. Phải loại Pháp khi thiết lập **App Availability**. Dòng giá EUR của Pháp không có nghĩa ứng dụng được bán ở đó.

## Tính năng và giới hạn

- Bấm **Kết nối**, sau đó đặt HTTP hoặc SOCKS5 proxy của ứng dụng khách thành `127.0.0.1:10800`. Chỉ traffic gửi vào gateway mới đi theo quy tắc. Khi tạm dừng hay ngắt kết nối, gateway đóng cổng.
- Bản Store không thay đổi proxy macOS, không cài VPN, Packet Tunnel hoặc System Extension. Bản thử nghiệm `mas_tunnel` không được đóng gói. Xem [Apple TN3120](https://developer.apple.com/documentation/technotes/tn3120-expected-use-cases-for-network-extension-packet-tunnel-providers).
- App Sandbox không dùng `ps`/`netstat` để nhận dạng ứng dụng. Dùng quy tắc theo host, cổng và giao thức. Khi chuyển từ Desktop, tắt quy tắc theo ứng dụng hoặc chuyển sang **Tất cả ứng dụng** trước khi nhập. Không quảng cáo chặn mọi kết nối hay bảo vệ DNS toàn hệ thống.
- Không dùng trình cập nhật GitHub hoặc liên kết mua proxy đối tác. Mac App Store quản lý cập nhật.

## Kiểm thử không cần tài khoản Apple

Trên Mac có Xcode, Go theo `go.mod`, Python 3, Node 22 và Wails v2.14.0:

```bash
go test -race -tags mas ./internal/...
python3 -B -m unittest discover -s macos -p 'test_mas_signing.py'
make build-mas
```

`dist/AnyProxy-mas-test.pkg` là gói thử với app ký ad hoc, không dùng để nộp hay phân phối. CI tạo artifact `anyproxy-mas-test-universal` song song với bản Windows. Để kiểm tra mà không ghi đè bản Desktop trong `/Applications`:

```bash
work=$(mktemp -d)
pkgutil --expand-full dist/AnyProxy-mas-test.pkg "$work/unpacked"
app="$work/unpacked/dev.anyproxy.app.pkg/Payload/AnyProxy.app"
codesign --verify --deep --strict "$app"
codesign -d --entitlements - --xml "$app" 2>/dev/null | plutil -p -
"$app/Contents/MacOS/AnyProxy" --status
"$app/Contents/MacOS/AnyProxy" --update
```

Backend phải là `macos-store-gateway`, trạng thái ban đầu `stopped`, App Sandbox và mạng client/server được bật. Lệnh cập nhật phải báo Store quản lý. Thử HTTP/SOCKS5 qua máy chủ kiểm thử có kiểm soát, kiểm tra BLOCK, PROXY, DIRECT, lưu mật khẩu vào Keychain, tạm dừng và thoát. Không chạy cùng Desktop vì trùng cổng và Bundle ID.

## Ký và chuyển sang TestFlight

1. Trong [Apple Developer](https://developer.apple.com/account/resources/identifiers/list), chọn đúng team, đối chiếu App ID macOS tường minh `dev.anyproxy.app`. Nếu đã có App ID này trong cùng team, dùng lại. Nếu ID thuộc team khác, dừng và chọn ID mới trước khi tạo bản ghi Store. Không cần quyền Network Extension hoặc App Group cho gateway.
2. Trên máy build, cài **Apple Distribution** (hoặc **Mac App Distribution**) và **Mac Installer Distribution** cùng private key của team đó. **Developer ID Application** dành cho phân phối ngoài Store, không thay được hai chứng chỉ này. Không gửi file `.p12`, `.p8` hay mật khẩu qua chat.
3. Trong **Profiles**, dùng profile phân phối **Mac App Store Connect** đúng App ID và chứng chỉ. Tải `.provisionprofile` về ngoài repo. Dùng lại bản ghi AnyProxy, SKU `CASSAU-ANYPROXY-MAC-001`. Không tạo app mới khi cập nhật.
4. Đối chiếu phiên bản với bản nháp **Distribution** và kiểm tra số build trong **TestFlight → Build Uploads**. Ví dụ dưới đây dùng `3` nếu số đó còn trống. Thiếu thông tin ký thì dừng, không thay bằng chữ ký ad hoc.

```bash
make package-mas APP_PROVISION_PROFILE="$HOME/Downloads/AnyProxy_Mac_App_Store.provisionprofile" MAS_BUILD_NUMBER=3
pkgutil --check-signature dist/AnyProxy-mas.pkg
```

5. **Transporter → Cassau, LLC → Add Package**: chọn `dist/AnyProxy-mas.pkg`, đối chiếu tên, phiên bản, số build và Apple ID `6848738766`, rồi **Deliver**. `Delivered` chỉ xác nhận đã chuyển tệp. Chờ **Build Uploads → Complete**. Nếu `Failed`, mở lỗi của đúng build. CI không upload; `make upload-mas` là đường upload khác dùng API key, không chạy cả hai.
6. Nếu có **Missing Compliance → Manage**, đối chiếu mã hóa và thị trường thực tế. Build `2` dùng AES-GCM cho kho thông tin đăng nhập và TLS của Go cho upstream HTTPS: đã chọn **Standard encryption algorithms … in addition to … Apple's operating system**, rồi **No** cho Pháp. Đánh giá lại trước khi đổi thuật toán hoặc thêm Pháp. Không khai là ứng dụng không mã hóa.
7. **Internal Testing → Cassau Internal → Builds → Add Build**: chọn đúng phiên bản và build. Chờ **Ready to Test**. Trong **Testers → Invite Testers**, chọn đúng tài khoản nội bộ đã được phép, không mời cả team. Nhận lời mời trên Mac, cài bằng TestFlight rồi kiểm thử các luồng trên, kể cả mở lại sau khi thoát. Dùng máy hoặc tài khoản thử riêng, tránh ghi đè bản Desktop cùng Bundle ID.

| Lỗi từng gặp | Cách kiểm tra trước khi gửi lại |
|---|---|
| `90255` — chỉ root đọc được ứng dụng | Kiểm tra quyền **bên trong** gói: thư mục và tệp thực thi `755`, tệp dữ liệu `644`. Đổi quyền riêng tệp `.pkg` không giải quyết được. |
| `91109` — thuộc tính tải xuống trong bundle | Chạy `xattr -r "$app"` trên app đã giải nén. `embedded.provisionprofile` phải giữ nguyên nội dung nhưng không mang `com.apple.quarantine`. Không sửa profile gốc hay tắt Gatekeeper. |

## Trước khi gửi xét duyệt

- [ ] **Business**: chủ tài khoản xác nhận Paid Apps Agreement có hiệu lực, thuế và ngân hàng đã hoàn tất.
- [ ] **Pricing and Availability**: kiểm tra **Current Price**. Lần đầu thiết lập: **Add Pricing → United States (USD) → $9.99 → Next → Confirm → Save**, mở lại kiểm tra. Không tạo subscription. Trong **Set Up Availability**, chọn thị trường đã duyệt, bỏ Pháp và kiểm tra lại sau khi lưu.
- [ ] **App Information / App Privacy**: hoàn thành phân loại độ tuổi, quyền nội dung, chính sách quyền riêng tư và URL hỗ trợ công khai. Kiểm tra truy cập không cần đăng nhập; giải thích dữ liệu cục bộ, kiểm tra IP, thông tin gửi đến proxy và dịch vụ bên thứ ba trước khi trả lời bảng hỏi.
- [ ] **Quyền phân phối**: rà soát [LICENSE](../LICENSE), [NOTICE](../NOTICE), quyền với mã kế thừa và tính tương thích của điều khoản Store với AGPL. Cung cấp mã nguồn tương ứng đúng build, kể cả script dựng. Repo công khai thiếu thay đổi `mas` chưa đủ.
- [ ] **Distribution → phiên bản macOS**: nhập nội dung, ảnh thật, chọn đúng build đã kiểm thử và điền liên hệ xét duyệt. Trong Review Notes, chỉ cách bật gateway, cấu hình ứng dụng khách, thử Direct/Block và dùng Test Rule. Nếu cần proxy để kiểm thử thực tế, chuẩn bị môi trường demo riêng, không đưa bí mật vào repo hoặc ảnh.
- [ ] Chọn phát hành thủ công nếu muốn kiểm soát ngày mở bán. Chỉ gửi **App Review** khi đã được phép; sau khi Apple duyệt, xác nhận lại trước khi phát hành.

## Trang bán hàng: cho người mua xem một quyết định định tuyến

Bản Desktop miễn phí có định tuyến theo tiến trình. Trên website, đặt bảng so sánh cạnh hai lựa chọn tải. Giới thiệu bản Store cho người muốn quản lý các đích qua một cổng cục bộ, không cài tiện ích hệ thống và nhận cập nhật từ Apple. Không gọi bản Store là bản Pro có nhiều tính năng hơn. Dùng “mua một lần” thay vì hứa mọi phiên bản tương lai đều miễn phí.

### Bản nháp English (U.S.) — chưa đăng

- **Name:** AnyProxy
- **Subtitle:** HTTP & SOCKS5 Proxy Rules
- **Keywords:** routing,gateway,traffic,network,developer,debug,host,port,filter,connection,testing
- **Promotional Text:** Test a routing rule before you use it. See which destinations go through your proxy, connect directly, or get blocked.

**Description**

> Send API requests through your proxy while keeping documentation sites on a direct connection. AnyProxy lets you choose a route for each destination without changing your Mac’s system proxy settings.
>
> Point a compatible app at the local HTTP or SOCKS5 gateway. Add rules by host, port or protocol. Use Test Rule to see which rule would match, then check live connections to see what actually went through the gateway.
>
> AnyProxy does not include a proxy service. Bring your own upstream proxy for proxy routes. Only traffic sent to the gateway is affected. This edition does not route by app or act as a system-wide VPN.

### Ba ảnh đầu tiên

Chụp bản Store đang chạy với dữ liệu mẫu, không dùng ảnh Desktop. Dùng cùng kích thước 16:10, ví dụ 2560 × 1600 px. Ẩn địa chỉ thật, thông tin tài khoản và mật khẩu. Không đưa giá vào ảnh hoặc phụ đề vì giá thay đổi theo thị trường.

| Thứ tự | Chú thích gợi ý | Nội dung trong ứng dụng |
|---|---|---|
| 1 | Route your API. Keep docs direct. | Routing Rules: `api.example.com:443` → Proxy, `docs.example.com:443` → Direct. |
| 2 | Check which rule wins. | Test Rule: mô phỏng `api.example.com`, TCP 443; hiện tên quy tắc khớp và proxy đã chọn. |
| 3 | See live connections. | Traffic & Connections: lưu lượng thử thật qua gateway, với đích và trạng thái dễ đọc. Không trình bày kết quả mô phỏng như kết nối thật. |

Sau khi mở bán, theo dõi **App Analytics** theo quốc gia và nguồn tìm kiếm: lượt hiển thị, lượt xem trang, lượt tải lần đầu và tỷ lệ chuyển đổi. Nhiều hiển thị nhưng ít lượt xem: thử ảnh đầu hoặc phụ đề. Nhiều lượt xem nhưng ít lượt mua: kiểm tra xem khách có hiểu cần tự cung cấp proxy không. Mỗi lần chỉ đổi một yếu tố và so sánh các giai đoạn có nguồn truy cập tương tự.

Tham khảo Apple: [trang sản phẩm](https://developer.apple.com/app-store/product-page/) · [kích thước ảnh](https://developer.apple.com/help/app-store-connect/reference/app-information/screenshot-specifications/) · [quy tắc xét duyệt](https://developer.apple.com/app-store/review/guidelines/) · [khai báo mã hóa](https://developer.apple.com/help/app-store-connect/manage-app-information/overview-of-export-compliance/).
