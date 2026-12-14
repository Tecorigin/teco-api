# MiniMax H3 V2 与文件上传实现说明

本文面向维护者。视频生成与临时上传是两条独立链路：图片和视频先经上传代理换取 URL，再由浏览器组装生成请求；音频在浏览器编码，不经过上传代理。

## 1. 路由与协议选择

| 网关入口 | 身份来源 | 处理职责 |
| --- | --- | --- |
| `POST /v2/video_generation` | `TokenAuth` | 创建原生 V2 任务 |
| `POST /pg/videos/minimax` | `UserAuth` | 体验页创建同一种 V2 任务 |
| `GET /v2/query/video_generation/{task_id}` | `TokenAuth` | 按用户和公开任务 ID 读取本地状态 |
| `GET /api/task/self` | 登录态 | 体验页读取自己的本地任务 |

[分发中间件](../../middleware/distributor.go)用请求的对外 `model` 选择渠道，V2 提交额外设置 `TaskPlatformMiniMaxV2`。[适配器注册](../../relay/relay_adaptor.go)将该平台映射到 `hailuo.V2TaskAdaptor`。适配器要求 OpenAI 类型渠道，在渠道 Base URL 后拼接原生路径，并使用渠道密钥鉴权；不写死主机或端口。

`Video Generation` 标签只负责体验页模型列表筛选；`minimax-video-v2` 端点模板负责模型广场的协议描述与示例；体验页的 `isMiniMaxH3Model` 按对外模型名识别 `MiniMax-H3` 及 `MiniMax-H3-` 前缀，决定调用哪个提交入口。三者不互相替代，原生 V2 API 也不依赖前端判断。

拆分部署时，纯文本和参考生成通过**不同对外模型名**隔离渠道，两者可映射到相同的上游模型 `MiniMax-H3`。附件影响请求内容与界面默认值，不决定路由；同名注册在两条渠道上不能保证命中匹配模式的上游。

| 对外模型名示例 | 渠道 Base URL 应指向 | 体验页输入 | 基础款默认参数 |
| --- | --- | --- | --- |
| `MiniMax-H3-t2va` | 纯文本服务（QA 称 FL2VA） | 只输入提示词 | `480P`、4 秒、`16:9` |
| `MiniMax-H3-ref2va` | 参考生成服务 | 提示词 + 至少一个参考素材 | `768P`、4 秒、`adaptive` |

表中是体验页基础款的默认值，不是服务端自动补全值。Max 系列最短 5 秒；Lite/NC 的参考模式在体验页不提供 `adaptive`。协议细节见[官方创建文档](https://platform.minimax.io/docs/api-reference/video-generation-v2-create)。

## 2. 生成提交与持久化

调用顺序：`RelayTask → RelayTaskSubmit → ModelMappedHelper → ValidateRequestAndSetAction → 预扣额度 → BuildRequestBody → DoRequest → DoResponse`。V2 在映射**之后**校验原生型号，否则对外别名会被拒绝。适配器按型号限制时长和分辨率，检查响应格式和非空文本，拒绝 `callback_url`；素材编码和更细的组合约束仍由上游处理。

请求 DTO 保留 `content` 和 `extra` 的原始 JSON 结构；`generate_audio` 用指针保留显式 `false`。正式提交重新序列化已校验的请求，不走通用原始请求体透传，也不套用连接测试的参数覆盖。以下是映射后发往上游的数据结构；纯文本模式只含 `text` 项。

```json
{
  "model": "MiniMax-H3",
  "content": [
    {"type": "text", "text": "参考图 1 的场景、视频 1 的镜头运动和音频 1 的节奏"},
    {"type": "image_url", "image_url": {"url": "https://files.example.com/d/image"}, "role": "reference_image"},
    {"type": "video_url", "video_url": {"url": "https://files.example.com/d/video"}, "role": "reference_video"},
    {"type": "audio_url", "audio_url": {"url": "https://files.example.com/d/audio"}, "role": "reference_audio"}
  ],
  "resolution": "768P",
  "duration": 4,
  "ratio": "adaptive"
}
```

体验页默认「全能参考」，素材标记为 `reference_*`，单张图也不转为 `first_frame`。「首尾帧」仅对 H3 开放，首帧和尾帧槽位分别发送 `first_frame` 和 `last_frame`，交换操作改变素材所属槽位；请求使用 `adaptive`，不混入全能参考素材。「视频编辑」和「视频延长」可在体验页选择，与「全能参考」共用素材、参数和提交接口，不发送额外的模式字段，也不调用独立编辑或延长接口。

### 任务 ID 与后台轮询

- `DoResponse` 检查上游 `task_id`，向客户端返回预生成的**网关公开 ID**，并构造本地初始状态。`RelayTask` 成功提交后结算并写入任务，保存平台、`channel_id`、`private_data.upstream_task_id` 和计费上下文。H3 还保存提交时使用的渠道密钥，供多密钥渠道查询复用。提交响应表示受理，不代表已生成。
- 网关按任务关联的渠道配置轮询，用**上游任务 ID**先请求官方 `GET /v2/query/video_generation/{task_id}`。仅当它返回 `404`，才用同一渠道和密钥尝试 QA 兼容路径 `GET /v2/video_generation/{task_id}`。不换主机、端口或渠道，也不重提生成任务；`401`、`429` 等不会触发回退。若修改渠道 Base URL，旧任务也可能被查到不同上游。
- 客户端用**网关公开 ID**读取已保存状态；这是读取后台轮询结果，不是每次都实时向上游查询。体验页内部通过 `/api/task/self` 查看自己的任务。

`ParseTaskResult` 同时接受 `{ "task": {...} }` 和 flat 格式。`queued`／`running` 映射为排队／执行中，`succeeded` 从 `content.url` 提取并保存结果 URL，`failed`／`cancelled` 映射为失败。终态通过 `UpdateWithStatus` 条件更新，只有成功推进状态的一方执行对应结算或退款。返回本地结果时，保持 nested／flat 结构，并把任务 `id` 换成公开 ID。官方只查询最近 7 天的任务，结果链接另有有效期。

官方[单任务查询](https://platform.minimax.io/docs/api-reference/video-generation-v2-query)、[列表查询](https://platform.minimax.io/docs/api-reference/video-generation-v2-list)和[重新生成](https://platform.minimax.io/docs/api-reference/video-generation-v2-regeneration)用途不同。列表和重新生成不是当前网关单任务轮询的回退路径，也不在这里承诺透出对应的网关接口。

## 3. 临时文件上传与参考素材

### 上传代理与信任边界

`UPLOAD_BASE_URL` 可配置以逗号分隔的节点列表，按配置顺序尝试，空项和重复地址忽略。连接错误、超时或上游 `5xx` 才尝试下一节点，每次重新构建请求体；`4xx` 和无效的成功响应不会触发重试。所有节点须使用配置的同一个 `UPLOAD_API_KEY`。上传接口始终原样返回 `download_url`。

`TRANS_BASE_URL=true` 时，V2 适配器在序列化**发往模型的请求**前，仅改写 `content` 中 `image_url`、`video_url` 和 `audio_url` 的 `url`。链接的协议、主机和端口必须匹配 `TRANS_BASE_URL_FROM`，目标取 `UPLOAD_BASE_URL` 中第一个节点的协议和主机（含端口）；路径和查询参数不变。此功能假定上传节点共享存储，不检查目标节点健康状态。模型上游必须能访问改写后的链接。网页体验和原生 V2 API 共用此逻辑，其他来源、文本和 Base64 音频不受影响。

三个入口共用 `forwardVideoReference`。后端从环境读取 `UPLOAD_BASE_URL` 和 `UPLOAD_API_KEY`（见 [`.env.example`](../../.env.example)），校验地址为 HTTP(S)，从 multipart 读取 `file` 并限制读取大小、嗅探文件类型，再用规范文件名和 MIME 类型重建 multipart。请求发送到配置地址的 `POST /api/upload`，通过 `X-Upload-Token` 传递服务端密钥；不转发浏览器或用户的网关令牌。HTTP 客户端超时 120 秒且不跟随重定向。

| 网关上传接口 | 鉴权 | 文件类型和单文件限制 |
| --- | --- | --- |
| `POST /api/files/upload` | 登录会话或用户网关 API Key | JPEG、PNG、WebP：10 MiB；MP4、MOV：50 MiB |
| `POST /api/video/reference-image` | 登录会话 | JPEG、PNG、WebP：10 MiB |
| `POST /api/video/reference-video` | 登录会话 | MP4、MOV：50 MiB |

独立上传弹窗使用 `/api/files/upload`，只展示返回的 URL，不向生成表单添加附件。「参考素材」使用专用图片或视频入口，成功后把 URL 放入当前表单状态。三个入口都接入 `CriticalRateLimit` 中间件。

```json
{"success":true,"data":{"download_url":"https://files.example.com/d/signed","expires_at":1796889600}}
```

代理只回传合法的 HTTP(S) `download_url` 和可选的 Unix 秒时间戳 `expires_at`，不暴露存储路径。链接寿命由上传服务控制，网关不转发 `expires_in`。上传阶段是网关访问上传服务，生成阶段是模型服务访问素材地址，两段网络可达性独立。

### 体验页的混合素材

- 一次可混选，也可分批追加；分别按图片、视频、音频编号。图片等比预览，视频和音频使用浏览器播放控件。预览读取用户选择的本地文件，不消耗签名链接。
- 体验页限制 9 张图片、3 段视频和 3 段音频；WAV、MP3 单文件最多 15 MiB。图片和视频先上传取签名链接；音频不走上传代理，由浏览器编码为 `data:audio/...;base64,...`，作为 `audio_url.url` 随生成请求发送。附件地址和音频内容不写入体验页生成历史。
- MiniMax 还限制素材编码、尺寸、时长及生成请求总大小（官方为 64 MB）。Base64 会膨胀约三分之一；大请求同时受网关 `MAX_REQUEST_BODY_MB`（当前默认 128 MB）和反向代理限制，上传成功不代表生成请求必然能通过。
- 其他视频模型也能选择素材，但上游是否支持取决于渠道协议。混合素材走通用 `content`；不能转发该字段的适配器会在扣费前拒绝，不代表所有视频模型都支持音视频输入。

## 4. 计费

每个**对外模型名**分别配置价格。固定按次定价仍按单次提交收费；按秒使用 `tiered_expr`，例如 `tier("video", vid_s * 0.02)` 表示分组倍率前每秒 0.02 美元。`vid_s` 取请求校验后的 `duration`，用于预扣和提交结算；不加参考视频或参考音频的时长，也不拿轮询响应的 `usage` 或实际输出时长重算。失败任务沿用任务退款机制，不在查询接口另行收费。表达式细节见[计费说明](../../pkg/billingexpr/expr.md)。

## 5. 连接测试与排查

`testMiniMaxVideoV2` 独立于正式生成提交。它从基础款纯文本样例开始，经模型映射和参数覆盖后调用 V2 适配器的 HTTP 发送和响应解析，不走正式任务落库或预扣流程。拿到有效上游 `task_id` 即通过，测试不会轮询该任务。诊断日志中的请求体是映射和覆盖完成后的实际发送内容。

| 现象 | 先检查什么 |
| --- | --- |
| 连接测试报 `need the t2va weights; ... serves ref2va` | 选了纯文本样例却命中参考服务。核对渠道 Base URL、最终 JSON 和 QA 角色；不要靠改时长或硬编码端口解决。参考渠道测试用参数覆盖设置带有效 `reference_image` 的 `content`，以及 `768P`、`4`、`adaptive`。 |
| curl 成功，连接测试失败 | 连接测试默认发送基础款纯文本样例（`480P / 4 / 16:9`），先做模型映射、再做参数覆盖，最后发到配置的 Base URL。搜 `MiniMax Video V2 channel test`，对照 `upstream_request_url`、`upstream_request_body`、`upstream_response_url`、`upstream_status` 和 `upstream_response_body`；再核对渠道代理和鉴权差异。日志不会打印鉴权头，但请求体和响应体可能包含提示词或签名 URL，对外共享前要脱敏。 |
| 提交有 ID，后台查到 404 | 比较上游真实 ID、原渠道地址、密钥和两种 GET 路径。曾实测 QA 在官方路径返回 `404 {"detail":"Not Found"}`，兼容路径返回 `200` 和 `succeeded`。如果两条都失败，检查部署注册的路由、任务是否在该实例创建以及是否过期；不要立即重提。 |
| 页面长时间停在排队 | 核对后台任务更新是否开启（`UPDATE_TASK` 默认开启），以及轮询日志、任务是否超时、任务关联渠道是否被改过。能直接查询上游时，先区分「上游仍在跑」和「网关未更新状态」。 |
| 上传返回 `400`、`413`、`415` | 分别检查 multipart `file` 字段和文件名、单文件及代理大小上限、文件实际格式。改扩展名不等于转码。 |
| 上传返回 `503`、`502` | `503` 优先检查两项环境变量及 Base URL 格式；`502` 排查网关到上传服务的连通性、密钥、超时、重定向和响应中的 `download_url`。不要在浏览器里配置 `UPLOAD_API_KEY`。 |
| 模型未出现在体验页／示例还是聊天格式 | 核对用户分组能否访问该模型、模型标签是否为 `Video Generation`，以及模型编辑是否保存了 `minimax-video-v2` 端点。 |

## 6. 维护入口与回归验证

| 位置 | 职责 |
| --- | --- |
| [V2 请求校验](../../relay/channel/task/hailuo/v2_request.go)、[V2 适配器](../../relay/channel/task/hailuo/v2_adaptor.go) | 请求校验、上游路径、查询回退和结果解析 |
| [任务提交](../../relay/relay_task.go)、[任务记录](../../model/task.go)、[后台轮询](../../service/task_polling.go) | 模型映射、计费、公开／上游 ID、状态更新 |
| [渠道连接测试](../../controller/channel-test.go)、[模型广场 API 示例](../../web/src/features/pricing/components/model-details-api.tsx) | 默认测试请求、诊断日志、curl／Python／JavaScript 示例 |
| [上传代理](../../controller/video_image_upload.go)、[API 路由](../../router/api-router.go)、[视频体验页](../../web/src/features/video-generation/index.tsx)、[体验页请求组装](../../web/src/features/video-generation/api.ts) | 上传鉴权、文件限制、附件预览和生成请求 |

```sh
go test ./relay/channel/task/hailuo -run '^TestMiniMaxV2' -count=1
go test ./controller -run '^Test(ChannelMiniMaxVideoV2|UploadVideoReference)' -count=1
go test ./service -run 'Test.*(Video|TaskPolling)' -count=1
```

这些测试用模拟上游覆盖请求、轮询、计费和文件转发；不替代实际渠道联调。联调时按「先上传一个小文件 → 提交一次 → 保存两个 ID → 验证查询与下载」的顺序检查，避免为排查轮询重复创建付费任务。