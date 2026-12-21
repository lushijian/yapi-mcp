package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// 本地构建使用默认版本，发布时由 Git 标签覆盖。
var version = "1.3.0"

// ---- tool helpers ----

func resultJSON(v any) *mcp.CallToolResult {
	text, _ := json.MarshalIndent(v, "", "  ")
	return mcp.NewToolResultText(string(text))
}

func errorResult(msg string) *mcp.CallToolResult {
	return mcp.NewToolResultError(msg)
}

// ---- main ----

func main() {
	accounts, err := loadAccounts()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := server.ServeStdio(newServer(accounts)); err != nil {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}
}

func newServer(accounts map[string]YapiConfig) *server.MCPServer {
	clients := make(map[string]*YapiClient, len(accounts))
	for name, cfg := range accounts {
		clients[name] = NewYapiClient(cfg)
	}
	names := slices.Sorted(maps.Keys(clients))

	buildInfo := "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		buildInfo = info.Main.Version
	}

	s := server.NewMCPServer(
		"yapi-mcp",
		version,
		server.WithInstructions("先用 yapi-list-accounts 查看账号，多账号时按 account 选择账号。支持查询项目、接口列表、接口分类、接口详情，新增和修改接口"),
	)

	// 0. get version
	s.AddTool(mcp.NewTool("yapi-get-version",
		mcp.WithDescription("获取 YAPI MCP Server 版本信息"),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return resultJSON(map[string]any{
			"name":    "yapi-mcp",
			"version": version,
			"build":   buildInfo,
		}), nil
	})

	s.AddTool(mcp.NewTool("yapi-list-accounts",
		mcp.WithDescription("列出可用的 YAPI 账号别名"),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return resultJSON(names), nil
	})

	// 每次调用独立选择账号，避免并发请求互相切换登录身份。
	addTool := func(tool mcp.Tool, handle func(*YapiClient, mcp.CallToolRequest) (*mcp.CallToolResult, error)) {
		opts := []mcp.PropertyOption{mcp.Enum(names...), mcp.Description("YAPI 账号别名")}
		if len(names) > 1 {
			opts = append(opts, mcp.Required())
		}
		mcp.WithString("account", opts...)(&tool)
		s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args := req.GetArguments()
			raw, provided := args["account"]
			name, _ := raw.(string)
			if !provided && len(names) == 1 {
				name = names[0]
			}
			client := clients[name]
			if client == nil {
				return errorResult("请指定有效的 account，可选账号为 " + strings.Join(names, ", ")), nil
			}
			// 写操作会直接转发参数，账号别名仅供 MCP 路由使用。
			delete(args, "account")
			return handle(client, req)
		})
	}

	// 1. get project
	addTool(mcp.NewTool("yapi-get-project",
		mcp.WithDescription("获取 YAPI 项目信息"),
		mcp.WithNumber("projectId",
			mcp.Required(),
			mcp.Description("项目ID"),
		),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		projectID := int(req.GetInt("projectId", 0))
		if projectID <= 0 {
			return errorResult("projectId is required"), nil
		}
		project, err := client.GetProject(projectID)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(project), nil
	})

	// 2. get project list
	addTool(mcp.NewTool("yapi-get-project-list",
		mcp.WithDescription("获取 YAPI 项目列表"),
		mcp.WithNumber("groupId", mcp.Description("项目分组ID，不传则返回当前用户可见的全部项目")),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		groupID := int(req.GetInt("groupId", 0))
		if groupID < 0 {
			return errorResult("groupId must be positive"), nil
		}
		var projects []YapiProject
		var err error
		if groupID > 0 {
			projects, err = client.GetProjectList(groupID)
		} else {
			projects, err = client.GetProjectList()
		}
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(projects), nil
	})

	// 2.1 global search
	addTool(mcp.NewTool("yapi-global-search",
		mcp.WithDescription("调用 YApi 网页端的全局搜索，返回匹配的项目、分组和接口"),
		mcp.WithString("keyword",
			mcp.Required(),
			mcp.Description("搜索关键词，匹配项目名称、分组名称、接口标题或接口路径"),
		),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		keyword, err := req.RequireString("keyword")
		if err != nil || strings.TrimSpace(keyword) == "" {
			return errorResult("keyword is required"), nil
		}
		result, err := client.GlobalSearch(keyword)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(result), nil
	})

	// 3. get categories
	addTool(mcp.NewTool("yapi-get-categories",
		mcp.WithDescription("获取项目的接口分类列表"),
		mcp.WithNumber("projectId",
			mcp.Required(),
			mcp.Description("项目ID"),
		),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		projectID := int(req.GetInt("projectId", 0))
		if projectID <= 0 {
			return errorResult("projectId is required"), nil
		}
		categories, err := client.GetCategories(projectID)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(categories), nil
	})

	// 4. get interfaces by category
	addTool(mcp.NewTool("yapi-get-interfaces-by-category",
		mcp.WithDescription("获取指定分类下的接口列表"),
		mcp.WithNumber("catid",
			mcp.Required(),
			mcp.Description("分类ID"),
		),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		catID := int(req.GetInt("catid", 0))
		if catID <= 0 {
			return errorResult("catid is required"), nil
		}
		category, err := client.GetInterfacesByCategory(catID)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(category), nil
	})

	// 5. get all interfaces by project
	addTool(mcp.NewTool("yapi-get-interfaces",
		mcp.WithDescription("获取项目的所有接口列表"),
		mcp.WithNumber("projectId",
			mcp.Required(),
			mcp.Description("项目ID"),
		),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		projectID := int(req.GetInt("projectId", 0))
		if projectID <= 0 {
			return errorResult("projectId is required"), nil
		}
		ifaces, err := client.GetInterfacesByProject(projectID)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(ifaces), nil
	})

	// 6. get interface detail
	addTool(mcp.NewTool("yapi-get-interface",
		mcp.WithDescription("获取接口详情，支持格式：数字ID"),
		mcp.WithString("id",
			mcp.Required(),
			mcp.Description("接口ID"),
		),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		idStr, err := req.RequireString("id")
		if err != nil {
			return errorResult("id is required"), nil
		}
		var id int
		if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
			return errorResult("id must be a number"), nil
		}
		iface, err := client.GetInterface(id)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(iface), nil
	})

	// 7. create interface
	addTool(mcp.NewTool("yapi-create-interface",
		mcp.WithDescription("新增 YAPI 接口"),
		mcp.WithString("title", mcp.Required(), mcp.Description("接口标题")),
		mcp.WithString("path", mcp.Required(), mcp.Description("接口路径")),
		mcp.WithString("method", mcp.Required(), mcp.Description("请求方法")),
		mcp.WithNumber("catid", mcp.Required(), mcp.Description("分类ID")),
		mcp.WithNumber("project_id", mcp.Required(), mcp.Description("项目ID")),
		mcp.WithString("desc", mcp.Description("接口描述")),
		mcp.WithString("req_body_type", mcp.Description("请求体类型：json/form/text/raw")),
		mcp.WithString("req_body_other", mcp.Description("请求体 JSON Schema 或示例")),
		mcp.WithString("res_body", mcp.Description("响应体 JSON Schema 或示例")),
		mcp.WithString("res_body_type", mcp.Description("响应体类型：json/form/text/raw")),
		mcp.WithBoolean("req_body_is_json_schema", mcp.Description("请求体是否为 JSON Schema")),
		mcp.WithBoolean("res_body_is_json_schema", mcp.Description("响应体是否为 JSON Schema")),
		mcp.WithString("tag", mcp.Description("标签，JSON 数组格式，如 [\"tag1\",\"tag2\"]")),
		mcp.WithString("req_headers", mcp.Description("请求头，JSON 数组格式，如 [{\"name\":\"Content-Type\",\"value\":\"application/json\"}]")),
		mcp.WithString("req_query", mcp.Description("请求参数 Query，JSON 数组格式，如 [{\"name\":\"orderId\",\"required\":\"1\",\"example\":\"123\"}]")),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		// parse JSON string args to native types
		if tag, ok := args["tag"].(string); ok && tag != "" {
			var tags []string
			if json.Unmarshal([]byte(tag), &tags) == nil {
				args["tag"] = tags
			}
		}
		if headers, ok := args["req_headers"].(string); ok && headers != "" {
			var hdrs []any
			if json.Unmarshal([]byte(headers), &hdrs) == nil {
				args["req_headers"] = hdrs
			}
		}
		if query, ok := args["req_query"].(string); ok && query != "" {
			var qs []any
			if json.Unmarshal([]byte(query), &qs) == nil {
				args["req_query"] = qs
			}
		}
		result, err := client.CreateInterface(args)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(result), nil
	})

	// 8. update interface
	addTool(mcp.NewTool("yapi-update-interface",
		mcp.WithDescription("修改 YAPI 接口"),
		mcp.WithNumber("id", mcp.Required(), mcp.Description("接口ID")),
		mcp.WithString("title", mcp.Description("接口标题")),
		mcp.WithString("path", mcp.Description("接口路径")),
		mcp.WithString("method", mcp.Description("请求方法")),
		mcp.WithNumber("catid", mcp.Description("分类ID")),
		mcp.WithNumber("project_id", mcp.Description("项目ID")),
		mcp.WithString("desc", mcp.Description("接口描述")),
		mcp.WithString("req_body_type", mcp.Description("请求体类型：json/form/text/raw")),
		mcp.WithString("req_body_other", mcp.Description("请求体 JSON Schema 或示例")),
		mcp.WithString("res_body", mcp.Description("响应体 JSON Schema 或示例")),
		mcp.WithString("res_body_type", mcp.Description("响应体类型：json/form/text/raw")),
		mcp.WithBoolean("req_body_is_json_schema", mcp.Description("请求体是否为 JSON Schema")),
		mcp.WithBoolean("res_body_is_json_schema", mcp.Description("响应体是否为 JSON Schema")),
		mcp.WithString("tag", mcp.Description("标签，JSON 数组格式")),
		mcp.WithString("req_headers", mcp.Description("请求头，JSON 数组格式")),
		mcp.WithString("req_query", mcp.Description("请求参数 Query，JSON 数组格式")),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		if tag, ok := args["tag"].(string); ok && tag != "" {
			var tags []string
			if json.Unmarshal([]byte(tag), &tags) == nil {
				args["tag"] = tags
			}
		}
		if headers, ok := args["req_headers"].(string); ok && headers != "" {
			var hdrs []any
			if json.Unmarshal([]byte(headers), &hdrs) == nil {
				args["req_headers"] = hdrs
			}
		}
		if query, ok := args["req_query"].(string); ok && query != "" {
			var qs []any
			if json.Unmarshal([]byte(query), &qs) == nil {
				args["req_query"] = qs
			}
		}
		result, err := client.UpdateInterface(args)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(result), nil
	})

	// 9. create category
	addTool(mcp.NewTool("yapi-create-category",
		mcp.WithDescription("新增 YAPI 接口分类"),
		mcp.WithString("name", mcp.Required(), mcp.Description("分类名称")),
		mcp.WithNumber("project_id", mcp.Required(), mcp.Description("项目ID")),
	), func(client *YapiClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		result, err := client.CreateCategory(args)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		return resultJSON(result), nil
	})

	return s
}
