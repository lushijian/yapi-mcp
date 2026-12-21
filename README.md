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
| Windows x64 | [yapi-mcp.exe](https://github.com/lushijian/yapi-mcp/releases/latest/download/yapi-mcp.exe) |
| macOS Apple 芯片（M 系列） | [yapi-mcp-macos-arm64](https://github.com/lushijian/yapi-mcp/releases/latest/download/yapi-mcp-macos-arm64) |
| macOS Intel | [yapi-mcp-macos-amd64](https://github.com/lushijian/yapi-mcp/releases/latest/download/yapi-mcp-macos-amd64) |

将 [env.example](https://github.com/lushijian/yapi-mcp/releases/latest/download/env.example) 保存到程序所在目录，改名为 `.env` 并填写账号信息。升级时保留已有的 `.env`。可使用 [SHA256SUMS](https://github.com/lushijian/yapi-mcp/releases/latest/download/SHA256SUMS) 核对下载文件。

macOS 版本未经 Apple 签名公证。下载后在文件所在目录运行 `chmod +x yapi-mcp-macos-arm64`，Intel 机型请替换为对应文件名。将 MCP 客户端的 `command` 设为程序的绝对路径。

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

### 单实例多账号

在项目根目录复制 [`.env.example`](.env.example) 为 `.env`，填入实际地址和登录信息。`.env` 已加入 Git 忽略列表，只提交使用占位符的示例。

```powershell
Copy-Item .env.example .env
```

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

把 `.env` 放在可执行文件旁边，Codex 只需配置启动命令。程序同目录下没有 `.env` 时，才读取工作目录下的 `.env`，方便在项目根目录运行 `go run .`。修改 `.env` 后重启 MCP 服务即可。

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

也可在 MCP 客户端中设置环境变量 `YAPI_ACCOUNTS`，值为上面 `accounts` 内部对象的 JSON 字符串，不含外层 `accounts`。该变量优先于配置文件。多账号模式忽略下方单账号环境变量。

调用 `yapi-list-accounts` 可查看账号别名。配置多个账号时，所有业务工具均需传入 `account`，例如调用 `yapi-get-project` 时传入 `{"account":"maizuo","projectId":123}`。账号缺失或无效时直接报错。每个账号独立登录并复用自己的 Cookie。仅配置一个账号时可省略 `account`。

### 兼容原单账号配置

原单账号使用别名 `default`，环境变量优先于配置文件中的同名字段。

| 环境变量 | 说明 | 必填 |
|---------|------|------|
| `YAPI_BASE_URL` | YAPI 服务器地址 | ✅ |
| `YAPI_EMAIL` | 登录邮箱 | ✅ |
| `YAPI_PASSWORD` | 登录密码 | ✅ |
| `YAPI_LOGIN_PATH` | 登录路径，默认 `/api/user/login` | ❌ |

### LDAP 登录示例

```json
{
  "baseUrl": "http://yapi.maizuo.com",
  "email": "batty",
  "password": "your-password",
  "loginPath": "/api/user/login_by_ldap"
}
```

### 标准登录示例

```json
{
  "baseUrl": "https://yapi.sdyxmall.com",
  "email": "user@example.com",
  "password": "your-password"
}
```

## 单账号 MCP 客户端配置

```json
{
  "mcpServers": {
    "yapi": {
      "command": "go",
      "args": ["run", "github.com/lushijian/yapi-mcp@latest"],
      "env": {
        "YAPI_BASE_URL": "http://your-yapi-server:3000",
        "YAPI_EMAIL": "your-email@example.com",
        "YAPI_PASSWORD": "your-password"
      }
    }
  }
}
```

### LDAP 登录配置

```json
{
  "mcpServers": {
    "yapi": {
      "command": "go",
      "args": ["run", "github.com/lushijian/yapi-mcp@latest"],
      "env": {
        "YAPI_BASE_URL": "http://yapi.maizuo.com",
        "YAPI_EMAIL": "batty",
        "YAPI_PASSWORD": "your-password",
        "YAPI_LOGIN_PATH": "/api/user/login_by_ldap"
      }
    }
  }
}
```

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

在需要发布的提交上创建并推送版本标签，例如 `git tag v1.3.1` 和 `git push origin v1.3.1`。GitHub Actions 收到 `v主版本.次版本.修订号` 标签后运行测试，成功后编译三个版本并上传到 GitHub Releases。普通分支推送不会发布。

## License

MIT
