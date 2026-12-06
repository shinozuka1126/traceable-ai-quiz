package prompt

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/migrations"
)

// 提示词版本必须用真实 MySQL 验证唯一键与不可变语义。
func promptDB(t *testing.T) (*Store, context.Context) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过提示词版本集成测试")
	}
	ctx := context.Background()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("连接测试数据库失败: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err = db.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS=0`); err != nil {
		t.Fatal(err)
	}
	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE()`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	for _, table := range tables {
		if _, err = db.ExecContext(ctx, "DROP TABLE IF EXISTS `"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS=1`); err != nil {
		t.Fatal(err)
	}
	if _, err = migrations.Apply(ctx, db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO users(id,username,name,password_hash,role) VALUES('u-admin','admin1','管理员','x','admin')`); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	return NewStore(db), ctx
}

func TestEnsureDefaultIsIdempotent(t *testing.T) {
	store, ctx := promptDB(t)
	first, err := store.EnsureDefault(ctx, "u-admin")
	if err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if first.Version != DefaultGenerationVersion || first.ContentHash != Hash(DefaultGenerationBody) {
		t.Fatalf("版本记录不正确: %+v", first)
	}
	second, err := store.EnsureDefault(ctx, "u-admin")
	if err != nil {
		t.Fatalf("重复写入不应失败: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("重复写入应返回同一条记录：%s vs %s", first.ID, second.ID)
	}
	loaded, err := store.Get(ctx, KindGeneration, DefaultGenerationVersion)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Body != DefaultGenerationBody {
		t.Fatalf("正文不一致: %q", loaded.Body)
	}
}

// 同一 (kind, version) 不允许换正文：版本不可变。
func TestEnsureRejectsChangedBody(t *testing.T) {
	store, ctx := promptDB(t)
	if _, err := store.Ensure(ctx, KindGeneration, "v2", "正文 A", "u-admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Ensure(ctx, KindGeneration, "v2", "正文 B", "u-admin"); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("同版本换正文应返回 ErrVersionConflict，实际 %v", err)
	}
	// 同一正文不同版本是允许的（新版本只是新的记录）。
	if _, err := store.Ensure(ctx, KindGeneration, "v3", "正文 A", "u-admin"); err != nil {
		t.Fatalf("新版本应可写入: %v", err)
	}
}

func TestGetMissingVersion(t *testing.T) {
	store, ctx := promptDB(t)
	if _, err := store.Get(ctx, KindGeneration, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("缺失版本应返回 ErrNotFound，实际 %v", err)
	}
}

func TestEnsureValidatesInput(t *testing.T) {
	store, ctx := promptDB(t)
	if _, err := store.Ensure(ctx, "unknown", "v1", "正文", "u-admin"); err == nil {
		t.Fatal("未知类型必须拒绝")
	}
	if _, err := store.Ensure(ctx, KindGeneration, "", "正文", "u-admin"); err == nil {
		t.Fatal("空版本号必须拒绝")
	}
	if _, err := store.Ensure(ctx, KindGeneration, "v9", "", "u-admin"); err == nil {
		t.Fatal("空正文必须拒绝")
	}
}
