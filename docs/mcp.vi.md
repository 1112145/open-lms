# Kết nối Claude, ChatGPT và Gemini

*[English](mcp.md)*

Open LMS là một máy chủ từ xa theo chuẩn [Model Context Protocol](https://modelcontextprotocol.io) (MCP), chuẩn mà các trợ lý AI dùng để làm việc với hệ thống khác. Mỗi người kết nối trợ lý của mình rồi hỏi, ví dụ "Tháng này tôi có khóa học nào đến hạn?" hoặc "Soạn bản nháp khóa học phòng cháy với năm bài và một bài kiểm tra."

- [Trợ lý làm được gì](#trợ-lý-làm-được-gì)
- [Bật tính năng](#bật-tính-năng) (quản trị viên)
- [Claude](#claude)
- [ChatGPT](#chatgpt)
- [Gemini](#gemini)
- [Ứng dụng khác](#ứng-dụng-khác)
- [Bảo mật và riêng tư](#bảo-mật-và-riêng-tư)
- [Khi gặp lỗi](#khi-gặp-lỗi)
- [Thông tin cho lập trình viên](#thông-tin-cho-lập-trình-viên)

Trong hướng dẫn này, `https://lms.example.com` là địa chỉ trang của bạn. Mỗi người thấy địa chỉ thật, có nút sao chép, ở mục **Trợ lý AI** trong trình đơn tài khoản. Các bước này cũng có trong trang hướng dẫn của Open LMS tại `/guide/ai`, bằng tiếng Anh và tiếng Việt.

Tên các nút lấy theo giao diện tiếng Anh của từng hãng vào tháng 12/2026. Các hãng thỉnh thoảng có thay đổi.

## Trợ lý làm được gì

Trợ lý dùng tài khoản của người đã kết nối. Trợ lý thấy đúng những gì người đó được xem, không hơn.

| Ai | Trợ lý làm được |
|---|---|
| Mọi người | Xem khóa học, tiến độ, hạn học và chứng chỉ của mình. Tìm và đọc các bài học của mình, gồm cả phụ đề video |
| Người quản lý | Xem tiến độ của những người trong đội |
| Người được sửa khóa học | Xem khóa học của mình gồm bản nháp, bài học và học viên, so sánh tiến độ, tìm người dùng và nhóm |
| Người được xem mọi báo cáo | Xem số liệu của cả tổ chức |
| Người được sửa khóa học, nếu cho phép thay đổi | Giao khóa học đã xuất bản. Soạn bản nháp khóa học gồm bài học và bài kiểm tra. Thêm bài, sửa bản nháp của bài, thêm câu hỏi trắc nghiệm |

Có những việc không trợ lý nào làm được ở đây: hoàn thành bài học, mở hoặc trả lời bài kiểm tra, nộp hoặc chấm bài, xuất bản khóa học, quản lý người dùng và cài đặt. Câu hỏi của bài kiểm tra không bao giờ được gửi cho trợ lý.

Mọi nội dung trợ lý viết đều là bản nháp. Phải có người xác nhận đã duyệt trong Open LMS thì khóa học mới xuất bản được.

## Bật tính năng

Tính năng này tắt cho tới khi quản trị viên bật.

1. Mở **Cài đặt → Trợ lý AI**.
2. Đánh dấu các trợ lý được phép kết nối.
   - **Claude**, **ChatGPT** và **Gemini** là dịch vụ của Anthropic, OpenAI và Google.
   - **Ứng dụng trên máy tính** dành cho các chương trình như Claude Code và Gemini CLI. Open LMS không phân biệt được các chương trình này, nên chỉ đánh dấu khi thật sự cần.
3. Quyết định về mục **Cho phép trợ lý thay đổi**. Nếu tắt, trợ lý chỉ được xem. Nếu bật, mỗi người được sửa khóa học vẫn tự chọn lại lúc kết nối.
4. Chọn **Lưu**. Địa chỉ dành cho trợ lý hiện ra bên dưới, ví dụ `https://lms.example.com/mcp`.

Mỗi chi nhánh có cài đặt riêng và địa chỉ riêng.

### Máy chủ cần có

- **Địa chỉ công khai qua HTTPS, cổng 443**, với chứng chỉ của một tổ chức công khai và đủ chuỗi chứng chỉ. Claude, ChatGPT và Gemini kết nối từ máy chủ của hãng, nên địa chỉ chỉ dùng được trong mạng nội bộ là không đủ.
- **`BASE_URL` trong `.env`** phải đúng là địa chỉ mọi người dùng, hoặc tên miền đã được lưu ở **Cài đặt → Chung**. Trợ lý sẽ từ chối nếu câu trả lời của trang ghi một địa chỉ khác.
- **Proxy phải chuyển tiếp header `Host` và `Authorization`.** Các đường dẫn cần dùng là `/mcp`, `/oauth/` và `/.well-known/`.
- **Không đặt lớp chống bot trước các đường dẫn này.** Các dịch vụ như Cloudflare có thể nhầm máy chủ của trợ lý là bot và trả về trang xác minh. Hãy tạo ngoại lệ cho các đường dẫn trên, hoặc cho địa chỉ của các hãng: [Anthropic](https://platform.claude.com/docs/en/api/ip-addresses), [OpenAI](https://developers.openai.com/api/docs/guides/ip-addresses), và của Google là `108.177.64.0/20`, `142.250.88.0/22`, `172.217.80.0/20`, `192.178.20.0/22`, `192.179.0.0/20`, `74.125.232.0/24`, `136.121.40.0/21`.

Kiểm tra từ một máy tính nằm ngoài mạng của bạn:

```sh
curl -i -X POST https://lms.example.com/mcp
```

Câu trả lời phải bắt đầu bằng `401` và có dòng giống như sau:

```
WWW-Authenticate: Bearer resource_metadata="https://lms.example.com/.well-known/oauth-protected-resource/mcp", scope="lms.read"
```

Nếu nhận được `404` kèm `assistants_off` thì chưa có trợ lý nào được bật. Nếu nhận được một trang HTML thì câu trả lời đến từ proxy, không phải từ Open LMS.

## Claude

Dùng được với gói Free, Pro, Max, Team và Enterprise. Gói Free thêm được một kết nối riêng. Kết nối trên trình duyệt xong thì dùng được cả trong ứng dụng Claude trên máy tính và điện thoại.

### Cho cá nhân (Free, Pro và Max)

1. Mở [claude.ai/customize/connectors](https://claude.ai/customize/connectors), chọn **Add**, rồi **Add custom connector**.
2. Nhập tên, ví dụ `Open LMS`, và địa chỉ `https://lms.example.com/mcp`. Chọn **Continue**.
3. Giữ nguyên các lựa chọn có chữ **Detected** rồi chọn **Add**.
4. Chọn **Connect**. Open LMS sẽ mở ra. Đăng nhập, xem Claude được làm gì rồi chọn **Cho phép**.
5. Trong một cuộc trò chuyện, chọn **+**, chọn **Connectors** và bật Open LMS.

Nút **Thêm vào Claude** trong trang hướng dẫn của Open LMS mở thẳng bước 2 với tên và địa chỉ đã điền sẵn. Bạn cũng có thể gửi cho mọi người liên kết sau. Địa chỉ trong đó phải được mã hóa:

```
https://claude.ai/customize/connectors?modal=add-custom-connector&connectorName=Open%20LMS&connectorUrl=https%3A%2F%2Flms.example.com%2Fmcp
```

### Cho tổ chức (Team và Enterprise)

1. Chủ sở hữu (Owner) mở [Organization settings → Connectors](https://claude.ai/admin-settings/connectors), chọn **Add**, chọn mục thêm kết nối tùy chỉnh rồi **Web**, và nhập địa chỉ. Chọn **Continue** rồi **Add**.
2. Từng thành viên mở [Customize → Connectors](https://claude.ai/customize/connectors/yours), tìm Open LMS và chọn **Connect**. Mỗi người đăng nhập bằng tài khoản Open LMS của mình.

### Claude Code

Quản trị viên phải bật **Ứng dụng trên máy tính**.

```sh
claude mcp add --transport http open-lms https://lms.example.com/mcp
```

Mở `claude`, gõ `/mcp`, chọn `open-lms` và đăng nhập.

## ChatGPT

Bạn có tự thêm được máy chủ hay không tùy vào gói dịch vụ. Trong không gian làm việc (workspace) còn tùy vào quản trị viên.

### Cho cá nhân

1. Mở [chatgpt.com/plugins](https://chatgpt.com/plugins) trên trình duyệt, chọn nút dấu cộng, rồi **Add custom MCP server**.
2. Nhập tên, ví dụ `Open LMS`, và mô tả. Ở mục **Connection**, chọn **Server URL** và nhập `https://lms.example.com/mcp`.
3. Chọn **OAuth** cho phần xác thực.
4. Chọn **I understand and want to continue**, rồi **Create as a plugin**.
5. Cài plugin. Open LMS sẽ mở ra. Đăng nhập, xem ChatGPT được làm gì rồi chọn **Cho phép**.
6. Trong một cuộc trò chuyện, gõ `@`, chọn Open LMS và đặt câu hỏi.

ChatGPT hỏi lại bạn trước khi thay đổi bất cứ điều gì. Hai công cụ `search` và `fetch` có đúng dạng ChatGPT cần cho deep research, nên bài học có thể làm nguồn tra cứu ở đó.

### Cho không gian làm việc

Quản trị viên mở trang quản trị và chọn **Plugins → Add → Create MCP plugin**. Các giá trị giống như trên. Mỗi người đăng nhập bằng tài khoản của mình trong lần dùng đầu tiên.

Sau khi cập nhật Open LMS hoặc đổi cài đặt, hãy mở plugin và chọn **Refresh**. Trước lúc đó ChatGPT vẫn nhớ danh sách công cụ cũ.

## Gemini

### Ứng dụng Gemini

Google [mở tính năng này](https://support.google.com/gemini/answer/17209137) cho tài khoản cá nhân của người từ 18 tuổi, không cho tài khoản của công ty hay trường học. Theo Google, tính năng có ở Mỹ và bằng tiếng Anh. Một số tài khoản ở nơi khác cũng đã có. Nếu không thấy **+ Custom** thì tài khoản của bạn chưa có.

1. Mở [gemini.google.com](https://gemini.google.com) trên trình duyệt của máy tính.
2. Chọn **Customize**, rồi **Connectors** và **+ Custom**. Với giao diện cũ, mở **Settings → Connected Apps** và chọn **Add a custom app**.
3. Nhập `https://lms.example.com/mcp` vào ô **MCP Server URL**. Không cần mở phần cài đặt bổ sung. Chọn **Next** và chấp nhận thông báo.
4. Chọn **Connect**. Open LMS sẽ mở ra. Đăng nhập, xem Gemini được làm gì rồi chọn **Cho phép**. Cần làm xong trong 15 phút, nếu không Gemini báo phiên đã hết hạn.
5. Quay lại trang Gemini và chọn **Connect** lần nữa. Nếu bỏ qua bước này, Gemini không lưu kết nối.
6. Trong một cuộc trò chuyện, gõ `@`, chọn Open LMS và đặt câu hỏi.

Để gỡ, mở **More details** ở đó và chọn **Disconnect**, hoặc vào [tài khoản Google](https://myaccount.google.com/linkedapps). Muốn xem Gemini gửi và nhận những gì, dùng [chế độ nhà phát triển](https://gemini.google.com/devmode). Sau khi cập nhật Open LMS, chọn **Sync schema** ở đó.

### Gemini Enterprise

Với sản phẩm này, Google cần client ID và mã bí mật.

1. Trong Open LMS, quản trị viên mở **Cài đặt → Trợ lý AI**. Ở mục **Ứng dụng khác**, nhập tên `Gemini Enterprise` và redirect URI `https://vertexaisearch.cloud.google.com/oauth-redirect`, rồi chọn **Thêm ứng dụng**.
2. Giữ trang này mở. Client ID, mã bí mật và các giá trị khác chỉ hiện một lần.
3. Trong Google Cloud console, mở **Gemini Enterprise → Apps**, chọn ứng dụng, rồi **Connected Data Stores → New data store** và **Custom MCP Server**. Tổ chức của bạn phải cho phép loại kho dữ liệu này, và bạn cần vai trò Discovery Engine Editor.
4. Chọn **Add MCP server** và chép các giá trị:

   | Ô bên Google | Giá trị |
   |---|---|
   | MCP Server URL | `https://lms.example.com/mcp` |
   | Authorization URL | `https://lms.example.com/oauth/authorize` |
   | Token URL | `https://lms.example.com/oauth/token` |
   | Client ID và Client Secret | Như Open LMS hiển thị |
   | Scopes | `lms.read lms.write`, hoặc chỉ `lms.read` |
   | Enable PKCE Support | Bật |

5. Chọn **Verify Auth**, đăng nhập Open LMS và chọn **Cho phép**. Sau đó chọn **Continue**, nhập vị trí và tên, rồi chọn **Create**.
6. Khi kho dữ liệu đã hoạt động, mở **Actions**, chọn **Reload custom actions**, chọn những công cụ mọi người được dùng rồi chọn **Enable actions**. Ban đầu các công cụ đều tắt.

Google mô tả các bước này trong [Set up a custom MCP server](https://docs.cloud.google.com/gemini/enterprise/docs/connectors/custom-mcp-server/set-up-custom-mcp-server). Với bản Business, quản trị viên nhập cùng các giá trị đó ở **Settings & help → Manage team → Connected apps → Add MCP Server** ([hướng dẫn của Google](https://support.google.com/g/answer/17106276)).

### Gemini CLI và Antigravity

Với Gemini CLI, quản trị viên phải bật **Ứng dụng trên máy tính**. Sau đó chạy

```sh
gemini mcp add --transport http open-lms https://lms.example.com/mcp
```

và gõ `/mcp auth open-lms` trong Gemini CLI.

Antigravity được tính là **Gemini** trong phần cài đặt. Trong ứng dụng, mở **Plugins → Installed → MCP Servers**, chọn **+**, rồi **+ Custom**, nhập địa chỉ và chọn **Authenticate**. Trong cửa sổ dòng lệnh, dùng `agy mcp add open-lms https://lms.example.com/mcp`, rồi gõ `/mcp` trong chương trình.

## Ứng dụng khác

Ứng dụng nào hỗ trợ máy chủ MCP từ xa với OAuth đều kết nối được.

- **Ứng dụng chạy trên máy tính của người dùng**, như trình soạn mã, chỉ cần địa chỉ. Quản trị viên phải bật **Ứng dụng trên máy tính**.
- **Ứng dụng trên internet** phải được thêm ở **Cài đặt → Trợ lý AI → Ứng dụng khác** với redirect URI ghi trong tài liệu của ứng dụng. Sau đó nhập client ID và mã bí mật vào ứng dụng.

Lập trình viên có thể xem máy chủ bằng [MCP Inspector](https://github.com/modelcontextprotocol/inspector). Công cụ này được tính là ứng dụng trên máy tính:

```sh
npx @modelcontextprotocol/inspector
```

Chọn **Add Servers → Add manually**, chọn kiểu kết nối **Streamable HTTP**, nhập địa chỉ rồi bật kết nối.

## Bảo mật và riêng tư

- **Nội dung trợ lý đọc được sẽ rời khỏi máy chủ của bạn.** Nội dung đó gửi tới công ty cung cấp trợ lý, theo điều khoản tài khoản của người dùng ở đó. Trong đó có thể có bài học, tên, email và tiến độ của học viên. Trước khi bật, hãy kiểm tra xem điều này có hợp quy định của đơn vị không, và có cần dùng tài khoản doanh nghiệp của trợ lý không.
- **Mỗi người tự quyết định.** Open LMS luôn hỏi, cho thấy ứng dụng nào đang yêu cầu và với tài khoản nào, và chỉ gửi quyền tới địa chỉ đã biết của trợ lý đó.
- **Người lạ có thể gửi một liên kết xin quyền.** Chỉ chọn **Cho phép** ngay sau khi chính mình bắt đầu kết nối. Trang xin quyền cũng nhắc điều này.
- **Bài học có thể chứa lời điều khiển trợ lý.** Tác giả có thể viết nội dung nhằm đánh lừa trợ lý. Vì vậy trợ lý không được xuất bản, chấm bài hay quản lý người dùng, và bản nháp của trợ lý phải có người duyệt. Muốn chắc hơn, hãy tắt **Cho phép trợ lý thay đổi**.
- **Kết nối kết thúc** khi người dùng ngắt ở mục **Trợ lý AI**, đổi mật khẩu hoặc bị khóa tài khoản, và sau 90 ngày không dùng. Khi quản trị viên tắt một trợ lý, mọi kết nối của trợ lý đó dừng ngay.
- **Mục Báo cáo → Nhật ký** cho biết ai đã kết nối trợ lý nào. Thay đổi do trợ lý thực hiện thay ai đó được ghi rõ, ví dụ "(qua Claude)".
- **Giới hạn** là 120 lần gọi mỗi phút cho mỗi người.

## Khi gặp lỗi

| Bạn thấy gì | Cách xử lý |
|---|---|
| Claude: "Couldn't reach the MCP server" | Chạy lệnh `curl` [ở trên](#máy-chủ-cần-có) từ ngoài mạng của bạn. Thường là tường lửa hoặc lớp chống bot chặn yêu cầu, hoặc địa chỉ thiếu đuôi `/mcp` |
| Claude: "Authorization with the MCP server failed" | Địa chỉ trong Claude phải đúng như ở mục **Trợ lý AI**. Nếu bạn đã đổi tên miền, hãy gỡ kết nối rồi thêm lại, vì Claude không cho sửa |
| "Trang này đang tắt trợ lý AI" hoặc "Trợ lý này đang bị tắt" | Quản trị viên bật ở **Cài đặt → Trợ lý AI** |
| "Chúng tôi không biết ứng dụng đã mở trang này" | Ứng dụng không có trong danh sách. Quản trị viên thêm ở mục **Ứng dụng khác**. Nhật ký của máy chủ web có dòng `assistant refused` kèm redirect URI |
| Gemini: không có **+ Custom** | Google chưa mở cho tài khoản này. Tài khoản công ty hay trường học không có tính năng này |
| Gemini: "Access is not provisioned for this application" | Cùng lý do như trên |
| Gemini: đăng nhập xong nhưng không thấy kết nối | Quay lại trang Gemini và chọn **Connect** lần thứ hai |
| Gemini: "Session token is expired" | Làm lại từ đầu và hoàn tất trong 15 phút |
| ChatGPT: thiếu công cụ mới, hoặc vẫn hiện công cụ cũ | Mở plugin và chọn **Refresh** |
| "This connection may only read" | Ngắt kết nối trong Open LMS, kết nối lại và đánh dấu **Cho phép cả thay đổi**. Lựa chọn này chỉ có khi người đó được sửa khóa học và quản trị viên cho phép thay đổi |
| Trợ lý không dùng tới Open LMS | Bật Open LMS trong cuộc trò chuyện. Với Claude dùng **+ → Connectors**, với ChatGPT và Gemini gõ `@`. Nhắc tên Open LMS trong câu hỏi cũng giúp trợ lý hiểu |
| Không mở được bài học | Bài chỉ mở sau khi xong các bài trước. Video chỉ đọc được khi có phụ đề, còn tệp đính kèm chỉ mở được trong Open LMS |
| Trước đây dùng được, nay bị yêu cầu đăng nhập | Mật khẩu đã đổi, kết nối đã bị gỡ, hoặc 90 ngày không dùng. Hãy kết nối lại |

Nhật ký của máy chủ web có một dòng cho mỗi yêu cầu bị từ chối, kèm lý do: `docker compose logs web | grep "assistant refused"`.

## Thông tin cho lập trình viên

| | |
|---|---|
| Kiểu kết nối | Streamable HTTP tại `/mcp`, không dùng phiên. Hỗ trợ phiên bản 2026-07-28 của giao thức và các phiên bản cũ hơn từ năm 2025 |
| Protected resource | `/.well-known/oauth-protected-resource/mcp` (RFC 9728) |
| Authorization server | `/.well-known/oauth-authorization-server` (RFC 8414). Luồng mã với PKCE (`S256`), `resource` (RFC 8707) và `iss` (RFC 9207) |
| Client | Client ID metadata document, đăng ký động tại `/oauth/register`, hoặc ứng dụng do quản trị viên thêm |
| Scope | `lms.read`, `lms.write` |
| Token | Access token có hạn 1 giờ, refresh token có hạn 90 ngày. Refresh token đổi sau mỗi lần dùng, trừ Gemini và ứng dụng có mã bí mật. `/oauth/revoke` kết thúc kết nối |

Các trợ lý được nhận ra chỉ qua redirect URI, vì ứng dụng nào cũng có thể tự nhận bất kỳ tên và client ID nào:

| Trợ lý | Redirect URI |
|---|---|
| Claude | `https://claude.ai/api/mcp/auth_callback`, và địa chỉ tương tự trên `claude.com` |
| ChatGPT | `https://chatgpt.com/connector_platform_oauth_redirect`, `https://chatgpt.com/connector/oauth/…` |
| Gemini | `https://oauth-redirect.googleusercontent.com/r/user_bound_…` và các biến thể, cùng hai địa chỉ của Antigravity |
| Ứng dụng trên máy tính | `http://localhost`, `http://127.0.0.1` hoặc `http://[::1]` với cổng và đường dẫn bất kỳ |

Nếu một hãng đổi địa chỉ, hãy thêm địa chỉ mới ở mục **Ứng dụng khác** trong lúc chờ bản cập nhật, hoặc sửa danh sách trong [oauth.go](../internal/oauth/oauth.go).

| Công cụ | Dành cho | Có thay đổi dữ liệu |
|---|---|---|
| `get_my_profile`, `list_my_courses`, `get_my_course`, `list_my_certificates`, `search`, `fetch` | Mọi người | |
| `list_my_team`, `get_team_member` | Người quản lý | |
| `list_courses`, `get_course`, `get_lesson_draft`, `list_course_learners`, `find_people` | Người được sửa khóa học | |
| `get_progress_report` | Người được sửa khóa học hoặc xem mọi báo cáo | |
| `get_training_overview` | Người được xem mọi báo cáo | |
| `assign_course`, `create_course_draft`, `add_lesson_draft`, `update_lesson_draft`, `add_quiz_questions` | Người được sửa khóa học | Có |

Các công cụ nằm trong [tools.go](../internal/httpapi/tools.go). Chúng gọi đúng các đường dẫn mà giao diện web dùng, nên chung quy tắc và chung nhật ký.
