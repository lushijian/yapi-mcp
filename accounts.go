package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	YapiConfig
	Accounts map[string]YapiConfig `json:"accounts"`
}

// Codex 的工作目录随项目变化，优先使用程序旁的配置；go run 仍可从工作目录读取。
func defaultEnvPath(executable string) string {
	path := filepath.Join(filepath.Dir(executable), ".env")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return ".env"
	}
	return path
}

func accountFields() (string, func(string) string, error) {
	path, explicit := os.LookupEnv("YAPI_ENV_FILE")
	if !explicit {
		if names, ok := os.LookupEnv("YAPI_ACCOUNT_NAMES"); ok {
			if names == "" {
				return "", nil, fmt.Errorf("YAPI_ACCOUNT_NAMES 不能为空")
			}
			return names, os.Getenv, nil
		}
		if _, ok := os.LookupEnv("YAPI_ACCOUNTS"); ok {
			return "", nil, nil
		}
		exe, err := os.Executable()
		if err != nil {
			return "", nil, fmt.Errorf("无法定位 YAPI MCP 程序目录: %w", err)
		}
		path = defaultEnvPath(exe)
	}
	// 文件内的账号必须自包含，避免将进程里的密码发送到另一个站点。
	fields, err := godotenv.Read(path)
	if !explicit && os.IsNotExist(err) {
		return "", nil, nil
	}
	if err != nil {
		// 解析错误可能包含整行密码，不直接输出原始错误。
		return "", nil, fmt.Errorf("无法读取 %s，请检查路径、权限和 dotenv 格式", path)
	}
	names, named := fields["YAPI_ACCOUNT_NAMES"]
	if named && strings.TrimSpace(names) == "" {
		return "", nil, fmt.Errorf("%s 中的 YAPI_ACCOUNT_NAMES 不能为空", path)
	}
	if !named {
		// 工作目录可能有其他项目的 .env，只识别包含 YAPI 登录字段的文件。
		_, hasURL := fields["YAPI_BASE_URL"]
		_, hasEmail := fields["YAPI_EMAIL"]
		_, hasPassword := fields["YAPI_PASSWORD"]
		if !hasURL && !hasEmail && !hasPassword {
			if explicit {
				return "", nil, fmt.Errorf("%s 中缺少 YAPI_BASE_URL 或 YAPI_ACCOUNT_NAMES", path)
			}
			return "", nil, nil
		}
	}
	return names, func(key string) string { return fields[key] }, nil
}

func readAccount(getField func(string) string, prefix string) YapiConfig {
	return YapiConfig{
		BaseURL:   getField(prefix + "BASE_URL"),
		Email:     getField(prefix + "EMAIL"),
		Password:  getField(prefix + "PASSWORD"),
		LoginPath: getField(prefix + "LOGIN_PATH"),
	}
}

func loadAccounts() (map[string]YapiConfig, error) {
	var cfg Config
	names, getField, err := accountFields()
	if err != nil {
		return nil, err
	}
	if getField != nil && names == "" {
		cfg.Accounts = map[string]YapiConfig{"default": readAccount(getField, "YAPI_")}
	} else if getField != nil {
		cfg.Accounts = make(map[string]YapiConfig)
		// 环境变量前缀统一大写，避免不同别名意外共用凭据。
		seen := make(map[string]bool)
		for _, item := range strings.Split(names, ",") {
			name := strings.TrimSpace(item)
			prefix := "YAPI_" + strings.ToUpper(name) + "_"
			if name == "" || seen[prefix] {
				return nil, fmt.Errorf("YAPI_ACCOUNT_NAMES 中的账号别名不能为空或重复（忽略大小写）")
			}
			seen[prefix] = true
			cfg.Accounts[name] = readAccount(getField, prefix)
		}
	} else if raw, ok := os.LookupEnv("YAPI_ACCOUNTS"); ok {
		if json.Unmarshal([]byte(raw), &cfg.Accounts) != nil || cfg.Accounts == nil {
			return nil, fmt.Errorf("YAPI_ACCOUNTS 必须是以账号别名为键的 JSON 对象")
		}
	} else {
		home := os.Getenv("HOME")
		if home == "" {
			home = os.Getenv("USERPROFILE")
		}
		for _, path := range []string{"yapi-mcp.config.json", filepath.Join(home, ".yapi-mcp", "config.json")} {
			data, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if json.Unmarshal(data, &cfg) != nil {
				return nil, fmt.Errorf("无法解析配置文件 %s", path)
			}
			break
		}
	}

	// 旧环境变量只覆盖单账号配置，避免把一个站点的密码带到其他站点。
	if cfg.Accounts == nil {
		if v := os.Getenv("YAPI_BASE_URL"); v != "" {
			cfg.BaseURL = v
		}
		if v := os.Getenv("YAPI_EMAIL"); v != "" {
			cfg.Email = v
		}
		if v := os.Getenv("YAPI_PASSWORD"); v != "" {
			cfg.Password = v
		}
		if v := os.Getenv("YAPI_LOGIN_PATH"); v != "" {
			cfg.LoginPath = v
		}
		cfg.Accounts = map[string]YapiConfig{"default": cfg.YapiConfig}
	}
	if len(cfg.Accounts) == 0 {
		return nil, fmt.Errorf("至少配置一个 YAPI 账号")
	}
	for name, account := range cfg.Accounts {
		if name == "" || strings.TrimSpace(name) != name {
			return nil, fmt.Errorf("账号别名不能为空或带首尾空格")
		}
		account.BaseURL = strings.TrimRight(strings.TrimSpace(account.BaseURL), "/")
		if account.BaseURL == "" || strings.TrimSpace(account.Email) == "" || account.Password == "" {
			return nil, fmt.Errorf("账号 %q 需要配置 baseUrl、email 和 password", name)
		}
		cfg.Accounts[name] = account
	}
	return cfg.Accounts, nil
}
