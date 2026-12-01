# POC: Log pipeline (Fluent Bit sidecar → OpenSearch → Go consumer)

> Trạng thái: **chỉ đang kiểm chứng** — chưa triển khai, chưa có action nào.
>
> Phiên bản 2: cập nhật theo log mẫu thực tế. Log là **multiline**, định dạng kiểu JS object (không phải JSON), nên multiline và parse từng phần nay nằm **trong** phạm vi.

## 1. Mục tiêu (Why)

Kiểm chứng kiến trúc thu log tập trung trước khi áp dụng cho các app thật:

- App sinh log **không được sửa cấu hình**; chỉ được thêm một sidecar Fluent Bit đọc log của nó.
- Sidecar chỉ gửi **log cảnh báo/lỗi** về một "observability server" (OpenSearch).
- Một app Go khác truy vấn OpenSearch định kỳ và in log mới ra console, mô phỏng một "event processor" sau này (trigger, bắn thông báo chatbot...).

POC phải trả lời được:

1. Fluent Bit gom đúng một record nhiều dòng (kể cả stack trace) thành **một** document hay không?
2. Lọc được theo level (`WARN`/`ERROR`) và trích được các field chính (`workflowId`, `runId`, `taskQueue`, `workflowType`, nguyên nhân lỗi) từ text không phải JSON hay không?
3. Log đi từ app → OpenSearch mất bao lâu, có mất hoặc trùng khi có sự cố không?
4. App Go poll OpenSearch có lấy **đúng và đủ** log mới, không sót, không in lặp không?

## 2. Phạm vi

**Trong phạm vi**

- 2 docker compose project riêng, nối với nhau qua một Docker network chung.
- Target app (Go), Fluent Bit sidecar, OpenSearch (1 node), Consumer app (Go).
- **Multiline** (gộp record nhiều dòng) và trích field bằng regex/Lua.

**Ngoài phạm vi (làm sau)**

- TLS, authentication, nhiều node OpenSearch.
- Log rotation phức tạp.
- Kafka, Event Processor đầy đủ, chatbot thật, OpenSearch Dashboards (có thể thêm tùy chọn).

## 3. Kiến trúc

```
┌──────────── compose #1: target ─────────────┐        ┌──────────── compose #2: observability ───────────┐
│                                             │        │                                                  │
│  target-app ──ghi file──► volume app-logs   │        │   opensearch  ◄──── query (poll 2-3s) ──── consumer │
│                              │ (read-only)  │        │       ▲                                          │
│                         fluent-bit ─────────┼──HTTP──┼───────┘  (Docker network ngoài: obs-net)         │
│                                             │        │                                                  │
└─────────────────────────────────────────────┘        └──────────────────────────────────────────────────┘
```

- Hai compose **không** chung file; nối bằng network `obs-net` tạo sẵn (`docker network create obs-net`), khai báo `external: true` ở cả hai. Cách này mô phỏng "hai server khác nhau".
- Target app ghi log ra **file** trong volume dùng chung; Fluent Bit mount volume đó **read-only**. Mô phỏng ràng buộc "không đụng vào app, chỉ thêm sidecar".

## 4. Cấu trúc thư mục gợi ý

```
obs-poc/
├─ target/
│  ├─ docker-compose.yml
│  ├─ app/                  # Go: target app
│  │  ├─ main.go
│  │  └─ Dockerfile
│  └─ fluent-bit/
│     ├─ fluent-bit.conf
│     ├─ parsers.conf       # parser + multiline parser
│     └─ extract.lua        # (giai đoạn 2) trích field từ text
└─ observability/
   ├─ docker-compose.yml
   └─ consumer/             # Go: consumer app
      ├─ main.go
      └─ Dockerfile
```

Trên Windows: file config của Fluent Bit và script phải dùng line ending **LF**, không phải CRLF (CRLF có thể làm Fluent Bit parse sai).

## 5. Log mẫu tham chiếu

Log thật có dạng như dưới đây (đã thay bằng dữ liệu giả; **không** dùng hostname, queue name hay ID thật của hệ thống nội bộ trong POC):

```
2026-12-01T03:13:41.119Z [WARN] Workflow failed {
  sdkComponent: 'worker',
  taskQueue: 'demo-schedule-queue-staging',
  namespace: 'default',
  workflowId: 'demo-jobexec-1796094786409-8fad5c00-289b-4ca1-ba2f-3b1e453089f7',
  runId: '01a22f97-7b7b-74c4-acd0-074f20b24def',
  workflowType: 'demoJobExecWorkflow',
  error: [Error: Activity task failed] {
    [cause]: Error: getaddrinfo ENOTFOUND service.example.internal
        at GetAddrInfoReqWrap.onlookupall [as oncomplete] (node:dns:122:26)
        at GetAddrInfoReqWrap.callbackTrampoline (node:internal/async_hooks:130:17) {
      [cause]: undefined
    }
  }
}
```

Đặc điểm cần xử lý:

- **Dòng đầu** luôn bắt đầu bằng timestamp ISO có mili giây và `Z`, rồi `[LEVEL]`, rồi message ngắn (`Workflow failed`), rồi `{` mở một khối.
- Các dòng sau là **phần tiếp theo** của cùng một record: thụt lề, có `}` đóng ở cuối, có stack trace (`at ...`). Dòng đóng `}` ở cột 0 **không** bắt đầu bằng timestamp.
- Nội dung khối là **JS object kiểu `util.inspect`**: key không có nháy, giá trị dùng nháy đơn, `[Error: ...]`, `[cause]: ...`. **Không phải JSON**, không dùng được parser JSON.
- Mức `WARN` cũng có thể là một lỗi thật ("Workflow failed"), nên **không** được lọc chỉ theo `ERROR`.

## 6. Yêu cầu chi tiết

### R1. Target app (Go)

Cứ mỗi `LOG_INTERVAL` (mặc định `10s`, cấu hình bằng biến môi trường; dùng `1s` để test nhanh), ghi **một record** ra `/var/log/app/app.log`. Mỗi record được ghi bằng **một lần ghi duy nhất** (một `Write`), để không bị xen kẽ giữa chừng.

Các loại record (ngẫu nhiên; tỉ lệ lỗi cấu hình qua `ERROR_RATE`, mặc định `0.2`):

| Loại | Xác suất | Hình dạng |
| --- | --- | --- |
| INFO một dòng | phần lớn trong 80% còn lại | `2026-... [INFO] Worker state changed { sdkComponent: 'worker', state: 'RUNNING' }` |
| INFO nhiều dòng | một phần của 80% còn lại | khối object nhiều dòng, không có `error` |
| WARN/ERROR nhiều dòng | `ERROR_RATE` (≈ 1 trên 5) | giống log mẫu mục 5, có `error`, `[cause]`, stack trace |

- Với loại WARN/ERROR: level chọn ngẫu nhiên `WARN` hoặc `ERROR`; `workflowId` và `runId` sinh ngẫu nhiên; `taskQueue`/`workflowType` chọn từ vài giá trị giả; phần `[cause]` xoay vòng giữa một vài lỗi (`getaddrinfo ENOTFOUND ...`, `connect ECONNREFUSED ...`, `ETIMEDOUT`...).
- Có thể hard-code vài khuôn mẫu rồi thay giá trị; không cần mô phỏng `util.inspect` thật.

**Scenario:** Với `LOG_INTERVAL=1s` chạy 100 giây, file log có khoảng 100 record, khoảng 20% là record WARN/ERROR nhiều dòng.

### R2. Fluent Bit sidecar

**Giai đoạn 1: gom record và lọc**

- Input `tail` đọc `/var/log/app/app.log`:
  - Bật `DB` (offset) trong volume riêng để restart không đọc lại từ đầu.
  - Dùng **multiline parser** kiểu `regex`: dòng bắt đầu một record khớp `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z \[`; mọi dòng còn lại (không bắt đầu bằng timestamp) là dòng tiếp theo. Gắn qua tùy chọn `multiline.parser` của `tail` (kiểm tra cú pháp theo đúng phiên bản Fluent Bit).
  - Đặt `flush_timeout` nhỏ (khoảng 1000-2000 ms). Record cuối cùng chỉ được đẩy đi khi có record kế tiếp xuất hiện **hoặc** hết `flush_timeout`; với log thưa (mỗi 10s một dòng), nếu để mặc định độ trễ sẽ cao.
- Filter `parser` (hoặc `lua`) để tách phần đầu của record: `time`, `level`, `message` (phần trước dấu `{`). Giữ **toàn bộ text gốc** trong field `log` (bao gồm các dòng sau).
  - Regex cần cho phép `.` khớp xuống dòng (cờ `(?m)` hoặc `[\s\S]`); kiểm chứng với Onigmo.
  - `Time_Key time`, `Time_Format %Y-%m-%dT%H:%M:%S.%LZ` (kiểm tra theo phiên bản) để `@timestamp` là **thời gian trong dòng log**.
- Filter `grep` chỉ giữ `level` ∈ {`WARN`, `ERROR`}.
- Thêm field cố định: `app=target-app`, `host=<tên server giả lập>`.
- Output `opensearch` tới `opensearch:9200`:
  - `Logstash_Format On`, `Logstash_Prefix app-logs` (index theo ngày).
  - `Suppress_Type_Name On` (bắt buộc với OpenSearch 2.x).
  - `Generate_ID On` để retry không sinh trùng.
  - `Retry_Limit False` (retry mãi) + buffer trên đĩa (`storage.path`, `storage.type filesystem`).
  - `Trace_Error On` khi debug.

**Giai đoạn 2: trích field chi tiết**

- Dùng filter `lua` (`extract.lua`) với `string.match` **cho từng field riêng**: `workflowId`, `runId`, `taskQueue`, `workflowType`, và nguyên nhân lỗi (dòng `[cause]: Error: ...` đầu tiên). Lý do chọn Lua: các field nằm trong text kiểu JS object, thứ tự và số lượng không cố định, một regex duy nhất rất khó viết đúng.
- Field nào không tìm thấy thì để trống, **không** làm hỏng cả record.
- Nếu Lua gặp record lạ (không có field nào), vẫn gửi record đi với `log` gốc.

**Scenario A:** Record INFO (một dòng hoặc nhiều dòng) không xuất hiện trong OpenSearch.
**Scenario B:** Một record WARN/ERROR nhiều dòng (khoảng 12 dòng) tạo ra **đúng một** document, trong `log` có đủ stack trace và dòng `}` cuối.
**Scenario C:** Document có các field `level`, `message`, và (sau giai đoạn 2) `workflowId`, `runId`, `taskQueue`, `workflowType`, `cause` đúng như dòng log gốc.
**Scenario D:** Tắt OpenSearch 1 phút rồi bật lại; các record sinh ra trong lúc đó vẫn đến đủ, không trùng.
**Scenario E:** Restart Fluent Bit; không gửi lại từ đầu file.

### R3. OpenSearch (compose #2)

- Image `opensearchproject/opensearch`, chạy `single-node`.
- Cho POC có thể **tắt security plugin** (`DISABLE_SECURITY_PLUGIN=true`, `DISABLE_INSTALL_DEMO_CONFIG=true`). Ghi rõ đây chỉ là POC; bản thật phải bật security và TLS.
- `OPENSEARCH_JAVA_OPTS=-Xms512m -Xmx512m`.
- `vm.max_map_count` ≥ 262144. Trên Windows + Docker Desktop (WSL2) có thể phải đặt bằng `wsl -d docker-desktop sysctl -w vm.max_map_count=262144`.
- Volume dữ liệu; `healthcheck` gọi `/_cluster/health`.
- Nên tạo **index template** cho `app-logs-*`: `@timestamp` là `date`; `level`, `app`, `host`, `taskQueue`, `workflowType`, `workflowId`, `runId` là `keyword`; `log` là `text`. Dynamic mapping mặc định vẫn chạy được nhưng nên kiểm tra lại kết quả.
- (Tùy chọn) thêm `opensearch-dashboards` để xem dữ liệu khi debug.

### R4. Consumer app (Go)

- Mỗi `POLL_INTERVAL` (2-3s) gọi `POST /app-logs-*/_search`:
  - Lọc `@timestamp >= watermark - overlap`, sắp xếp tăng dần theo `@timestamp`.
  - `size` có giới hạn; nếu đầy trang thì tiếp tục bằng `search_after`.
- **Chống sót và chống in lặp:**
  - `watermark` = `@timestamp` lớn nhất đã xử lý.
  - Mỗi lần query lùi một khoảng `overlap` (5-10s), vì log có thể đến OpenSearch trễ hơn thời gian ghi trong dòng log (flush multiline, flush của Fluent Bit, refresh ≈ 1s của OpenSearch).
  - Giữ tập `seenIDs` (các `_id` đã in); dọn dần các id cũ hơn `watermark - overlap`.
- In ra console mỗi record mới, dạng gọn: `time level message workflowId runId cause` (nếu chưa làm giai đoạn 2 thì in `time level message` và dòng đầu của `log`).
- Khi OpenSearch chưa sẵn sàng hoặc query lỗi: log cảnh báo và thử lại ở vòng sau, **không crash**.
- Dừng gọn bằng `context` + `SIGINT/SIGTERM`.
- Với POC, `watermark` giữ trong bộ nhớ (restart thì bắt đầu từ "bây giờ"). Ghi nhận là hạn chế đã biết.

**Scenario F:** Mỗi record WARN/ERROR được consumer in **đúng một lần**, trễ không quá vài giây (cộng thêm `flush_timeout`).
**Scenario G:** Tắt rồi bật lại OpenSearch khi consumer đang chạy; consumer tự phục hồi và không in lặp.

## 7. Danh sách công việc (Tasks)

1. [ ] Tạo network ngoài `obs-net`.
2. [ ] Compose #2: OpenSearch single-node chạy được, `curl localhost:9200` trả về thông tin cluster; tạo index template.
3. [ ] Target app: sinh 3 loại record theo R1, ghi một lần cho mỗi record; chạy thử đơn lẻ và đối chiếu mắt với log mẫu.
4. [ ] Compose #1: target app + Fluent Bit chung volume `app-logs` (read-only phía Fluent Bit).
5. [ ] Fluent Bit giai đoạn 1: tail + multiline → parse phần đầu → grep WARN/ERROR → output `stdout` trước để kiểm tra gom record có đúng không.
6. [ ] Trỏ output sang OpenSearch; xác nhận `GET /app-logs-*/_search` trả về mỗi record nhiều dòng thành một document.
7. [ ] Fluent Bit giai đoạn 2: `extract.lua` trích field; kiểm tra record thiếu field vẫn đi qua.
8. [ ] Consumer: query cơ bản, in log ra console.
9. [ ] Consumer: `watermark` + `overlap` + `seenIDs` + `search_after`.
10. [ ] Consumer: retry khi lỗi, graceful shutdown.
11. [ ] Chạy các kiểm thử ở mục 8, ghi kết quả.
12. [ ] Viết ghi chú rút kinh nghiệm (mục 9).

## 8. Kiểm thử chấp nhận

| # | Kịch bản | Kết quả mong đợi |
| --- | --- | --- |
| 1 | Chạy `LOG_INTERVAL=1s` trong 2 phút | Chỉ record WARN/ERROR vào OpenSearch; số lượng khớp với số record WARN/ERROR trong file log |
| 2 | Kiểm tra một document WARN/ERROR | Một document duy nhất, `log` đủ các dòng (kể cả `}` cuối), `@timestamp` bằng thời gian trong dòng đầu |
| 3 | Trích field | `workflowId`, `runId`, `taskQueue`, `workflowType`, `cause` đúng; record thiếu field vẫn có mặt |
| 4 | Consumer chạy liên tục | Mỗi record in đúng 1 lần, trễ vài giây |
| 5 | Tắt OpenSearch 1 phút rồi bật lại | Không mất, không trùng; consumer tự tiếp tục |
| 6 | Restart Fluent Bit | Không gửi lại log cũ |
| 7 | Restart consumer | Chạy lại bình thường (hạn chế: bắt đầu từ thời điểm hiện tại) |
| 8 | Thêm vào file một dòng lạ không bắt đầu bằng timestamp (ví dụ `random text`) | Không làm hỏng record trước; xác định nó bị gộp vào record trước hay bị bỏ, và ghi lại |
| 9 | Thêm một dòng bắt đầu bằng timestamp nhưng thiếu `[LEVEL]` | Fluent Bit không crash; ghi lại hành vi |
| 10 | Record cuối cùng trước lúc app dừng | Vẫn được đẩy đi sau `flush_timeout` |

## 9. Những điều cần ghi lại sau POC

- Độ trễ end-to-end thực tế (từ lúc ghi dòng cuối của record đến lúc consumer in), và `flush_timeout` hợp lý.
- Hành vi khi gặp dòng không đúng khuôn (kiểm thử 8, 9) và cách phát hiện trong thực tế (đếm record parse thất bại, cảnh báo khi một loại record không xuất hiện sau N giờ).
- Regex/Lua có đủ bền không khi format log thay đổi nhẹ.
- `overlap` cần bao nhiêu giây là đủ.
- Mức RAM thực tế của OpenSearch và Fluent Bit.
- Cân nhắc cho sidecar gửi thẳng tới Event Processor (HTTP) song song với OpenSearch, thay vì consumer poll.

## 10. Ghi chú cho agent

- Chọn phiên bản ổn định hiện tại cho Fluent Bit và OpenSearch, **ghim tag cụ thể**, không dùng `latest`. Tên tham số của `multiline.parser`, output `opensearch`, `Time_Format` (`%L`) và biến môi trường OpenSearch cần đối chiếu với tài liệu đúng phiên bản.
- Ưu tiên giữ mọi thứ đơn giản; không thêm thành phần ngoài danh sách ở mục 3.
- Không dùng dữ liệu thật (hostname, ID, tên queue) của hệ thống nội bộ trong log mẫu.
- Người dùng muốn tự viết code. Vai trò gợi ý cho agent: làm rõ yêu cầu, chia nhỏ tasks, và sau đó giúp viết test case và review code.
