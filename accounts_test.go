package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestAccountRouting(t *testing.T) {
	var logins, writes atomic.Int32
	ids := map[string]int{"a": 7, "b": 9}
	// 同一站点使用不同账号，确保 Cookie、UID 和写入目标始终一致。
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		switch r.URL.Path {
		case "/api/user/login", "/ldap":
			logins.Add(1)
			email, _ := body["email"].(string)
			if (email == "b") != (r.URL.Path == "/ldap") {
				t.Error("wrong login path")
			}
			http.SetCookie(w, &http.Cookie{Name: "_yapi_token", Value: email})
			fmt.Fprintf(w, `{"errcode":0,"data":{"uid":%d}}`, ids[email])
		case "/api/interface/add":
			writes.Add(1)
			cookie, err := r.Cookie("_yapi_token")
			if err != nil || cookie.Value != body["title"] || body["uid"] != float64(ids[cookie.Value]) {
				t.Error("wrong account or uid")
			}
			if _, ok := body["account"]; ok {
				t.Error("account forwarded")
			}
			fmt.Fprint(w, `{"errcode":0,"data":{}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer api.Close()
	s := newServer(map[string]YapiConfig{
		"a": {BaseURL: api.URL, Email: "a", Password: "test"},
		"b": {BaseURL: api.URL, Email: "b", Password: "test", LoginPath: "/ldap"},
	})
	create := s.GetTool("yapi-create-interface")
	for _, args := range []map[string]any{nil, {"account": "unknown"}, {"account": 1}} {
		var req mcp.CallToolRequest
		req.Params.Arguments = args
		result, err := create.Handler(context.Background(), req)
		if err != nil || !result.IsError {
			t.Fatal("invalid account accepted")
		}
	}
	var wg sync.WaitGroup
	for range 10 {
		for name := range ids {
			wg.Go(func() {
				var req mcp.CallToolRequest
				req.Params.Arguments = map[string]any{"account": name, "title": name}
				result, err := create.Handler(context.Background(), req)
				if err != nil || result.IsError {
					t.Errorf("create failed: %v %v", result, err)
				}
			})
		}
	}
	wg.Wait()
	if logins.Load() != 2 || writes.Load() != 20 {
		t.Fatalf("logins=%d writes=%d", logins.Load(), writes.Load())
	}
}

func TestDefaultEnvPath(t *testing.T) {
	t.Chdir(t.TempDir())
	exeDir := t.TempDir()
	exe := filepath.Join(exeDir, "yapi-mcp.exe")
	if err := os.WriteFile(".env", []byte("YAPI_ACCOUNT_NAMES=other"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := defaultEnvPath(exe); got != ".env" {
		t.Fatalf("working directory fallback: %s", got)
	}
	local := filepath.Join(exeDir, ".env")
	if err := os.WriteFile(local, []byte("YAPI_ACCOUNT_NAMES=local"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := defaultEnvPath(exe); got != local {
		t.Fatalf("expected executable directory, got %s", got)
	}
}

func TestDotEnvAccounts(t *testing.T) {
	example, err := os.ReadFile(".env.example")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for _, key := range []string{"YAPI_ENV_FILE", "YAPI_ACCOUNT_NAMES", "YAPI_ACCOUNTS"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(".env", example, 0600); err != nil {
		t.Fatal(err)
	}
	accounts, err := loadAccounts()
	if err != nil || len(accounts) != 2 || accounts["maizuo"].LoginPath != "/api/user/login_by_ldap" {
		t.Fatal("example not loaded", err)
	}
	t.Setenv("YAPI_ENV_FILE", "custom.env")
	t.Setenv("YAPI_ACCOUNT_NAMES", "legacy")
	if _, err := loadAccounts(); err == nil {
		t.Fatal("missing explicit file accepted")
	}
	data := `YAPI_ACCOUNT_NAMES=work
YAPI_WORK_BASE_URL=https://example.org
YAPI_WORK_EMAIL=user
YAPI_WORK_PASSWORD='test $value #=123'
`
	if err := os.WriteFile("custom.env", []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	accounts, err = loadAccounts()
	if err != nil || len(accounts) != 1 || accounts["work"].Password != "test $value #=123" {
		t.Fatal("explicit file not loaded", err)
	}
}

func TestSingleAccountDotEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("YAPI_ENV_FILE", ".env")
	t.Setenv("YAPI_PASSWORD", "legacy")
	data := `YAPI_BASE_URL=https://example.org/
YAPI_EMAIL=user
YAPI_LOGIN_PATH=/api/user/login_by_ldap
`
	if err := os.WriteFile(".env", []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	// 缺少密码时不能借用进程里的旧凭据。
	if _, err := loadAccounts(); err == nil {
		t.Fatal("missing password accepted")
	}
	data += "YAPI_PASSWORD='test # $value'\n"
	if err := os.WriteFile(".env", []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	for _, explicit := range []bool{true, false} {
		if !explicit {
			for _, key := range []string{"YAPI_ENV_FILE", "YAPI_ACCOUNT_NAMES", "YAPI_ACCOUNTS"} {
				t.Setenv(key, "")
				if err := os.Unsetenv(key); err != nil {
					t.Fatal(err)
				}
			}
		}
		accounts, err := loadAccounts()
		if err != nil {
			t.Fatal(err)
		}
		want := YapiConfig{BaseURL: "https://example.org", Email: "user", Password: "test # $value", LoginPath: "/api/user/login_by_ldap"}
		if len(accounts) != 1 || accounts["default"] != want {
			t.Fatal("single account not loaded from file")
		}
	}
}

func TestLoadAccountFields(t *testing.T) {
	t.Setenv("YAPI_ACCOUNT_NAMES", "maizuo, sdyxmall")
	t.Setenv("YAPI_ACCOUNTS", "{}")
	t.Setenv("YAPI_PASSWORD", "legacy")
	t.Setenv("YAPI_MAIZUO_BASE_URL", "https://a.example.org/")
	t.Setenv("YAPI_MAIZUO_EMAIL", "a")
	t.Setenv("YAPI_MAIZUO_PASSWORD", "first")
	t.Setenv("YAPI_MAIZUO_LOGIN_PATH", "/ldap")
	t.Setenv("YAPI_SDYXMALL_BASE_URL", "https://b.example.org")
	t.Setenv("YAPI_SDYXMALL_EMAIL", "b")
	t.Setenv("YAPI_SDYXMALL_PASSWORD", "")
	t.Setenv("YAPI_SDYXMALL_LOGIN_PATH", "")
	if _, err := loadAccounts(); err == nil {
		t.Fatal("missing password accepted")
	}
	t.Setenv("YAPI_SDYXMALL_PASSWORD", "second")
	accounts, err := loadAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 2 || accounts["maizuo"] != (YapiConfig{BaseURL: "https://a.example.org", Email: "a", Password: "first", LoginPath: "/ldap"}) || accounts["sdyxmall"] != (YapiConfig{BaseURL: "https://b.example.org", Email: "b", Password: "second"}) {
		t.Fatal("account fields not loaded independently")
	}
	for _, names := range []string{"", "maizuo,", "maizuo,MAIZUO"} {
		t.Setenv("YAPI_ACCOUNT_NAMES", names)
		if _, err := loadAccounts(); err == nil {
			t.Fatal("invalid aliases accepted")
		}
	}
}

func TestLoadAccounts(t *testing.T) {
	t.Setenv("YAPI_ACCOUNT_NAMES", "")
	if err := os.Unsetenv("YAPI_ACCOUNT_NAMES"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("YAPI_ACCOUNTS", "")
	t.Setenv("YAPI_EMAIL", "legacy")
	t.Setenv("YAPI_BASE_URL", "https://example.org/")
	t.Setenv("YAPI_PASSWORD", "test")
	for _, raw := range []string{"", "null", "{}", `{"a":{}}`} {
		t.Setenv("YAPI_ACCOUNTS", raw)
		if _, err := loadAccounts(); err == nil {
			t.Fatal("invalid accounts accepted")
		}
	}
	if err := os.Unsetenv("YAPI_ACCOUNTS"); err != nil {
		t.Fatal(err)
	}
	accounts, err := loadAccounts()
	if err != nil || accounts["default"].BaseURL != "https://example.org" {
		t.Fatal(accounts, err)
	}
	cfg := `{"accounts":{"work":{"baseUrl":"https://example.org","email":"work","password":"test"}}}`
	if err := os.WriteFile("yapi-mcp.config.json", []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	accounts, err = loadAccounts()
	if err != nil || accounts["work"].Email != "work" {
		t.Fatal(accounts, err)
	}
}

func TestSingleAccountRetriesFailedLogin(t *testing.T) {
	var attempts atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/user/login" {
			// 登录失败也可能返回 Cookie，后续调用仍需重新认证。
			if attempts.Add(1) == 1 {
				http.SetCookie(w, &http.Cookie{Name: "_yapi_token", Value: "failed"})
				fmt.Fprint(w, `{"errcode":1}`)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "_yapi_token", Value: "valid"})
			fmt.Fprint(w, `{"errcode":0,"data":{"uid":7}}`)
			return
		}
		if cookie, err := r.Cookie("_yapi_token"); err != nil || cookie.Value != "valid" {
			t.Error("invalid cookie")
		}
		fmt.Fprint(w, `{"errcode":0,"data":{}}`)
	}))
	defer api.Close()
	s := newServer(map[string]YapiConfig{"default": {BaseURL: api.URL, Email: "user", Password: "test"}})
	for _, wantError := range []bool{true, false} {
		var req mcp.CallToolRequest
		req.Params.Arguments = map[string]any{"keyword": "test"}
		result, err := s.GetTool("yapi-global-search").Handler(t.Context(), req)
		if err != nil || result.IsError != wantError {
			t.Fatalf("search: %v %v", result, err)
		}
	}
	if attempts.Load() != 2 {
		t.Fatal("login was not retried")
	}
}
