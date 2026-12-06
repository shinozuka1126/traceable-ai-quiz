package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// quizContract 读取嵌入契约并返回解码后的通用结构。
func quizContract(t *testing.T) map[string]any {
	t.Helper()
	data, err := contract.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err = json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func lookup(document map[string]any, ref string) (any, bool) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, false
	}
	var node any = document
	for _, key := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		key = strings.ReplaceAll(strings.ReplaceAll(key, "~1", "/"), "~0", "~")
		object, ok := node.(map[string]any)
		if !ok {
			return nil, false
		}
		node, ok = object[key]
		if !ok {
			return nil, false
		}
	}
	return node, true
}

// 契约里出现的每一处本地引用都必须能解析，避免规划接口引用到不存在的组件。
func TestContractReferencesResolve(t *testing.T) {
	document := quizContract(t)
	var walk func(node any)
	walk = func(node any) {
		switch typed := node.(type) {
		case map[string]any:
			if ref, ok := typed["$ref"].(string); ok {
				if _, found := lookup(document, ref); !found {
					t.Fatalf("引用断链：%s", ref)
				}
			}
			for _, child := range typed {
				walk(child)
			}
		case []any:
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(document)
}

// 组卷与评测端点目前只有契约、没有实现；这里固定契约必须满足的鉴权与失败响应，
// 待路由实现后由 TestContractAndRoutesBidirectional 与控制器测试接管。
func TestQuizContractDeclaresAuthAndFailures(t *testing.T) {
	document := quizContract(t)
	paths, _ := document["paths"].(map[string]any)
	const prefix = "/api/classes/{class_id}/quiz/"
	declared, operations := 0, 0
	for path, raw := range paths {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		declared++
		for method, rawOperation := range raw.(map[string]any) {
			operations++
			operation := rawOperation.(map[string]any)

			security, _ := operation["security"].([]any)
			if len(security) == 0 {
				t.Fatalf("%s %s 缺少鉴权声明", method, path)
			}
			schemes := map[string]bool{}
			for _, item := range security {
				for name := range item.(map[string]any) {
					schemes[name] = true
				}
			}
			if !schemes["cookieAuth"] || !schemes["bearerAuth"] {
				t.Fatalf("%s %s 未同时声明 cookieAuth 与 bearerAuth", method, path)
			}

			responses, _ := operation["responses"].(map[string]any)
			for _, status := range []string{"401", "403", "422", "503"} {
				response, ok := responses[status]
				if !ok {
					t.Fatalf("%s %s 缺少 %s 响应", method, path, status)
				}
				if ref, isRef := response.(map[string]any)["$ref"].(string); isRef {
					if _, found := lookup(document, ref); !found {
						t.Fatalf("%s %s 的 %s 响应引用断链", method, path, status)
					}
				}
			}

			// 路径模板中的每个占位符都必须有对应的 required 路径参数。
			parameters, _ := operation["parameters"].([]any)
			declaredParams := map[string]map[string]any{}
			for _, rawParameter := range parameters {
				parameter := rawParameter.(map[string]any)
				if ref, isRef := parameter["$ref"].(string); isRef {
					resolved, found := lookup(document, ref)
					if !found {
						t.Fatalf("%s %s 的参数引用断链：%s", method, path, ref)
					}
					parameter = resolved.(map[string]any)
				}
				declaredParams[parameter["name"].(string)] = parameter
			}
			for _, segment := range strings.Split(path, "/") {
				if !strings.HasPrefix(segment, "{") {
					continue
				}
				name := strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}")
				parameter, ok := declaredParams[name]
				if !ok {
					t.Fatalf("%s %s 未声明路径参数 %s", method, path, name)
				}
				if parameter["in"] != "path" || parameter["required"] != true {
					t.Fatalf("%s %s 的路径参数 %s 必须为 path 且 required=true", method, path, name)
				}
			}
		}
	}
	if declared != 24 || operations != 28 {
		t.Fatalf("quiz 契约规模变化：%d 条路径 / %d 个操作，预期 24 / 28", declared, operations)
	}
}
