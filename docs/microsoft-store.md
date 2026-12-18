# AnyProxy cho Microsoft Store (Windows x64)

Bản `msstore` chạy gateway HTTP/SOCKS5 tại `127.0.0.1:10800` sau khi bấm **Kết nối** và xác minh giấy phép. Bản này không cần Administrator, không có WinDivert, không sửa Registry proxy và không tự cài bản cập nhật GitHub. Chỉ lưu lượng gửi tới gateway mới theo quy tắc. Không quảng cáo bản này là VPN hay công cụ kiểm soát mọi ứng dụng.

## Đăng ký sản phẩm và mở lại bản nháp

1. Vào [Partner Center → Apps and games → Overview](https://partner.microsoft.com/dashboard/apps-and-games/overview) bằng tài khoản có quyền quản lý ứng dụng của **Cassau, LLC**. Nếu không thấy sản phẩm, kiểm tra đúng tổ chức và quyền truy cập với quản trị viên trước khi tạo mới.
2. **Chỉ với sản phẩm mới:** chọn tạo ứng dụng **MSIX**, kiểm tra và giữ tên. **Với AnyProxy:** mở mục **AnyProxy** đã có, không tạo lại tên hoặc chọn loại EXE/MSI cho bộ cài Desktop.
3. Mở **Product Identity**. Đối chiếu Store ID, tên gói, nhà phát hành và PFN theo phần dưới với [manifest](../windows/store/AppxManifest.xml) và [script đóng gói](../windows/store/build.ps1). Nếu sai định danh, dừng trước khi tải gói lên.
4. Tại **Application overview**, chọn **Start submission** nếu chưa có bản nháp. Nếu thấy **Product submission: In draft**, tiếp tục bản đó. Tạo bản nháp không gửi ứng dụng đi chứng nhận. Khi quay lại, kiểm tra số submission và trạng thái từng mục trước khi sửa.

## Xác minh doanh nghiệp và nhận tiền

Trong **Settings → Account settings**, kiểm tra hai nơi riêng biệt:

- **Legal info → Developer**: đối chiếu đúng công ty, `Account type`, `Account status` và `Vetting status`. Mở **Verification Summary page** nếu Microsoft yêu cầu bổ sung hồ sơ. Kiểm tra trạng thái EU Digital Services Act nếu dự định bán ở EU.
- **Payout and tax → Payout and tax profile assignment**: chọn đúng dòng **Microsoft Store** của nhà phát hành, không chọn chương trình khác. Chủ tài khoản hoặc người được ủy quyền chọn **Edit** để gán hồ sơ thuế và nhận tiền. Nếu chưa có hồ sơ, vào **Payout and tax profiles** để tạo rồi quay lại gán. Sau khi lưu, mở lại dòng này và kiểm tra riêng `Tax profile status`, `Payment profile status` và `Verification status`.

Doanh nghiệp được xác minh không có nghĩa là đã sẵn sàng nhận tiền. Nếu còn **Action required** hoặc **Not started**, kiểm tra yêu cầu của từng mục. Microsoft lưu ý có thể cần tới 48 giờ để xử lý sau khi cung cấp thông tin. Chỉ nhập thông tin thuế, ngân hàng và xác thực trực tiếp trên Partner Center, không lưu trong repo.

Nếu hồ sơ riêng chuyển từ **Pending validation** sang **Action required**, mở **Payout and tax profiles → Tax profiles** và kiểm tra thông báo trước khi gán lại. Trạng thái này không tự giải thích nguyên nhân và không đồng nghĩa hồ sơ bị từ chối. Nếu không có hướng dẫn cụ thể, dùng **AI assistant and Support** trong Partner Center để yêu cầu Microsoft kiểm tra. Không tạo hồ sơ trùng, đổi quốc gia hoặc ký lại chỉ để bỏ cảnh báo. [Hướng dẫn thiết lập của Microsoft](https://learn.microsoft.com/en-us/partner-center/account-settings/set-up-your-payout-account).

## Cấu hình Partner Center

Bản chính thức mặc định dùng **Cassau, LLC** (`CassauLLC.AnyProxy`), PFN `CassauLLC.AnyProxy_7wepttb8dd394` và [Store ID 9P8QBHLHMTHW](https://apps.microsoft.com/detail/9P8QBHLHMTHW). Không cần khai báo biến GitHub cho AnyProxy. Nếu dùng sản phẩm khác, phải ghi đè đồng thời cả bốn biến trong GitHub Actions Variables hoặc môi trường cục bộ:

| Biến | Trường Partner Center |
|---|---|
| `MSSTORE_NAME` | Package/Identity/Name, không phải Package Family Name |
| `MSSTORE_PUBLISHER` | Package/Identity/Publisher, gồm `CN=` |
| `MSSTORE_PUBLISHER_DISPLAY_NAME` | Package/Properties/PublisherDisplayName, đúng dấu câu |
| `MSSTORE_ID` | Store ID của sản phẩm, 12 ký tự |

## Checklist cho từng submission

- [ ] **Pricing and availability**: chọn mua một lần, đặt tiền tệ và giá cơ sở đã duyệt. Chỉ bật **Time-limited trial → 7 days** nếu đã chốt dùng thử và kiểm tra giấy phép. Microsoft quản lý giá và thời hạn. Rà **Markets**, tùy chọn tự thêm thị trường mới, **Visibility** và **Schedule**; không mặc định để công khai toàn cầu hoặc phát hành ngay. Dùng nhóm riêng cho đợt thử nghiệm.
- [ ] **Properties**: chọn danh mục, kiểm tra yêu cầu hệ thống và thông tin hỗ trợ. Xác nhận URL chính sách riêng tư và hỗ trợ truy cập được khi chưa đăng nhập.
- [ ] **Age ratings**: trả lời bảng câu hỏi theo tính năng và nội dung thực tế của bản Windows Store.
- [ ] **Packages**: tải gói `.msixupload` chính thức theo hướng dẫn bên dưới. Kiểm tra kết quả xác thực, phiên bản, kiến trúc và định danh trước khi tiếp tục.
- [ ] **Store listings**: hoàn thành mô tả, từ khóa, biểu tượng và ảnh thật cho từng ngôn ngữ. Nêu rõ người dùng tự cấu hình ứng dụng để dùng gateway và tự cung cấp proxy đầu ra. Không dùng ảnh hay cam kết định tuyến toàn máy của Desktop.
- [ ] **Submission options**: cung cấp ghi chú chứng nhận và cách thử. Kiểm tra quyền phân phối, nguồn tương ứng, thời điểm phát hành và cách giữ bản đã duyệt chưa công khai. Lưu từng mục, quay lại **Application overview** để kiểm tra trạng thái và lỗi còn lại.

**Trước khi bấm Submit for certification:** xác nhận đúng đối tượng thử hoặc bán, kết quả kiểm tra Windows và quyền gửi xét duyệt. Nếu chưa được phép mở bán, không gửi với lịch tự phát hành công khai sau chứng nhận. Chỉ công khai khi được phê duyệt riêng.

## Lưu giá và chuẩn bị thử nghiệm riêng

1. Vào **Pricing and availability → Markets → Restrict to specific markets → Show options**. Chọn thị trường đã duyệt cho đợt thử, bấm **OK**, kiểm số thị trường. Bỏ chọn tự thêm thị trường mới nếu giới hạn phạm vi. Danh sách giá quy đổi không phải danh sách thị trường đã chọn.
2. Trong **Visibility → Private audience**, kiểm tra cảnh báo xóa lịch phát hành trước khi chuyển từ public. Chỉ thêm nhóm tài khoản Microsoft được phép thử. Nếu thấy **Unless you select one or more groups, no customers will be able to get this product**, chưa ai có thể tải; không chuyển sang public chỉ để hết cảnh báo. Link không niêm yết không tương đương nhóm riêng tư.
3. Trong **Pricing**, chọn **Currency → USD - United States** rồi chọn **Retail price**. Dùng **Review price per market** để xem giá địa phương. Với phương án mua một lần và thử 7 ngày, mở **Free trial → Show options → Time-limited → 7 days**, kiểm tra đối tượng và thời gian áp dụng. Không chọn Unlimited để thay cho bản thử có ngày hết hạn.
4. **Save draft** rồi mở lại để kiểm tra giá, thời hạn dùng thử, nhóm, thị trường và tùy chọn tự thêm thị trường. **Incomplete** vẫn có thể là bản đã lưu. Đọc cảnh báo của từng mục, không bấm gửi để thử.
5. **Submission Options → Publishing hold options → Don't publish this submission until I select Publish now → Save**. Mở lại xác nhận trước khi gửi xét duyệt. Khi chuyển sang bán công khai, kiểm tra lại đối tượng, thị trường, lịch và quyền phát hành; không dùng nguyên cấu hình thử.

## Nội dung nháp cho Store listings

Trong **Store listings → Manage additional languages**, chọn **English (United States)** và **Vietnamese (Vietnam)** nếu chưa có trong danh sách từ gói. Bấm **Update → Save**, mở lại từng ngôn ngữ để nhập nội dung. Sau khi tải gói, kiểm tra hai ngôn ngữ khớp [Resources trong manifest](../windows/store/AppxManifest.xml), không tạo bản trùng. Danh mục đề xuất: **Utilities + tools**.

Với từng ngôn ngữ, nhập **Description**, **Short description**, **Developed by** và từng **Product feature** bằng **Add more**. Trong **Additional information → Keywords**, nhập từng cụm rồi nhấn Enter. Chuyển sang ô **Developed by** trước khi bấm **Save**. Mở lại bản ngôn ngữ và đếm từ khóa đã lưu; các thẻ từ khóa hiển thị lúc đang nhập có thể chưa được lưu. Nếu còn **Incomplete**, kiểm tra yêu cầu ảnh thật trong **Screenshots**.

### English (United States) — en-US

**Short description**

Route API requests through your proxy while keeping docs direct. Test HTTP and SOCKS5 routing rules on Windows.

**Description**

Your staging API needs a proxy, but your documentation site doesn’t. With AnyProxy, you can set a rule for each destination and check which rule matches before you send a request.

Select Connect, then point a compatible app’s HTTP or SOCKS5 proxy settings to 127.0.0.1:10800. In Routing Rules, choose a proxy, connect directly, or block a destination. Use Test Rule to preview the decision. Open Connections to see traffic reaching the gateway.

Save profiles for different test environments. The Microsoft Store edition runs without a packet interception driver and leaves your Windows proxy settings unchanged. Microsoft Store handles purchases and updates.

Only traffic sent to the local gateway is routed. This is not a system-wide VPN. No proxy service is included. To use a Proxy rule, supply your own upstream proxy. Restore your client’s previous proxy settings before stopping the gateway.

**Features**

- Match destinations by host, port and protocol.
- Preview the matching rule without sending a request.
- View live connections and review recorded traffic when logging is enabled.
- Switch between saved routing profiles.

**Search terms:** HTTP proxy; SOCKS5; local gateway; routing rules; API testing; proxy manager; network debugging

### Vietnamese (Vietnam) — vi-VN

**Mô tả ngắn**

Cho API đi qua proxy, mở tài liệu trực tiếp. Thử quy tắc định tuyến HTTP và SOCKS5 trên Windows.

**Mô tả**

Bạn cần dùng proxy để gọi API thử nghiệm nhưng muốn mở trang tài liệu trực tiếp? Với AnyProxy, bạn có thể đặt quy tắc riêng cho từng đích và kiểm tra quy tắc nào sẽ được áp dụng trước khi gửi yêu cầu.

Bấm Kết nối, sau đó đặt proxy HTTP hoặc SOCKS5 trong ứng dụng bạn muốn dùng thành 127.0.0.1:10800. Trong Quy tắc điều hướng, chọn đi qua proxy, kết nối trực tiếp hoặc chặn đích. Bấm Thử quy tắc để xem dự đoán. Mở Kết nối mạng để xem lưu lượng thực sự đi tới cổng cục bộ.

Bạn có thể lưu cấu hình riêng cho từng môi trường thử nghiệm. Bản Microsoft Store không cần cài trình điều khiển chặn bắt gói tin và không tự đổi cài đặt proxy của Windows. Microsoft Store quản lý giao dịch và cập nhật.

AnyProxy chỉ xử lý lưu lượng được gửi tới cổng cục bộ. Đây không phải VPN toàn máy và không kèm dịch vụ proxy. Để dùng quy tắc Proxy, bạn cần có máy chủ proxy riêng. Hãy khôi phục cài đặt proxy ban đầu trong ứng dụng trước khi tắt cổng.

**Tính năng**

- Đặt quy tắc theo tên máy chủ, cổng và giao thức.
- Thử quy tắc mà không gửi yêu cầu tới đích.
- Xem kết nối đang hoạt động và lịch sử khi bật ghi nhật ký.
- Chuyển giữa các cấu hình đã lưu.

**Từ khóa:** proxy HTTP; SOCKS5; cổng cục bộ; quy tắc định tuyến; kiểm thử API; quản lý proxy; kiểm tra mạng

### Ảnh cần chụp trên Windows

Dùng bản MSIX thật, ẩn thông tin cá nhân và dùng dữ liệu thử. Chụp cùng một kịch bản ở hai ngôn ngữ: hai quy tắc `api.example.com` → Proxy và `docs.example.com` → Direct; **Test Rule** cho TCP 443; **Connections** với lưu lượng thử thực tế. Không dùng kết quả mô phỏng làm bằng chứng kết nối thành công.

### Additional Testing Information — bản nháp tiếng Anh

Chỉ đưa phần dưới vào **Additional Testing Information** sau khi thử lại trên bản Store có giấy phép. Dùng đích kiểm thử được phép truy cập; nếu cần tài khoản proxy thử, cung cấp riêng cho người duyệt.

> AnyProxy is a Win32 desktop app built with Go, Wails and WebView2. It requires runFullTrust to run its desktop executable, open a loopback HTTP/SOCKS5 gateway and associate local connections with client processes. It does not install a driver or service or automatically change Windows proxy settings.
>
> 1. Use a Windows x64 test account entitled to this Microsoft Store build. Close other apps using port 10800. Select Connect. No separate AnyProxy account is required.
> 2. In Routing Rules, add a Direct rule for example.com, TCP port 443, matching all processes. Use Test Rule to preview it. From a separate PowerShell window run `curl.exe -I --proxy http://127.0.0.1:10800 https://example.com/`. Repeat with `curl.exe -I --proxy socks5h://127.0.0.1:10800 https://example.com/`. Both commands should return HTTP response headers when the site is reachable.
> 3. Change that rule to Block and rerun both commands. Neither request should reach the site. To test Proxy, add an authorized upstream proxy and select it in the rule. Confirm the new request at the upstream.
> 4. Stop the gateway. The local listener should close. No change to Windows proxy settings is needed for this test.

## Build và kiểm tra gói

- GitHub Actions → **Microsoft Store MSIX**. Push/PR hoặc chạy thủ công mặc định tạo `AnyProxy-test-*.msix` với định danh thử, không có giấy phép giả. Để tạo gói chính thức, chạy thủ công và bật `partner_package`. Tải artifact `anyproxy-msix-x64` và gửi **`.msixupload`** ở mục Packages. Workflow không gửi gói hay thay đổi giá.
- Build cục bộ: Windows x64, PowerShell 7 trong Developer Shell x64 của Visual Studio 2022, Desktop development with C++, Windows SDK 10.0.26100 (C++/WinRT, MakeAppx), Go theo `go.mod`, Wails v2.14.0, Node 22. Từ thư mục gốc chạy `./windows/store/build.ps1 -TestPackage` hoặc `./windows/store/build.ps1` cho Partner Center. Version lấy từ `wails.json` và thêm `.0`; tăng version trước lần nộp tiếp theo.
- Gói đầu ra chưa ký, không phải bộ cài độc lập. Store ký khi phân phối. Kiểm tra WACK và WebView2 Runtime trên Windows 10 2004+ và Windows 11. Gói test không thể chứng minh mua hàng hay dùng thử. Không nộp gói test hoặc `.exe` Desktop.
- Ghi chú chứng nhận `runFullTrust`: ứng dụng Win32 Go/Wails dùng WebView2, lưu cấu hình cục bộ, mở listener loopback khi người dùng yêu cầu và xác định tiến trình của kết nối. Không cài dịch vụ, driver hoặc thay đổi proxy hệ thống. Cung cấp URL chính sách riêng tư, mã nguồn tương ứng với phiên bản AGPL, hướng dẫn và proxy thử nghiệm cho người duyệt khi cần.

### Bàn giao khi chưa có workflow trên GitHub

Từ bản nguồn đã rà soát, chạy `git archive --format=zip -o dist/AnyProxy-windows-source.zip HEAD` sau khi tạo thư mục `dist`. Ghi lại `git rev-parse HEAD` và SHA-256 của ZIP. Bản lưu chỉ chứa nội dung đã commit, không bao gồm thay đổi chưa commit. ZIP này chỉ để chuyển nguồn sang máy Windows, không dùng để nộp Store.

Trên Windows, đối chiếu `Get-FileHash -Algorithm SHA256` với giá trị bàn giao. Giải nén vào thư mục mới. Mở **Developer PowerShell x64** tại thư mục có `wails.json` và kiểm tra `go`, `node`, `npm`, `cl.exe`, `MakeAppx.exe` có sẵn. Dùng phiên bản Wails và môi trường của [workflow MSIX](../.github/workflows/msstore.yml). Dừng ngay nếu một lệnh sau trả lỗi:

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.14.0
go test -count=1 ./internal/...
go test -tags msstore -count=1 ./internal/...
./windows/store/build.ps1 -TestPackage
./windows/store/build.ps1
Get-FileHash -Algorithm SHA256 ./dist/*.msixupload
```

Kiểm tra đúng gói và lưu mã băm cùng kết quả WACK. **Packages** nhận gói đối tác `.msixupload`; kiểm tra cài đặt và quyền mua qua kênh Store riêng sau khi có phê duyệt cần thiết. Không xem việc biên dịch chéo hoặc xác thực tệp là bằng chứng đã chạy trên Windows.

## Xác minh trên Windows thật

1. Cài bằng tài khoản thử qua Microsoft Store. Mở **Cài đặt → Phiên bản**: xem trạng thái giấy phép, ngày hết hạn do Store cấp, liên kết mua và không có nút cập nhật GitHub. Thử giấy phép đầy đủ, dùng thử, hết hạn, ngoại tuyến và chuyển từ trial sang trả phí. StoreContext trả cả giấy phép cache khi khả dụng. App đọc lại khi kết nối/tiếp tục và tối đa mỗi phút khi đang xem trạng thái. Hết hạn không cắt đột ngột phiên đang mở; lần kết nối sau yêu cầu giấy phép còn hiệu lực.
2. Tắt bản Desktop để giải phóng cổng. Bấm **Kết nối**. Chạy `./windows/store/verify.ps1` trong PowerShell ngoài ứng dụng. Phải đúng tiến trình MSIX và bắt tay SOCKS5 thành công. Thử quy tắc BLOCK và PROXY bằng ứng dụng đã cấu hình proxy HTTP hoặc SOCKS5 trên cổng trên. Kiểm tra Live Flows. Dừng gateway và xác nhận cổng đóng.
3. Tùy chọn trên máy thử: ghi lại cấu hình cũ, bật gateway, vào **Settings → Network & Internet → Proxy**, đặt proxy thủ công `127.0.0.1:10800`. Chạy lại script với `-SystemProxy` để kiểm tra Windows chọn gateway cho URL thử HTTP/HTTPS. Đây là kiểm tra cấu hình, không đảm bảo từng ứng dụng tuân theo. Kiểm tra thêm bằng trình duyệt dùng proxy hệ thống và một đích bạn quản lý. **Khôi phục cấu hình cũ trước khi dừng, đóng hay gỡ AnyProxy** để không mất mạng.

Tham khảo: [Microsoft Store trials](https://learn.microsoft.com/windows/uwp/monetize/implement-a-trial-version-of-your-app), [MSIX và Registry](https://learn.microsoft.com/windows/msix/desktop/desktop-to-uwp-behind-the-scenes).
