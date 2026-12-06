package legacyapp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"traceable-ai-quiz/internal/quiz/httpapi"
)

// 契约结构：只解析一致性检查用得到的字段。
type openAPIDoc struct {
	OpenAPI string `json:"openapi"`
	Info    struct {
		Title string `json:"title"`
	} `json:"info"`
	Paths map[string]map[string]struct {
		Security []map[string][]string `json:"security"`
		Summary  string                `json:"summary"`
		Params   []map[string]any      `json:"parameters"`
	} `json:"paths"`
	Components struct {
		Schemas         map[string]any            `json:"schemas"`
		SecuritySchemes map[string]any            `json:"securitySchemes"`
		Parameters      map[string]map[string]any `json:"parameters"`
	} `json:"components"`
}

// resolveParameter 解析参数里的本地 $ref（`#/components/parameters/<name>`）。
func (doc openAPIDoc) resolveParameter(t *testing.T, raw map[string]any) map[string]any {
	t.Helper()
	ref, ok := raw["$ref"].(string)
	if !ok {
		return raw
	}
	name := strings.TrimPrefix(ref, "#/components/parameters/")
	resolved, ok := doc.Components.Parameters[name]
	if !ok {
		t.Fatalf("契约引用了不存在的参数组件 %s", ref)
	}
	return resolved
}

func loadContract(t *testing.T) openAPIDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "transport", "httpapi", "openapi.json"))
	if err != nil {
		t.Fatalf("读取嵌入契约失败: %v", err)
	}
	var doc openAPIDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("契约无法解析: %v", err)
	}
	return doc
}

// plannedOperations 是已写入契约、尚未实现的操作（任务 1.5 的契约先行）。
// 某操作实现落地后必须从这里删除，并同步下面的 implemented 数量断言；
// 清单与契约不一致、或清单里的操作已被实现，都会让测试失败。
var plannedOperations = map[string]bool{
	"GET /api/classes/{class_id}/quiz/sources":                       true,
	"GET /api/classes/{class_id}/quiz/runs/{run_id}":                 true,
	"POST /api/classes/{class_id}/quiz/runs/{run_id}/cancel":         true,
	"POST /api/classes/{class_id}/quiz/papers/{paper_id}/regenerate": true,
}

// 任务 3.1：实现与契约的操作集合必须双向一致；契约可以先行声明尚未实现的操作，
// 但必须显式登记在 plannedOperations 中，实现后从清单移除。
func TestOpenAPIMatchesRoutes(t *testing.T) {
	app := &App{}
	doc := loadContract(t)
	if !strings.HasPrefix(doc.OpenAPI, "3.1") {
		t.Fatalf("应为 OpenAPI 3.1，实际 %q", doc.OpenAPI)
	}
	implemented := map[string]bool{}
	for _, spec := range app.routes() {
		implemented[spec.Method+" "+spec.Pattern] = true
	}
	// 骨架运维入口不属于基础平台 routes()，但必须在同一份契约中。
	for _, key := range []string{"GET /health", "GET /api/health", "GET /api/healthz", "GET /api/readyz", "GET /api/openapi.json"} {
		implemented[key] = true
	}
	// 组卷处理器独立装配，它的已实现操作同样必须出现在契约里。
	for _, key := range httpapi.Routes() {
		implemented[key] = true
	}
	documented := map[string]bool{}
	for path, operations := range doc.Paths {
		for method := range operations {
			documented[strings.ToUpper(method)+" "+path] = true
		}
	}
	missing, extra, stale := []string{}, []string{}, []string{}
	for key := range implemented {
		if !documented[key] {
			missing = append(missing, key)
		}
	}
	for key := range documented {
		if implemented[key] {
			continue
		}
		if plannedOperations[key] {
			continue
		}
		extra = append(extra, key)
	}
	for key := range plannedOperations {
		if implemented[key] {
			stale = append(stale, key)
			continue
		}
		if !documented[key] {
			stale = append(stale, key)
		}
	}
	if len(missing) > 0 || len(extra) > 0 || len(stale) > 0 {
		t.Fatalf("契约与路由不一致\n  实现有而文档缺: %v\n  文档有而实现无且未登记: %v\n  已实现或已废弃但仍留在清单: %v", missing, extra, stale)
	}
	if len(implemented) != 69 {
		t.Fatalf("操作数量变化时应同步更新本断言：实际 %d 个", len(implemented))
	}
	if len(plannedOperations) != 4 {
		t.Fatalf("计划操作数量变化时应同步更新本断言：实际 %d 个", len(plannedOperations))
	}
}

// 公开运维入口 security 为空；业务操作必须声明 Bearer。
func TestOpenAPISecurityMatchesRoutes(t *testing.T) {
	app := &App{}
	doc := loadContract(t)
	specs := map[string]routeSpec{}
	for _, spec := range app.routes() {
		specs[spec.Method+" "+spec.Pattern] = spec
	}
	for path, operations := range doc.Paths {
		for method, operation := range operations {
			key := strings.ToUpper(method) + " " + path
			spec, ok := specs[key]
			if !ok {
				continue
			}
			if spec.Auth && len(operation.Security) == 0 {
				t.Fatalf("%s 需要鉴权，但契约没有 security", key)
			}
			if !spec.Auth && len(operation.Security) != 0 {
				t.Fatalf("%s 是公开入口，契约不应要求鉴权", key)
			}
		}
	}
}

// 每个路径参数都必须在 parameters 中声明。
func TestOpenAPIPathParametersExist(t *testing.T) {
	doc := loadContract(t)
	for path, operations := range doc.Paths {
		names := []string{}
		for _, segment := range strings.Split(path, "/") {
			if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
				names = append(names, strings.Trim(segment, "{}"))
			}
		}
		if len(names) == 0 {
			continue
		}
		for method, operation := range operations {
			declared := map[string]bool{}
			for _, raw := range operation.Params {
				parameter := doc.resolveParameter(t, raw)
				if name, ok := parameter["name"].(string); ok && parameter["in"] == "path" {
					declared[name] = true
				}
			}
			for _, name := range names {
				if !declared[name] {
					t.Fatalf("%s %s 缺少路径参数 %s 的声明", method, path, name)
				}
			}
		}
	}
}

// docs/openapi.json 与后端嵌入副本必须一致。容器测试只挂载 backend 时跳过源文件比较，
// 由 npm run api:check 在仓库根目录完成同一检查。
func TestOpenAPICopyIsCurrent(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "openapi.json"))
	if os.IsNotExist(err) {
		t.Skip("容器内无 docs/openapi.json，契约副本由 npm run api:check 校验")
	}
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join("..", "..", "transport", "httpapi", "openapi.json")
	embedded, err := os.ReadFile(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(source)) != strings.TrimSpace(string(embedded)) {
		t.Fatalf("嵌入副本与 docs/openapi.json 不一致：运行 npm run api:sync")
	}
}
