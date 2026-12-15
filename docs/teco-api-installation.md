# TecoApi Docker Compose 安装指南

本指南使用独立的 Docker Compose 配置部署 TecoApi。**用户无需克隆 TecoApi 源码仓库**，只需准备 Docker Compose 文件并启动容器。

## 1. 准备环境

- 一台已安装 Docker Engine 和 Docker Compose 插件的 Linux 服务器。
- 数据库可直接由本指南的 Compose 服务启动，也可以使用已有且容器可访问的 MySQL 或 PostgreSQL 数据库。
- 有权限拉取 TecoApi 镜像。当前示例使用 teco-api 镜像仓库；如仓库要求认证，先登录：

  ```bash
  docker login jfrog.tecorigin.net
  ```

- 服务器 `3000` 端口可访问，或准备按实际端口修改映射。

## 2. 创建部署目录和 Compose 文件

在服务器上创建一个用于部署的目录：

```bash
mkdir -p ~/teco-api
cd ~/teco-api
nano docker-compose.yml
```

在编辑器中新建或打开 `docker-compose.yml`，粘贴以下内容，替换配置项后保存：

```yaml
services:
  teco-api:
    image: jfrog.tecorigin.net/tecotp-docker/qne/new-api:v1.0
    container_name: teco-api
    restart: always
    command: --log-dir /app/logs
    ports:
      - "3000:3000"
    volumes:
      - ./data:/data
      - ./logs:/app/logs
    environment:
      # 本示例使用 Compose 中的 PostgreSQL 服务
      SQL_DSN: "postgresql://teco_user:replace-with-strong-password@postgres:5432/teco_api?sslmode=disable"
      REDIS_CONN_STRING: "redis://redis:6379"
      TZ: "Asia/Shanghai"
      ERROR_LOG_ENABLED: "true"
      BATCH_UPDATE_ENABLED: "true"
      # 多实例部署时配置所有实例一致的随机会话密钥
      # SESSION_SECRET: "replace-with-a-long-random-secret"
      # 使用独立日志数据库时按需配置
      # LOG_SQL_DSN: "clickhouse://default:replace-password@clickhouse:9000/new_api_logs"
      # ClickHouse 日志保留天数；0 或不设置表示不自动按天清理
      # LOG_SQL_CLICKHOUSE_TTL_DAYS: "30"
    depends_on:
      redis:
        condition: service_started
      postgres:
        condition: service_healthy
    networks:
      - teco-api-network
    healthcheck:
      test:
        - CMD-SHELL
        - wget -q -O - http://localhost:3000/api/status | grep -q '"success".*true' || exit 1
      interval: 30s
      timeout: 10s
      retries: 3

  redis:
    image: redis:7-alpine
    container_name: teco-api-redis
    restart: always
    networks:
      - teco-api-network

  postgres:
    image: postgres:15-alpine
    container_name: teco-api-postgres
    restart: always
    environment:
      POSTGRES_USER: teco_user
      POSTGRES_PASSWORD: replace-with-strong-password
      POSTGRES_DB: teco_api
    volumes:
      - postgres_data:/var/lib/postgresql/data
    networks:
      - teco-api-network
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U teco_user -d teco_api"]
      interval: 5s
      timeout: 3s
      retries: 10

networks:
  teco-api-network:
    driver: bridge

volumes:
  postgres_data:
```

### 配置说明

- **镜像：** 使用部署环境有权限拉取的 TecoApi 镜像及已验证版本。示例镜像为私有仓库地址；如果无权访问，请联系管理员获取镜像地址和权限。
- **默认数据库：** 示例通过 `postgres` service 在 Compose 内启动 PostgreSQL，并将数据库数据保存在 `postgres_data` 卷中。请将 `POSTGRES_PASSWORD` 和 `SQL_DSN` 中的密码改为一致的强密码，不要保留示例密码。密码包含 URL 特殊字符时，需在 PostgreSQL DSN 中进行百分号编码。
- **使用已有数据库：** 如果已有容器可访问的 MySQL 或 PostgreSQL，可将 `SQL_DSN` 改为对应连接串，并删除 `teco-api` 的 `depends_on` 中 `postgres` 项、`postgres` service 和 `postgres_data` 卷定义。外部数据库需预先创建数据库和专用账号，并允许容器连接：

  ```yaml
  # 已有 MySQL
  SQL_DSN: "teco_user:replace-password@tcp(10.0.0.10:3306)/teco_api?parseTime=true"

  # 已有 PostgreSQL
  SQL_DSN: "postgresql://teco_user:replace-password@10.0.0.10:5432/teco_api?sslmode=disable"
  ```

- **改用 Compose 内的 MySQL：** 将 `teco-api` 的 `SQL_DSN` 改为 `teco_user:replace-password@tcp(mysql:3306)/teco_api?parseTime=true`，并将 Compose 中的 `postgres` service 替换为以下 service；同时将 `depends_on` 中的 `postgres` 项改为 `mysql` 并设置 `condition: service_healthy`，将 `postgres_data:/var/lib/postgresql/data` 卷替换为 `mysql_data:/var/lib/mysql`，底部卷名改为 `mysql_data`：

  ```yaml
  mysql:
    image: mysql:8.0
    container_name: teco-api-mysql
    restart: always
    environment:
      MYSQL_DATABASE: teco_api
      MYSQL_USER: teco_user
      MYSQL_PASSWORD: replace-password
      MYSQL_ROOT_PASSWORD: replace-with-a-strong-root-password
    volumes:
      - mysql_data:/var/lib/mysql
    networks:
      - teco-api-network
    healthcheck:
      test: ["CMD-SHELL", "mysqladmin ping -h localhost -u root -p$$MYSQL_ROOT_PASSWORD --silent"]
      interval: 5s
      timeout: 3s
      retries: 20
  ```

- **Redis：** Redis 随 Compose 一同启动，只在内部网络提供服务，不映射到宿主机端口。
- **端口：** `"3000:3000"` 表示宿主机 `3000` 端口映射到容器 `3000` 端口。若希望使用宿主机 `3100`，可改为 `"3100:3000"`。
- **持久化：** `./data` 和 `./logs` 位于当前目录下，保存 TecoApi 本地数据和日志；Compose 内数据库的数据保存在对应命名卷中。定期备份数据库及持久化数据。
- **日志数据库：** `LOG_SQL_DSN` 和 `LOG_SQL_CLICKHOUSE_TTL_DAYS` 为可选项。使用 ClickHouse 时需另行准备可从容器访问的日志数据库；该示例不包含 ClickHouse 服务。

> 请按生产安全要求限制 `3000` 端口的访问范围。若由 APISIX 等网关代理访问，可通过主机防火墙仅允许可信入口访问该端口。

## 3. 启动 TecoApi

确认当前目录中已保存 `docker-compose.yml`，并已按选择的数据库方式配置连接信息和凭据。执行：

```bash
docker compose config
docker compose pull
docker compose up -d
```

`docker compose config` 用于检查 YAML 和配置；检查时请勿将包含凭据的输出公开。`docker compose pull` 拉取配置中的镜像，`docker compose up -d` 在后台启动 TecoApi 和 Redis。

## 4. 检查服务并访问

查看容器状态和 TecoApi 日志：

```bash
docker compose ps
docker compose logs --tail=100 teco-api
```

等待健康检查通过后，在服务器本机验证服务：

```bash
curl -i http://127.0.0.1:3000/api/status
```

然后在浏览器访问：

```text
http://<服务器地址>:3000
```

登录后，在 TecoApi 管理界面配置模型渠道和模型，创建用户或 API 令牌，并按需授权模型访问。

## 5. 常用命令

```bash
# 实时查看 TecoApi 日志
docker compose logs -f teco-api

# 重启服务
docker compose restart teco-api

# 停止并移除容器和网络（不会删除 ./data、./logs）
docker compose down
```

升级前备份数据库以及当前目录的 `data`、`logs` 和数据库命名卷。修改 Compose 文件中的镜像版本后，执行：

```bash
docker compose pull
docker compose up -d
docker compose ps
```

## 常见问题

| 现象 | 检查项 |
| --- | --- |
| 镜像拉取失败 | 镜像地址和版本是否正确；是否已登录并具备仓库拉取权限。 |
| TecoApi 启动失败或健康检查未通过 | 执行 `docker compose logs --tail=200 teco-api`，检查启动错误和数据库连接情况。 |
| 数据库连接失败 | 检查 `SQL_DSN`、数据库容器状态、账号密码及网络；使用外部数据库时确认容器能访问对应地址和端口。 |
| Redis 连接失败 | 检查 `teco-api-redis` 容器状态和 `REDIS_CONN_STRING` 是否为 `redis://redis:6379`。 |
| 浏览器无法访问 | 检查容器健康状态、端口映射、服务器防火墙及访问地址中的端口。 |
