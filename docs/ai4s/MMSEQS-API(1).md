# mmseqs-proxy REST API 协议

本文档描述当前代码实现对外提供的 HTTP 接口，以 `src/routes/`、`src/fasta.rs`、`src/runner.rs` 和 `src/uploader.rs` 的现有行为为准。


# Q demo1：

>P30340_1 a.4.5.5 |8.9e-48 |d1r1ta_ |1-98 |24-121 
QDELTAGPCATVHVITVQMAKSGELQAIAPEVAQSLAEFFAVLADPNRLRLLSLLARSELCVGDLAQAIGVSESAVSHQLRSLRNLRLVSYRKQGRHVYYQLQDHHIVALYQNALDHLQECR

# Q demo2：

>B1W582_1 a.121.1.1 |1.8e-40 |d2oi8a2 |1-130 |87-215 
KGMDRVQRSRITQAAEKHKTYAIETAEARGALPLAAQISSVNQLKGSAGYFRMDLGLERTDPYREWYRAADISHAAATAILGAVVAADPAGIAHVLREWARTDPQRYFLIYGTPVPGYHAPEEITGISQEIMADLLTACAALEPDAPATPFADHLADHRDWAGGHPAPPAALHRVLTFWTRLHGVLSLELAGHFAGMGFDPARLYEAEVDALRAPSGRRLLGPAG

## 1. 基础信息

- 默认监听地址：`0.0.0.0:48080`，由 `config.toml` 中的 `[server].bind` 配置。
- 请求体格式：`POST` 接口仅支持 `application/x-www-form-urlencoded`。
- 响应格式：业务响应统一为 `application/json`（JSON 文本按 UTF-8 编码）。
- 服务自身无鉴权；`Config` 中的上传 Token 仅用于服务向外部文件服务上传产物，不是客户端调用凭证。
- 未实现 `multipart/form-data`、JSON 请求体、任务取消、任务删除和 webhook 通知。

### 1.1 端点列表

| 方法     | 路径             | 说明              |
| ------ | -------------- | --------------- |
| `GET`  | `/healthz`     | 健康检查            |
| `POST` | `/ticket/msa`  | 提交 MSA 类任务      |
| `POST` | `/ticket/pair` | 提交 Pair MSA 类任务 |
| `GET`  | `/ticket/{id}` | 查询任务状态与结果       |

### 1.2 HTTP 状态码约定

除 `q` 校验错误使用 `400` 外，所有业务状态结果均返回 HTTP `200`，包括 `ERROR`、`RATELIMIT`、`MAINTENANCE` 和 `UNKNOWN`。非 `200` 状态仅用于以下框架或参数级错误：

| HTTP 状态码 | 场景                    | 响应格式                                                 |
| -------- | --------------------- | ---------------------------------------------------- |
| `200`    | 正常业务响应                | JSON                                                 |
| `400`    | `q` 字段或 FASTA 内容非法    | JSON `{"error":"invalid_parameter","message":"..."}` |
| `415`    | 缺少或错误的 `Content-Type` | 框架纯文本错误                                              |
| `422`    | 缺少必填表单字段或表单反序列化失败     | 框架纯文本错误                                              |

## 2. 健康检查

### `GET /healthz`

仅表示 HTTP 服务进程可响应，不反映队列长度、执行器状态或外部上传服务可用性。

响应：`200 OK`

```json
{
  "status": "ok"
}
```

## 3. 提交任务

### 3.1 公共请求字段

`POST /ticket/msa` 与 `POST /ticket/pair` 使用相同的表单字段：

| 字段      | 类型     | 必填  | 说明                         |
| ------- | ------ | --- | -------------------------- |
| `q`     | string | 是   | FASTA 文本，见第 4 节            |
| `mode`  | string | 否   | 任务模式；省略时按 `env` 处理         |
| `email` | string | 否   | 仅写入任务记录，不做格式校验，也不会出现在查询响应中 |

请求示例：

```bash
curl -sS -X POST 'http://127.0.0.1:8080/ticket/msa' \
  --data-urlencode 'q@./query.fasta' \
  --data-urlencode 'mode=all' \
  --data-urlencode 'email=user@example.com'
```

### 3.2 `POST /ticket/msa`

合法 `mode`：

- `env`
- `all`
- `env-nofilter`
- `nofilter`

省略 `mode` 时默认为 `env`。

### 3.3 `POST /ticket/pair`

合法 `mode`：

- `pairgreedy`
- `paircomplete`
- `pairgreedy-env`
- `paircomplete-env`

注意：`mode` 省略时仍按 `env` 处理，因此会返回 `invalid_mode`；调用 `/ticket/pair` 时必须显式传入合法 `pair*` 模式。

`mode` 区分大小写且不会自动去除空白。

### 3.4 提交响应

#### 新建任务成功

`200 OK`

```json
{
  "id": "2fK9xQ1aBcDeFgHiJkLmNo",
  "status": "PENDING"
}
```

`id` 是由 UUIDv4 转成 base62 的不透明字符串，客户端不应解析其内部结构。


#### 非法模式

`200 OK`

```json
{
  "status": "ERROR",
  "error_code": "invalid_mode",
  "message": "mode 'pairgreedy' is not valid for this endpoint"
}
```

模式与端点不匹配、未知模式或空模式均返回此响应。

#### 队列已满

当前节点任务数已达最大时返回（需平台自行将请求重新发送到其他节点）：

`200 OK`

```json
{
  "status": "RATELIMIT"
}
```

#### 维护模式

满足以下任一条件时进入维护模式：

- `[server].maintenance = true`
- 环境变量 `MAINTENANCE=1`
- `<work_root>/MAINTENANCE` 文件存在

维护模式优先于请求体解析和所有其他校验，返回：

`200 OK`

```json
{
  "status": "MAINTENANCE"
}
```

#### 内部错误

任务目录创建、`q.fasta` 写入或 SQLite 写入失败时返回：

`200 OK`

```json
{
  "status": "ERROR",
  "error_code": "internal",
  "message": "db: ..."
}
```

### 3.5 提交处理顺序

服务按以下顺序处理提交请求：

1. 检查维护模式
2. 解析并校验 `q`
3. 校验 `mode`
4. 查询幂等任务
5. 检查 `PENDING` 队列上限
6. 创建任务并以 `PENDING` 返回

因此，维护模式会先于参数校验生效；非法 FASTA 会先于非法 `mode` 报错；幂等命中会先于限流判断。

## 4. `q` 与 FASTA 规则

`q` 按以下规则解析：

1. 以行首 `>` 开头的行视为序列头，`>` 后的文本作为 header；空 header（单独的 `>`）非法。
2. 头部之前的序列行会被忽略。
3. 序列行中的空白字符会被移除，序列统一转换为大写。
4. 不校验序列字符是否属于特定氨基酸字母表，除空白外的字符都会保留并转大写。
5. 记录数限制为 `1–100` 条。
6. 单条序列长度限制为 `1–4096` 个字符。
7. 总序列长度限制为 `20000` 个字符。
8. 相同 header 的多条记录会按首次出现顺序合并，序列按出现顺序拼接；header 原样保留。
9. 空序列非法。

校验或解析失败时返回 `400 Bad Request`：

```json
{
  "error": "invalid_parameter",
  "message": "q contains no FASTA records"
}
```

常见 `message`：

- `q contains no FASTA records`
- `empty FASTA header`
- `q contains N records (max 100)`
- `record '<header>' has empty sequence`
- `record '<header>' exceeds 4096 aa (len N)`
- `q total length N exceeds 20000 aa`

若请求完全缺少 `q` 字段，则由 `Form` 提取器返回 HTTP `422`，不是上述业务 JSON。

## 5. 查询任务

### `GET /ticket/{id}`

#### `PENDING` / `RUNNING`

`200 OK`

```json
{
  "id": "task-id",
  "status": "RUNNING"
}
```

#### `COMPLETE`

`200 OK`

```json
{
  "id": "task-id",
  "status": "COMPLETE",
  "download_url": "http://10.71.14.91:5000/files/result_xxx.tar.gz",
  "expires_in": 7200,
  "expires_at": 1780014400
}
```

字段说明：

| 字段             | 类型      | 说明             |
| -------------- | ------- | -------------- |
| `download_url` | string  | 外部文件服务返回的下载地址  |
| `expires_in`   | integer | 外部文件服务返回的有效期秒数 |
| `expires_at`   | integer | 过期时间，Unix 秒    |

`expires_in` 和 `expires_at` 以外部上传服务响应为准；配置中的 `[upload].default_expires_in` 仅作为上传请求参数发送给外部服务。

#### `ERROR`

`200 OK`

```json
{
  "id": "task-id",
  "status": "ERROR",
  "error_code": "command_failed",
  "message": "exit code 1",
  "stderr_tail": "..."
}
```

`stderr_tail` 为可选字段，仅命令失败或被杀时可能出现，内容为 `stderr.log` 末尾最多 2048 字节。

#### 未知或已清理任务

`200 OK`

```json
{
  "status": "UNKNOWN"
}
```

任务 ID 不存在、任务已超过保留时间被清理，或数据库查询异常时均返回 `UNKNOWN`。

## 6. 任务状态与生命周期

任务状态：

| 状态         | 说明                         |
| ---------- | -------------------------- |
| `PENDING`  | 已入库，等待执行并发槽位               |
| `RUNNING`  | 已获得并发槽位，执行脚本中              |
| `COMPLETE` | 产物已上传成功，可获取 `download_url` |
| `ERROR`    | 执行、产物校验或上传失败               |

非任务状态：

- `RATELIMIT`：提交被队列上限拒绝，无任务 ID。
- `MAINTENANCE`：服务维护中，无任务 ID。
- `UNKNOWN`：查询不到任务。

补充约定：

- 同一时刻正在执行的任务数由 `[server].max_concurrent_jobs` 控制；超出的任务保持 `PENDING`。
- 服务重启时，`RUNNING` 任务会转为 `ERROR`（`error_code = service_restarted`），`PENDING` 任务会重新入队。
- `COMPLETE` 与 `ERROR` 任务按配置的 TTL 清理（当前部署配置默认为 86400 秒和 3600 秒）；清理后查询返回 `UNKNOWN`，相同请求再次提交会创建新任务。

## 7. 幂等规则

当前接口没有 `Idempotency-Key` 请求头，幂等键由服务端自动生成：

- 使用解析和去重合并后的记录，按首次出现顺序拼接每个记录的 `header + "\n" + sequence + "\n"`。
- 追加 `|` 和 `mode`。
- 对上述内容计算 SHA-256，作为 `idem_key`。

因此：

- 相同 `q` 内容和相同 `mode` 视为同一请求；`email` 不参与幂等键。
- 序列空白、序列大小写差异会在规范化后归一；header 大小写和记录顺序会影响幂等键。
- 命中 `PENDING`、`RUNNING`、`COMPLETE` 历史任务时复用原任务 ID。
- 命中 `ERROR` 任务时不复用，会创建新任务。
- 任务已被清理后再提交，会创建新任务。

## 8. 模式与产物

任务完成后，代理只接受执行脚本产出的协议固定文件，并将它们打包为扁平 tar.gz 上传。

| 端点             | `mode`                                                          | 必须产物                                             | 文件要求                                                            |
| -------------- | --------------------------------------------------------------- | ------------------------------------------------ | --------------------------------------------------------------- |
| `/ticket/msa`  | `env`                                                           | `uniref.a3m`、`bfd.mgnify30.metaeuk30.smag30.a3m` | 两个文件都必须存在且非空                                                    |
| `/ticket/msa`  | `env-nofilter`                                                  | 同上                                               | 两个文件都必须存在且非空                                                    |
| `/ticket/msa`  | `all`                                                           | 同上                                               | `uniref.a3m` 非空；`bfd.mgnify30.metaeuk30.smag30.a3m` 可为 0 字节占位文件 |
| `/ticket/msa`  | `nofilter`                                                      | 同上                                               | `uniref.a3m` 非空；`bfd.mgnify30.metaeuk30.smag30.a3m` 可为 0 字节占位文件 |
| `/ticket/pair` | `pairgreedy`、`paircomplete`、`pairgreedy-env`、`paircomplete-env` | `pair.a3m`                                       | 必须存在且非空                                                         |

产物目录为 `<work_root>/<task_id>/a3m/`。打包后的 `result.tar.gz` 中文件位于归档根目录，不带 `a3m/` 前缀，文件名与上表完全一致。

当前部署说明：`env`、`env-nofilter` 以及 `pair*-env` 模式会触发 `DB_ENV` 路径，但执行脚本暂时将 `DB_ENV` 回退到 UniRef，尚未接入独立 env 数据库。

## 9. 错误码

### 9.1 提交接口错误码

| `error_code`   | HTTP 状态 | 说明                          |
| -------------- | ------- | --------------------------- |
| `invalid_mode` | 200     | `mode` 未知、与端点不匹配或为空         |
| `internal`     | 200     | 创建任务目录、写入 `q.fasta` 或写数据库失败 |

`q` 校验失败使用 HTTP `400` 和顶层字段 `error = invalid_parameter`，不使用 `status`/`error_code` 包装。

### 9.2 任务 `ERROR` 错误码

| `error_code`            | 说明                                      |
| ----------------------- | --------------------------------------- |
| `internal`              | 创建任务输出目录或日志文件失败                         |
| `script_missing`        | 执行时配置的脚本文件不存在                           |
| `command_spawn_failed`  | 无法启动执行脚本                                |
| `command_wait_failed`   | 等待执行脚本退出失败                              |
| `command_failed`        | 脚本以非零退出码结束                              |
| `command_killed`        | 脚本被信号终止                                 |
| `command_timeout`       | 脚本执行超过 `[server].hard_timeout_secs`     |
| `output_missing`        | 必须产物缺失，或要求非空的产物为 0 字节                   |
| `pack_failed`           | 打包 tar.gz 失败                            |
| `output_too_large`      | tar.gz 大小超过 `[server].max_output_bytes` |
| `upload_auth_failed`    | 外部上传服务返回 `401`                          |
| `upload_file_too_large` | 外部上传服务返回 `413`                          |
| `upload_bad_request`    | 外部上传服务返回 `400`                          |
| `upload_failed`         | 网络错误、外部服务 `5xx` 重试耗尽、其他非 2xx 状态或响应解析失败  |
| `service_restarted`     | 服务重启时任务处于 `RUNNING`                     |
| `unknown`               | 任务错误信息缺失或无法解析时的兜底值                      |

## 10. 配置对接口行为的影响

| 配置项                             | 默认示例值          | 接口影响                            |
| ------------------------------- | --------------:| ------------------------------- |
| `server.bind`                   | `0.0.0.0:8080` | 监听地址                            |
| `server.max_concurrent_jobs`    | `1`            | 同时处于 `RUNNING` 的任务数             |
| `server.max_queue_size`         | `50`           | `PENDING` 数量达到该值时返回 `RATELIMIT` |
| `server.hard_timeout_secs`      | `3600`         | 执行超时上限                          |
| `server.max_output_bytes`       | `524288000`    | tar.gz 体积上限（约 500 MiB）          |
| `server.task_complete_ttl_secs` | `86400`        | `COMPLETE` 任务保留时间               |
| `server.task_error_ttl_secs`    | `3600`         | `ERROR` 任务保留时间                  |
| `server.maintenance`            | `false`        | 静态维护开关                          |
| `upload.default_expires_in`     | `7200`         | 上传外部文件服务时携带的有效期参数               |

## 11. 外部上传服务协议（内部依赖）

任务执行并打包完成后，代理会调用外部上传服务：

- 请求：`POST {upload.base_url}/api/upload`
- 请求头：`X-Upload-Token: <upload.api_key>`
- 请求体：`multipart/form-data`
  - `file`：文件名固定为 `result_<task_id>.tar.gz`，Content-Type 为 `application/gzip`
  - `expires_in`：字符串形式的有效期秒数，取 `[upload].default_expires_in`

外部服务需返回 JSON：

```json
{
  "message": "Upload successful",
  "download_url": "http://10.71.14.91:5000/files/result_xxx.tar.gz",
  "expires_in": 7200,
  "expires_at": 1780014400,
  "saved_path": "/optional/path"
}
```

字段要求：

- `message`、`download_url`、`expires_in`、`expires_at` 为反序列化必填字段。
- `saved_path` 可选，当前服务不向客户端返回该字段。
- `401`、`413`、`400` 不重试；网络错误和 `5xx` 会按 `[upload].max_retries` 重试，采用指数退避。

## 12. 调用示例

提交 MSA 任务：

```bash
curl -sS -X POST 'http://127.0.0.1:8080/ticket/msa' \
  --data-urlencode 'q@./query.fasta' \
  --data-urlencode 'mode=all'
```

提交 Pair 任务：

```bash
curl -sS -X POST 'http://127.0.0.1:8080/ticket/pair' \
  --data-urlencode 'q@./query.fasta' \
  --data-urlencode 'mode=pairgreedy'
```

轮询任务：

```bash
curl -sS 'http://127.0.0.1:8080/ticket/<task_id>'
```

健康检查：

```bash
curl -sS 'http://127.0.0.1:8080/healthz'
```
