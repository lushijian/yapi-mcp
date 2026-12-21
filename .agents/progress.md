# 任务进度

- 目标：为 yapi-mcp 增加与 YApi 网页一致的全局搜索，并让项目列表在不传 groupId 时返回当前用户可见的全部项目。
- 已完成：接入 `/api/project/search?q=...` 全局搜索；新增 `yapi-global-search` MCP 工具；项目列表支持可选 groupId，不传时读取分组并汇总项目；README 已更新。
- 验证：`GOWORK=off go test ./...` 通过；使用独立可写缓存执行 `GOWORK=off go build ./...` 通过；`git diff --check` 通过。
- 上下文快照：本次任务已完成。若继续增强，需先确认是否要扩展 YApi 原生全局搜索之外的接口描述、请求参数和响应体全文过滤。

## 2026-12-21 单实例多账号

- 1.2.0 支持通过 YAPI_ACCOUNTS 或配置文件 accounts 加载账号。多账号调用必须传 account，单账号兼容旧配置。各账号独立登录，首次新增接口使用登录后的 UID。
- 本机 Codex 已将两个 YApi 配置合并为 yapi，更新了可执行文件。已启动的旧进程未中断。
- go test ./...、go test -race ./...、go vet ./...、构建和 git diff --check 通过。同一 stdio 进程中两个账号的只读搜索均成功，写入仅用模拟服务验证。

## 1.3.0 项目账号配置

- 支持通过 YAPI_ENV_FILE 指定账号文件，默认读取工作目录 .env。提供 .env.example，忽略真实 .env，兼容旧配置。
- 已迁移本机 Codex 账号配置并更新程序。单元测试、竞态检测、go vet、构建和两个账号的只读搜索均通过。

## 默认配置路径

- 默认先读可执行文件同目录的 .env，文件不存在时兼容工作目录。Codex 仅保留项目内程序的启动命令。
- 测试、构建、go vet 通过。从带有另一份 .env 的临时目录启动，两个账号的只读搜索均成功。
