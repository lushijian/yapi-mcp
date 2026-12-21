# yapi-mcp

YAPI 接口管理平台的 MCP (Model Context Protocol) 服务器，Go 实现。支持标准登录和 LDAP 登录。

## 功能特性

- 项目查询、项目列表
- 全局搜索项目、分组和接口
- 接口分类查询、新增分类
- 接口列表、接口详情、新增接口、修改接口
- Cookie 认证，支持标准登录和 LDAP 登录

## 快速开始

### 直接下载

从 [Releases](https://github.com/lushijian/yapi-mcp/releases/latest) 下载适合电脑的版本，无需安装 Go。

| 系统 | 最新版 |
| --- | --- |
| Windows x64 | [yapi-mcp-windows-amd64.zip](https://github.com/lushijian/yapi-mcp/releases/latest/download/yapi-mcp-windows-amd64.zip) |
| macOS Apple 芯片（M 系列） | [yapi-mcp-macos-arm64.zip](https://github.com/lushijian/yapi-mcp/releases/latest/download/yapi-mcp-macos-arm64.zip) |
| macOS Intel | [yapi-mcp-macos-amd64.zip](https://github.com/lushijian/yapi-mcp/releases/latest/download/yapi-mcp-macos-amd64.zip) |

每个 ZIP 包含对应平台的程序、`.env.example` 和 `README.md`。可使用 [SHA256SUMS](https://github.com/lushijian/yapi-mcp/releases/latest/download/SHA256SUMS) 校验压缩包。

1. 解压到固定目录。首次使用时，将 `.env.example` 复制为 `.env`，按下方说明填写账号。升级时保留原有 `.env`。
2. 将 MCP 客户端的 `command` 设为解压后程序的绝对路径。

macOS 版本未经 Apple 签名公证。在 Finder 中按 `Command + Shift + .` 可显示隐藏的 `.env.example`。若解压工具未保留执行权限，在解压目录执行 `chmod +x yapi-mcp-macos-arm64`，Intel 机型请替换为对应文件名。

### go run

```bash
go run github.com/lushijian/yapi-mcp@latest
```

### go install

```bash
go install github.com/lushijian/yapi-mcp@latest
yapi-mcp
```

## 配置

在程序所在目录复制 [`.env.example`](.env.example) 为 `.env`，填入实际地址和登录信息。`.env` 已加入 Git 忽略列表，只提交使用占位符的示例。

```powershell
Copy-Item .env.example .env
```

### 单账号

只使用一个账号时，用以下内容替换 `.env` 中的多账号示例，省略 `YAPI_ACCOUNT_NAMES`。账号别名为 `default`，调用工具时无需传 `account`。

```dotenv
YAPI_BASE_URL=https://yapi.example.org
YAPI_EMAIL=user@example.org
YAPI_PASSWORD='<password>'
# LDAP 登录时取消下一行的注释
# YAPI_LOGIN_PATH=/api/user/login_by_ldap
```

### 多账号

```dotenv
# 账号别名用逗号分隔，字段前缀使用大写别名
YAPI_ACCOUNT_NAMES=maizuo,sdyxmall

# LDAP 登录
YAPI_MAIZUO_BASE_URL=https://ldap.example.org
YAPI_MAIZUO_EMAIL=user-a
YAPI_MAIZUO_PASSWORD='<password-a>'
YAPI_MAIZUO_LOGIN_PATH=/api/user/login_by_ldap

# 标准登录
YAPI_SDYXMALL_BASE_URL=https://yapi.example.org
YAPI_SDYXMALL_EMAIL=user-b@example.org
YAPI_SDYXMALL_PASSWORD='<password-b>'
```

`YAPI_ACCOUNT_NAMES` 用逗号分隔账号别名。新增账号时，在列表中追加别名并填写对应的 `BASE_URL`、`EMAIL` 和 `PASSWORD`。密码建议用单引号包裹，避免 `$` 被当成变量。标准登录默认使用 `/api/user/login`。

### Codex 配置

单账号和多账号使用相同的启动命令。把 `.env` 放在可执行文件旁边，Codex 只需配置启动命令。程序同目录下没有 `.env` 时，才读取工作目录下的 `.env`，方便在项目根目录运行 `go run .`。修改 `.env` 后重启 MCP 服务即可。

```toml
[mcp_servers.yapi]
command = 'E:\goProject\tool\yapi-mcp\yapi-mcp.exe'
```

### 兼容原多账号配置

如果已设置 `YAPI_ENV_FILE`，程序只读取指定文件。否则，进程中的 `YAPI_ACCOUNT_NAMES` 或 `YAPI_ACCOUNTS` 优先于默认查找的 `.env`，最后兼容原 JSON 和单账号配置。

也可以将以下配置保存到工作目录的 `yapi-mcp.config.json` 或用户目录的 `.yapi-mcp/config.json`，工作目录优先。示例使用两个站点，同一站点的多个账号也可以使用不同别名。请妥善保管含密码的配置文件。

```json
{
  "accounts": {
    "maizuo": {
      "baseUrl": "https://ldap.example.org",
      "email": "user-a",
      "password": "<password-a>",
      "loginPath": "/api/user/login_by_ldap"
    },
    "sdyxmall": {
      "baseUrl": "https://yapi.example.org",
      "email": "user-b@example.org",
      "password": "<password-b>"
    }
  }
}
```

也可在 MCP 客户端中设置环境变量 `YAPI_ACCOUNTS`，值为上面 `accounts` 内部对象的 JSON 字符串，不含外层 `accounts`。该变量优先于配置文件。设置了 `YAPI_ACCOUNT_NAMES` 时只使用列出的账号。

调用 `yapi-list-accounts` 可查看账号别名。配置多个账号时，所有业务工具均需传入 `account`，例如调用 `yapi-get-project` 时传入 `{"account":"maizuo","projectId":123}`。账号缺失或无效时直接报错。每个账号独立登录并复用自己的 Cookie。仅配置一个账号时可省略 `account`。

## 支持的工具

| 工具名称 | 功能描述 | 必需参数 |
|---------|---------|---------|
| `yapi-list-accounts` | 列出账号别名 | - |
| `yapi-get-version` | 获取版本信息 | - |
| `yapi-get-project` | 获取项目信息 | `projectId` |
| `yapi-get-project-list` | 获取项目列表，不传分组ID时返回当前用户可见的全部项目 | `groupId`（可选） |
| `yapi-global-search` | 全局搜索项目、分组和接口 | `keyword` |
| `yapi-get-categories` | 获取接口分类列表 | `projectId` |
| `yapi-get-interfaces-by-category` | 获取分类下接口列表 | `catid` |
| `yapi-get-interfaces` | 获取项目所有接口 | `projectId` |
| `yapi-get-interface` | 获取接口详情 | `id` |
| `yapi-create-interface` | 新增接口 | `title`, `path`, `method`, `catid`, `project_id` |
| `yapi-update-interface` | 修改接口 | `id` |
| `yapi-create-category` | 新增分类 | `name`, `project_id` |

## 发布新版本

在需要发布的提交上创建并推送版本标签，例如 `git tag v1.0.1` 和 `git push origin v1.0.1`。GitHub Actions 收到 `v主版本.次版本.修订号` 标签后运行测试，成功后将三个平台的 ZIP 包和 SHA-256 校验文件上传到 GitHub Releases。普通分支推送不会发布。

## License

MIT
