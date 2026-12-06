package readiness

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func healthyMySQL(context.Context) error      { return nil }
func healthyMigrations(context.Context) error { return nil }

func testChecker(ping, verify func(context.Context) error, qdrantURL string) *Checker {
	return &Checker{
		ping: ping, verify: verify, qdrantURL: qdrantURL,
		http: &http.Client{Timeout: perCheckBudget},
	}
}

// 知识库关闭时 readiness.New 仍不接收任何开关；只要基础平台已配置，
// 三项检查必须全部出现且全部为 ok 才就绪。
func TestReadyChecksQdrantWithoutKnowledgeFlag(t *testing.T) {
	qdrant := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			t.Fatalf("unexpected qdrant path %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer qdrant.Close()

	checks, ready := testChecker(healthyMySQL, healthyMigrations, qdrant.URL).Ready(context.Background())
	if !ready {
		t.Fatalf("expected ready, checks=%v", checks)
	}
	for _, name := range []string{"mysql", "migrations", "qdrant"} {
		if checks[name] != "ok" {
			t.Fatalf("check %s=%q, want ok; checks=%v", name, checks[name], checks)
		}
	}
}

func TestReadyQdrantFailures(t *testing.T) {
	t.Run("unreachable", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		url := server.URL
		server.Close()

		checks, ready := testChecker(healthyMySQL, healthyMigrations, url).Ready(context.Background())
		if ready {
			t.Fatalf("expected not ready, checks=%v", checks)
		}
		if checks["qdrant"] != "unavailable" {
			t.Fatalf("qdrant=%q, want unavailable; checks=%v", checks["qdrant"], checks)
		}
		if checks["mysql"] != "ok" || checks["migrations"] != "ok" {
			t.Fatalf("mysql/migrations should stay ok; checks=%v", checks)
		}
	})

	t.Run("non_200", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer server.Close()

		checks, ready := testChecker(healthyMySQL, healthyMigrations, server.URL).Ready(context.Background())
		if ready || checks["qdrant"] != "unavailable_503" {
			t.Fatalf("expected qdrant unavailable_503 and not ready; checks=%v ready=%v", checks, ready)
		}
	})

	t.Run("not_configured", func(t *testing.T) {
		checks, ready := testChecker(healthyMySQL, healthyMigrations, "").Ready(context.Background())
		if ready || checks["qdrant"] != "not_configured" {
			t.Fatalf("expected qdrant not_configured and not ready; checks=%v ready=%v", checks, ready)
		}
	})
}

func TestReadyStillChecksQdrantWhenMySQLUnavailable(t *testing.T) {
	qdrant := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer qdrant.Close()

	ping := func(context.Context) error { return errors.New("mysql down") }
	verify := func(context.Context) error { return errors.New("migrations unreadable") }
	checks, ready := testChecker(ping, verify, qdrant.URL).Ready(context.Background())
	if ready {
		t.Fatalf("expected not ready, checks=%v", checks)
	}
	if checks["mysql"] != "unavailable" || checks["migrations"] != "not_ready" || checks["qdrant"] != "ok" {
		t.Fatalf("unexpected checks: %v", checks)
	}
}

func TestReadyNotConfigured(t *testing.T) {
	checks, ready := New(nil, "http://qdrant:6333", "").Ready(context.Background())
	if ready {
		t.Fatalf("expected not ready, checks=%v", checks)
	}
	if checks["mysql"] != "not_configured" || checks["migrations"] != "not_configured" || checks["qdrant"] != "not_configured" {
		t.Fatalf("unexpected checks: %v", checks)
	}
}

// 三个检查共享 2 秒总预算：前两项各耗时 900ms 时，第三项只能使用剩余时间，
// 不能让探针超过总预算继续等待。
func TestReadyTotalBudget(t *testing.T) {
	slow := func(context.Context) error {
		time.Sleep(900 * time.Millisecond)
		return nil
	}
	qdrant := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer qdrant.Close()

	started := time.Now()
	checks, ready := testChecker(slow, slow, qdrant.URL).Ready(context.Background())
	elapsed := time.Since(started)
	if ready {
		t.Fatalf("expected not ready, checks=%v", checks)
	}
	if checks["qdrant"] != "unavailable" {
		t.Fatalf("qdrant=%q, want unavailable; checks=%v", checks["qdrant"], checks)
	}
	if elapsed > 2250*time.Millisecond {
		t.Fatalf("ready probe took %s, want <= 2250ms", elapsed)
	}
}

func TestReadyDuringShutdown(t *testing.T) {
	checker := testChecker(healthyMySQL, healthyMigrations, "")
	checker.BeginShutdown()
	checks, ready := checker.Ready(context.Background())
	if ready || checks["lifecycle"] != "shutting_down" {
		t.Fatalf("expected shutting_down and not ready; checks=%v ready=%v", checks, ready)
	}
}
