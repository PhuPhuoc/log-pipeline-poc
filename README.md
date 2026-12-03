# POC Log Pipeline — Target App → Fluent Bit → OpenSearch → Notifier

POC local để kiểm chứng luồng thu log tập trung:

- App **không cần sửa code**: chỉ ghi log ra `stdout`.
- Một **Fluent Bit sidecar** đọc Docker `json-file` log, gom log multiline, lọc theo `PREFIX`, parse `level`/`message`, trích các field chính rồi đẩy vào OpenSearch. Consumer lọc tiếp `WARN`/`ERROR` khi query.
- Một **Go consumer** poll OpenSearch, in log nhận được ra console và gửi thông báo qua **ntfy** hoặc **email**.

> POC only: OpenSearch chạy không TLS, không authentication, chỉ bind `127.0.0.1`.
> Chỉ dùng dữ liệu giả trong repo. Không dùng cho production.

---

## 1. Kiến trúc

```mermaid
flowchart LR
  app["target-app<br/>stdout"] --> docker["Docker json-file"]
  docker --> fb["Fluent Bit sidecar<br/>multiline + filter"]
  fb --> os[("OpenSearch<br/>app-logs-*")]
  os --> consumer["Go consumer<br/>poll mỗi 3s"]
  consumer --> notify["ntfy / email"]
  os --> dash["OpenSearch Dashboards"]
```

Luồng chi tiết:

1. `target-app` sinh log dạng nhiều dòng (JS object style, không phải JSON) ra `stdout`.
2. Docker lưu log vào `json-file`.
3. Fluent Bit tail đúng file log của container, gom các dòng thành một record, parse `level`/`message`, lọc theo `PREFIX`, trích `workflowId`, `runId`, `taskQueue`, `workflowType`, `cause`.
4. Fluent Bit ghi document vào index `app-logs-*`.
5. Consumer poll theo `@timestamp`, bỏ trùng, in log nhận được và gửi notification.
6. Dashboards dùng để xem log trực quan tại `http://127.0.0.1:5601`.

---

## 2. Cấu trúc repo

```text
.
├── target/                 # App demo + Docker Compose
│   ├── app/                # Sinh log INFO/WARN/ERROR
│   ├── Makefile
│   └── docker-compose.yml
├── fluent-bit/             # Sidecar độc lập
│   ├── conf/               # fluent-bit.conf, parsers.conf, extract.lua
│   ├── scripts/sidecar.sh
│   └── Makefile
└── observability/          # OpenSearch + Dashboards + consumer
    ├── consumer/           # Go consumer
    ├── opensearch/         # Index template
    ├── docker-compose.yml
    ├── .env.example
    └── Makefile
```

---

## 3. Chuẩn bị

Cần có:

- Docker Engine + Docker Compose v2 (`docker compose version`)
- `make`
- `curl`
- Go 1.27+ nếu muốn chạy app trực tiếp bằng `make -C target run`; chạy bằng Docker thì không cần Go trên host.

Kiểm tra nhanh:

```bash
docker --version
docker compose version
make --version
curl --version
```

### Linux: tăng `vm.max_map_count`

OpenSearch cần:

```bash
sysctl vm.max_map_count
# nếu < 262144:
sudo sysctl -w vm.max_map_count=262144
```

Để giữ sau reboot:

```bash
echo 'vm.max_map_count=262144' | sudo tee /etc/sysctl.d/99-opensearch.conf
sudo sysctl --system
```

Port cần trống: `9200` (OpenSearch), `5601` (Dashboards).

> Sidecar cần chạy trên **cùng máy với Docker daemon local** vì nó bind-mount đường dẫn log của container.
> Đã test trên Linux. Với Docker Desktop/remote Docker context, bind mount log path có thể không hoạt động.

---

## 4. Chạy demo

Chạy các lệnh từ thư mục gốc repo. Demo dùng 3 terminal chính; mở thêm terminal 4 nếu muốn xem log consumer.

### Bước 1 — Cấu hình notifier

```bash
cd observability
test -f .env || cp .env.example .env
${EDITOR:-vi} .env
cd ..
```

Chọn **một** trong hai cấu hình sau.

#### Option A — ntfy (nhanh nhất)

```env
NOTIFY_CHANNEL=ntfy
NOTIFY_LEVELS=WARN,ERROR
NTFY_URL=https://ntfy.sh/obs-poc-demo-thay-bang-chuoi-ngau-nhien
```

Chọn một topic riêng, không dùng topic dễ đoán. Mở URL đó bằng web hoặc app ntfy để nhận thông báo.

#### Option B — Email

```env
NOTIFY_CHANNEL=email
NOTIFY_LEVELS=WARN,ERROR

SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USERNAME=you@gmail.com
SMTP_PASSWORD=thay-bang-app-password
SMTP_FROM=you@gmail.com
SMTP_TO=you@gmail.com
SMTP_TIMEOUT=10s
```

Ghi chú:

- `SMTP_PASSWORD` nên là **app password**, không phải mật khẩu tài khoản.
- `SMTP_TO` có thể nhiều địa chỉ, phân tách bằng dấu phẩy.
- `NOTIFY_LEVELS=WARN,ERROR` gửi cả hai. Muốn chỉ gửi lỗi: `NOTIFY_LEVELS=ERROR`. Muốn chỉ gửi cảnh báo: `NOTIFY_LEVELS=WARN`.
- Email có cả plain text và HTML; giao diện WARN màu vàng, ERROR màu đỏ.

`observability/.env` đã nằm trong `.gitignore`; không commit file này.

### Bước 2 — Start OpenSearch, Dashboards, consumer

```bash
make -C observability up
```

Lệnh này:

- tạo Docker network `obs-net` nếu chưa có;
- start OpenSearch, Dashboards và consumer;
- đợi OpenSearch healthy;
- apply index template `app-logs-*`;
- tạo index pattern `app-logs-*` trong Dashboards.

Lần đầu sẽ pull image, có thể mất vài phút.

Kiểm tra:

```bash
curl -s http://127.0.0.1:9200/_cluster/health?pretty
```

Mở:

- OpenSearch: <http://127.0.0.1:9200>
- Dashboards: <http://127.0.0.1:5601>

Xem log consumer:

```bash
make -C observability consumer-logs
```

Nếu consumer exit ngay, xem lỗi cấu hình trong log (thường do thiếu `NTFY_URL` hoặc thiếu `SMTP_*`).

### Bước 3 — Start target app

Terminal 2:

```bash
make -C target up WARN_INTERVAL=10s ERROR_INTERVAL=15s
```

`make -C target up` chỉ start app, **không** start Fluent Bit. Các biến trên giúp demo nhanh hơn; mặc định là WARN 30s, ERROR 50s.

Xem log app:

```bash
docker logs -f target-app
```

App ghi các record kiểu:

```text
2026-12-02T04:20:00.123Z [WARN] Workflow failed {
  sdkComponent: 'worker',
  taskQueue: 'demo-email-queue',
  namespace: 'default',
  workflowId: 'demo-jobexec-...',
  workflowRunId: '...',
  workflowType: 'demoEmailWorkflow',
  error: Error: getaddrinfo ENOTFOUND service.example.internal
    at GetAddrInfoReqWrap.onlookupall [as oncomplete] (node:dns:122:26)
    at GetAddrInfoReqWrap.callbackTrampoline (node:internal/async_hooks:130:17)
},
durationMs: 427
}
```

`INFO` ghi ra `stdout`, `WARN`/`ERROR` ghi ra `stderr` (giống `console.log` và `console.warn`/`console.error`); sidecar đọc cả hai stream.

### Bước 4 — Start Fluent Bit sidecar

Terminal 3:

```bash
make -C fluent-bit run CONTAINER_ID=target-app PREFIX='Workflow failed'
```

Sidecar chạy foreground; `Ctrl-C` để dừng. Nếu muốn chạy nền và trả lại terminal:

```bash
make -C fluent-bit run CONTAINER_ID=target-app PREFIX='Workflow failed' DETACH=true
make -C fluent-bit logs CONTAINER_ID=target-app   # follow log, Ctrl-C chỉ ngừng follow
make -C fluent-bit stop CONTAINER_ID=target-app   # dừng + xóa container sidecar
```

- `CONTAINER_ID` là tên hoặc ID container target. Ở đây là `target-app`.
- `PREFIX` là chuỗi literal, **case-insensitive**, khớp ở bất kỳ đâu trong record. `Workflow failed` khớp cả WARN và ERROR.
- `PREFIX` không phải regex.
- `PRINT_RECORDS=true` (mặc định) in mỗi record đã gom ra terminal.
- Mặc định sidecar chỉ đọc log **mới** (`READ_FROM_HEAD=false`).

Khi sidecar chạy (foreground hoặc `make logs`), bạn sẽ thấy:

```text
[collected] 2026-12-02T04:20:00.123Z [WARN] Workflow failed { ... } app=target-app host=... workflowId=...
```

Sidecar cần network `obs-net` (do bước 2 tạo) và target container đang chạy với logging driver `json-file`.

### Bước 5 — Xem kết quả

Terminal 4 — log consumer:

```bash
make -C observability consumer-logs
```

Kỳ vọng:

```text
consumer: received WARN id=... @2026-12-02T04:20:00.123Z app=target-app host=... workflowId=... runId=...
consumer: record ...:
2026-12-02T04:20:00.123Z [WARN] Workflow failed { ... }
consumer: notified WARN 2026-12-02T04:20:00Z: Workflow failed {
```

Kiểm tra document trong OpenSearch:

```bash
curl -s 'http://127.0.0.1:9200/app-logs-*/_count?pretty'
```

Xem trên Dashboards:

1. Mở <http://127.0.0.1:5601>.
2. Vào **Discover**.
3. Chọn index pattern `app-logs-*`.
4. Chọn time range **Last 15 minutes**.

Notification:

- ntfy: mở topic URL đã cấu hình.
- email: kiểm tra hộp thư của `SMTP_TO`.

---

## 5. Cấu hình tham khảo

Các biến chính trong `observability/.env`:

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `NOTIFY_CHANNEL` | `ntfy` | `ntfy` hoặc `email` |
| `NOTIFY_LEVELS` | `WARN,ERROR` | Level được gửi; có thể `WARN`, `ERROR`, hoặc cả hai |
| `NTFY_URL` | rỗng | Bắt buộc khi dùng ntfy; URL đầy đủ của topic |
| `SMTP_HOST` | rỗng | Bắt buộc khi dùng email |
| `SMTP_PORT` | `587` | Port SMTP; dùng STARTTLS nếu server hỗ trợ |
| `SMTP_USERNAME` | rỗng | Tên đăng nhập SMTP; có thể để trống nếu server không auth |
| `SMTP_PASSWORD` | rỗng | App password |
| `SMTP_FROM` | rỗng | Địa chỉ gửi; bắt buộc khi dùng email |
| `SMTP_TO` | rỗng | Địa chỉ nhận, phân tách bằng dấu phẩy |
| `POLL_INTERVAL` | `3s` | Chu kỳ consumer poll OpenSearch |
| `OVERLAP` | `10s` | Khoảng overlap khi query để tránh sót log |
| `MAX_FUTURE_SKEW` | `2m` | Bỏ qua document có timestamp quá xa trong tương lai |
| `PAGE_SIZE` | `100` | Số document mỗi page |

Các biến của target app:

| Biến | Mặc định trong Compose | Ý nghĩa |
|---|---|---|
| `LOG_INTERVAL` | `10s` | Chu kỳ log INFO |
| `WARN_INTERVAL` | `30s` | Chu kỳ log WARN |
| `ERROR_INTERVAL` | `50s` | Chu kỳ log ERROR |

Khi chạy qua `make -C target up`, Makefile mặc định `LOG_INTERVAL=1s`, `WARN_INTERVAL=30s`, `ERROR_INTERVAL=50s`; có thể override trực tiếp trên command line.

---

## 6. Các lệnh hữu ích

### Observability

```bash
make -C observability up            # start OpenSearch + Dashboards + consumer + setup
make -C observability setup         # apply lại index template/index pattern
make -C observability consumer-logs # log consumer
make -C observability logs          # log tất cả service
make -C observability down          # stop, giữ data
make -C observability clean         # stop và xóa volume OpenSearch
```

### Target app

```bash
make -C target up                   # build + start target-app trong Docker
make -C target run                  # chạy local bằng go run, không Docker
make -C target logs                 # docker logs -f target-app
make -C target down                 # stop target-app
```

### Fluent Bit sidecar

```bash
make -C fluent-bit run CONTAINER_ID=target-app PREFIX='Workflow failed'
make -C fluent-bit run CONTAINER_ID=target-app PREFIX='Workflow failed' DETACH=true
make -C fluent-bit logs CONTAINER_ID=target-app
make -C fluent-bit stop CONTAINER_ID=target-app
make -C fluent-bit clean CONTAINER_ID=target-app
```

`run` mặc định foreground (`Ctrl-C` để dừng). `DETACH=true` chạy nền và trả lại
terminal; `logs` follow log của container sidecar (Ctrl-C chỉ ngừng follow).
`clean` dừng sidecar và xóa tail DB trong `fluent-bit/data/`.

Nếu sửa code consumer và cần rebuild image:

```bash
docker compose -f observability/docker-compose.yml up -d --build consumer
```

`make -C observability up` không tự thêm `--build`, nên chỉ dùng nó khi image đã đúng hoặc khi chạy lần đầu.

---

## 7. Dừng và dọn dẹp

Thứ tự nên làm:

```bash
# Sidecar foreground: Ctrl-C
# Sidecar nền (DETACH=true):
make -C fluent-bit stop CONTAINER_ID=target-app
make -C fluent-bit clean CONTAINER_ID=target-app  # nếu muốn xóa tail DB
make -C target down
make -C observability down                       # giữ data OpenSearch
# hoặc xóa sạch data:
make -C observability clean
```

Làm `fluent-bit clean` **trước** `make -C target down`, vì script cần container target còn tồn tại để đọc ID.

---

## 8. Troubleshooting

| Triệu chứng | Kiểm tra |
|---|---|
| OpenSearch không lên, container exit | `sysctl vm.max_map_count`; `docker logs opensearch` |
| Consumer exit ngay | `docker logs consumer`; kiểm tra `.env`, đặc biệt `NTFY_URL` hoặc `SMTP_*` |
| Consumer không có dòng `received` | Consumer không replay lịch sử cũ, chỉ xử lý document quanh thời điểm start (trong cửa sổ `OVERLAP`); chỉnh `WARN_INTERVAL`/`ERROR_INTERVAL` ngắn hơn; kiểm tra `curl 'http://127.0.0.1:9200/app-logs-*/_count?pretty'` |
| Consumer vẫn dùng code cũ | Rebuild: `docker compose -f observability/docker-compose.yml up -d --build consumer` |
| Sidecar báo `container not found` | Chạy `make -C target up` trước; kiểm tra `docker ps` |
| Sidecar báo `network not found: obs-net` | Chạy `make -C observability up` trước, hoặc `docker network create obs-net` |
| Sidecar không thu được record | Target phải đang chạy với driver `json-file`; `PREFIX` phải khớp literal; mặc định chỉ đọc log mới, thử `READ_FROM_HEAD=true` |
| Dashboards chưa có index pattern | `make -C observability setup` |
| Không nhận email | Kiểm tra `NOTIFY_CHANNEL=email`, `SMTP_FROM`, `SMTP_TO`, app password, port 587/STARTTLS; xem log consumer để thấy lỗi SMTP |
| Muốn đổi level gửi | Sửa `NOTIFY_LEVELS` trong `.env`, sau đó `docker compose -f observability/docker-compose.yml up -d consumer` |

---

## 9. Ghi chú kỹ thuật

- Image được pin: OpenSearch `3.10.0`, Dashboards `3.10.0`, Fluent Bit `5.2.1`.
- Consumer khởi tạo watermark tại thời điểm start, nên không replay toàn bộ lịch sử; chỉ có thể xử lý document trong cửa sổ `OVERLAP` quanh lúc start. Đây là chủ đích của POC.
- `OVERLAP` giúp tránh sót document ở biên thời gian; consumer dedupe bằng `_id`.
- Sidecar đọc cả `stdout` và `stderr` của app, rồi tách hai stream sang hai tag riêng trước khi gom multiline: Docker `json-file` ghi mỗi dòng thành một entry, nên một record ở stream còn lại ghi cùng lúc có thể chen vào giữa block.
- Log multiline phải bắt đầu bằng timestamp RFC3339 hoặc `[LEVEL]`; các dòng continuation phải thụt lề, bắt đầu bằng `}` ở cột 0, hoặc là dòng `key:` ở cột 0 (ví dụ `durationMs: 427`).
- Index template nằm tại `observability/opensearch/index-template.json`.
