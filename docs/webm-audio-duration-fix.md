# WebM 音频时长解析修复

## 问题

使用 `asr_s` 按输入音频秒数计费时，旧版网关会在转发前拒绝 WebM 请求，返回 `count_token_failed`：

```text
get input audio duration for billing: webm duration parsing requires full EBML parser (consider using ffprobe for webm files)
```

旧版能把 `audio/webm` 路由到时长解析，但 WebM 分支只是占位实现，不会返回时长，也不会实际调用 `ffprobe`。这不表示上传的音频损坏。开启 token 统计时，普通 multipart 转录和翻译也调用同一个时长解析入口。

## 修复

[共用时长入口](../common/audio.go) 现在调用[纯 Go WebM 解析器](../common/audio_webm.go)：

- 容器有 `Duration` 时，结合 `TimestampScale` 直接换算成秒，不扫描后续音频块。
- 没有 `Duration` 时，读取音频块时间戳与可用的块时长。对 WebM/Opus，可从包头计算时长，也支持 Xiph、固定大小和 EBML 三种多包块封装；无需解码成 PCM。
- 仍无法确定时长时返回错误，不按 0 秒计费。例如，没有容器时长、也没有可用块时长的 WebM/Vorbis 仍不支持。

改动不改变 `asr_s` 计费公式，不新增 Go 依赖，也不需要安装 `ffprobe` 或 `ffmpeg`。

## 验证与部署

[回归测试](../common/audio_webm_test.go) 使用了实际的 [ASR 样本](../test/asr_zh_test_sample.webm)。它是没有 `Duration` 的 WebM/Opus，解析结果为 **4.202438 秒**。测试还覆盖容器时长直读、三种多包块格式和截断数据。

```sh
go test ./common ./service -run '^(TestGetWebMDuration.*|TestBuildTieredTokenParamsASRSeconds)$' -count=1
```

部署时从包含修复的提交重新构建并替换服务实例。只重启旧二进制，或在旧镜像里安装 FFmpeg，都不会消除这个占位实现的报错。更新后可用同一样本向启用了 `asr_s` 的模型发起请求，确认网关不再因解析时长而拒绝请求。