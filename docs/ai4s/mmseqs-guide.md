MMSEQS-API(1).md这个是后端mmseqs的接口文档。 我要给平台增加一种渠道类型， 就叫MMseqs。 这种渠道的不需要填模型名， 因为请求里不会带模型名。这种渠道健康检查就直接用/healthz。在路由可靠性里如果开了定期渠道测试， 也走/healthz。

1. 用户提交 POST `{prefix}/ticket/msa` ,{prefix} 用来放 token/tier，网关必须支持任意前缀，例如/t/<token>/ticket/msa。该请求主要是application/x-www-form-urlencoded， 也要兼容json。 请求超时6.0s， 响应格式是json。 需要记录userAgent。请求格式参考MMSEQS-API(1).md。 

2. 平台接收到这样的请求后， 按照平台其他类型渠道同样的方式走渠道规则路由和优先级策略， 参考MMSEQS-API(1).md 去掉prefix后转发到各渠道。因为创建任务是异步的， 参考视频生成， 平台要重新生成一个task_id绑定渠道返回的id，也存到任务日志里。 然后在任务日志这里要能看到状态，跟视频任务走同样的逻辑定时轮询。如果某个渠道已经有task在运行了，标记渠道为忙碌中， 新任务优先走其他的MMseqs渠道， 直到所有渠道到有任务了， 就按照规则路由和优先级策略去轮询下发任务。 如果一个渠道创建失败（例如返回RATELIMIT、MAINTENANCE、ERROR等），重试其他渠道（重试次数也跟平台现有逻辑一样）。

3. 接口授权，这个接口需要鉴权， 健全失败返回401+json。要支持4中授权方式：
    a. 路径token ， 具体位置/t/<token>/ticket/msa、/t/<token>/ticket/<id>, 这里的token直接复用平台的API密钥。
    b. X-API-Key，读 X-API-Key，同时接受白名单别名 X-Teco-Key。
    c. HTTP Basic, Authorization: Basic base64。直接通过用户的用户名密码验证。
    d. Bearer, 具体传法：Authorization: Bearer sk-xxxxx

4. 通过post {prefix}/ticket/msa 请求创建任务后， 返回个task_id， 后续通过轮询 get {prefix}/ticket/id 获取任务状态/结果。 如果结果里status是complete， 表示任务完成， 直接把download_url要返回给用户（这个流程也参考现在的视频生成任务）。取消该渠道的忙碌标记。