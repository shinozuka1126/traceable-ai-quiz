// Package contract 提供生成线与质量线共享的结构化契约：Candidate 与
// QualityReport 的 JSON Schema（2020-12）以及统一校验入口。
//
// Schema 的权威副本在 docs/schemas/，由 scripts/sync-openapi.mjs 同步到本包
// 的 schemas/ 目录；npm run api:check 会拦截副本过期，避免契约与实现漂移。
// 这里只固定形状与边界，语义规则（答案是否有来源支持、选项规范化重复、填空
// 标记唯一性、overall 与 checks 的一致性）由质量线判定。
package contract

import (
	"embed"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schemas/*.json
var schemas embed.FS

// Schema 名称与 docs/schemas 下的文件名一致。
const (
	CandidateSchema     = "candidate.schema.json"
	QualityReportSchema = "quality-report.schema.json"
)

// schemaIDs 是 Schema 内部声明的 $id，编译时按同一地址登记资源。
var schemaIDs = map[string]string{
	CandidateSchema:     "https://traceable-ai-quiz.local/schemas/candidate.schema.json",
	QualityReportSchema: "https://traceable-ai-quiz.local/schemas/quality-report.schema.json",
}

var (
	cacheMu sync.Mutex
	cache   = map[string]*jsonschema.Schema{}
)

// Parse 把一份 JSON 文本解码成校验库接受的 Go 值。
func Parse(document []byte) (any, error) {
	var value any
	if err := json.Unmarshal(document, &value); err != nil {
		return nil, fmt.Errorf("不是合法 JSON：%w", err)
	}
	return value, nil
}

// Compile 编译指定名称的 Schema，并对同一名称复用已编译结果。返回的
// *jsonschema.Schema 可并发用于校验。
func Compile(name string) (*jsonschema.Schema, error) {
	id, ok := schemaIDs[name]
	if !ok {
		return nil, fmt.Errorf("未知 Schema：%s", name)
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if schema, ok := cache[name]; ok {
		return schema, nil
	}
	raw, err := schemas.ReadFile("schemas/" + name)
	if err != nil {
		return nil, fmt.Errorf("读取 Schema %s 失败：%w", name, err)
	}
	document, err := Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("Schema %s 无法解析：%w", name, err)
	}
	compiler := jsonschema.NewCompiler()
	if err = compiler.AddResource(id, document); err != nil {
		return nil, fmt.Errorf("登记 Schema %s 失败：%w", name, err)
	}
	schema, err := compiler.Compile(id)
	if err != nil {
		return nil, fmt.Errorf("编译 Schema %s 失败：%w", name, err)
	}
	cache[name] = schema
	return schema, nil
}

// Validate 用指定 Schema 校验一份 JSON 文本，不合规时返回校验错误。
func Validate(name string, document []byte) error {
	schema, err := Compile(name)
	if err != nil {
		return err
	}
	value, err := Parse(document)
	if err != nil {
		return err
	}
	return schema.Validate(value)
}
