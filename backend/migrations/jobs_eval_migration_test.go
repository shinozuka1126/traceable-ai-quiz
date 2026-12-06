package migrations

import (
	"context"
	"database/sql"
	"testing"
)

func insertDataset(t *testing.T, db *sql.DB, ctx context.Context, id, classID string) {
	t.Helper()
	mustExec(t, db, ctx, `INSERT INTO eval_datasets(id,class_id,version,split,manifest_hash,source_versions_json,rubric_version)
		VALUES(?,?,?,?,?,?,?)`, id, classID, 1, "development", "manifest-hash", `{}`, "rubric-v1")
}

func insertCase(t *testing.T, db *sql.DB, ctx context.Context, id, classID, datasetID string) {
	t.Helper()
	mustExec(t, db, ctx, `INSERT INTO eval_cases(id,class_id,dataset_id,task_kind,input_json,expected_json)
		VALUES(?,?,?,?,?,?)`, id, classID, datasetID, "qa", `{"question":"问题"}`, `{"answerable":false}`)
}

func insertEvalRun(t *testing.T, db *sql.DB, ctx context.Context, id, classID, datasetID string) {
	t.Helper()
	mustExec(t, db, ctx, `INSERT INTO eval_runs(id,class_id,dataset_id,config_json,config_hash)
		VALUES(?,?,?,?,?)`, id, classID, datasetID, `{"semantic_check":true,"repeat_count":1}`, "config-hash")
}

func insertResult(t *testing.T, db *sql.DB, ctx context.Context, id, classID, runID, caseID string, repeat int) {
	t.Helper()
	mustExec(t, db, ctx, `INSERT INTO eval_results(id,class_id,eval_run_id,case_id,repeat_no)
		VALUES(?,?,?,?,?)`, id, classID, runID, caseID, repeat)
}

// 局部失败修复：005 的表被删除但文件记录仍在时，重跑只补缺失语句，其余按已应用跳过。
func TestJobsEvalPartialRecovery(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)

	mustExec(t, db, ctx, `SET FOREIGN_KEY_CHECKS=0`)
	for _, table := range []string{"eval_results", "audit_events"} {
		mustExec(t, db, ctx, "DROP TABLE IF EXISTS `"+table+"`")
	}
	mustExec(t, db, ctx, `SET FOREIGN_KEY_CHECKS=1`)
	mustExec(t, db, ctx, `DELETE FROM schema_migration_statements WHERE version='005_quiz_jobs_eval_audit.sql' AND statement_index IN (7,10)`)
	mustExec(t, db, ctx, `DELETE FROM schema_migrations WHERE version='005_quiz_jobs_eval_audit.sql'`)

	results := apply(t, db, ctx)
	for _, result := range results {
		if result.Version != "005_quiz_jobs_eval_audit.sql" {
			continue
		}
		if result.Status != "applied" || result.Applied != 2 || result.Skipped != 8 {
			t.Fatalf("005 恢复应执行 2 条、跳过 8 条，实际 status=%s applied=%d skipped=%d",
				result.Status, result.Applied, result.Skipped)
		}
	}
	for _, table := range []string{"eval_results", "audit_events"} {
		if countRows(t, db, ctx, `SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?`, table) != 1 {
			t.Fatalf("表 %s 应被重新建立", table)
		}
	}
	if err := Verify(ctx, db); err != nil {
		t.Fatalf("恢复后应通过迁移就绪校验: %v", err)
	}
}

// 任务、幂等、评测的唯一键与取值约束。
func TestJobsEvalConstraints(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)
	scope := seedQuizBase(t, db, ctx)

	mustExec(t, db, ctx, `INSERT INTO quiz_jobs(id,class_id,kind,business_id) VALUES(?,?,?,?)`,
		"job-1", scope.classA, "generation", "run-a")
	if err := tryExec(db, ctx, `INSERT INTO quiz_jobs(id,class_id,kind,business_id) VALUES(?,?,?,?)`,
		"job-dup", scope.classA, "generation", "run-a"); err == nil {
		t.Fatal("同 kind 与 business_id 的第二个任务必须被唯一键拒绝")
	}

	mustExec(t, db, ctx, `INSERT INTO request_idempotency(class_id,actor_id,operation,idempotency_key,request_hash,status_code)
		VALUES(?,?,?,?,?,?)`, scope.classA, scope.userID, "publish", "key-1", "hash-1", 200)
	if err := tryExec(db, ctx, `INSERT INTO request_idempotency(class_id,actor_id,operation,idempotency_key,request_hash,status_code)
		VALUES(?,?,?,?,?,?)`, scope.classA, scope.userID, "publish", "key-1", "hash-2", 200); err == nil {
		t.Fatal("同班同操作者同操作同幂等键必须被主键拒绝")
	}
	if err := tryExec(db, ctx, `INSERT INTO request_idempotency(class_id,actor_id,operation,idempotency_key,request_hash,status_code)
		VALUES(?,?,?,?,?,?)`, scope.classA, scope.userID, "publish", "key-2", "hash-3", 99); err == nil {
		t.Fatal("非法状态码必须被 CHECK 拒绝")
	}

	mustExec(t, db, ctx, `INSERT INTO quiz_prompt_versions(id,kind,version,body,content_hash,created_by)
		VALUES(?,?,?,?,?,?)`, "prompt-1", "generation", "v1", "提示词正文", "hash-p", scope.userID)
	if err := tryExec(db, ctx, `INSERT INTO quiz_prompt_versions(id,kind,version,body,content_hash,created_by)
		VALUES(?,?,?,?,?,?)`, "prompt-2", "generation", "v1", "另一份正文", "hash-q", scope.userID); err == nil {
		t.Fatal("同 kind 同 version 的第二个提示词版本必须被拒绝")
	}
	mustExec(t, db, ctx, `INSERT INTO quiz_prompt_versions(id,kind,version,body,content_hash,created_by)
		VALUES(?,?,?,?,?,?)`, "prompt-3", "judge", "v1", "判定正文", "hash-r", scope.userID)

	insertDataset(t, db, ctx, "dataset-a", scope.classA)
	insertCase(t, db, ctx, "case-a", scope.classA, "dataset-a")
	insertEvalRun(t, db, ctx, "evalrun-a", scope.classA, "dataset-a")
	insertResult(t, db, ctx, "result-1", scope.classA, "evalrun-a", "case-a", 1)
	if err := tryExec(db, ctx, `INSERT INTO eval_results(id,class_id,eval_run_id,case_id,repeat_no)
		VALUES(?,?,?,?,?)`, "result-dup", scope.classA, "evalrun-a", "case-a", 1); err == nil {
		t.Fatal("同实验同用例同重复序号必须被唯一键拒绝")
	}
	if err := tryExec(db, ctx, `INSERT INTO eval_results(id,class_id,eval_run_id,case_id,repeat_no)
		VALUES(?,?,?,?,?)`, "result-bad", scope.classA, "evalrun-a", "case-a", 4); err == nil {
		t.Fatal("重复序号超过 3 必须被 CHECK 拒绝")
	}

	mustExec(t, db, ctx, `INSERT INTO eval_annotations(id,class_id,result_id,annotator_id,rubric_version,labels_json)
		VALUES(?,?,?,?,?,?)`, "ann-1", scope.classA, "result-1", scope.userID, "rubric-v1", `{}`)
	if err := tryExec(db, ctx, `INSERT INTO eval_annotations(id,class_id,result_id,annotator_id,rubric_version,labels_json)
		VALUES(?,?,?,?,?,?)`, "ann-dup", scope.classA, "result-1", scope.userID, "rubric-v1", `{}`); err == nil {
		t.Fatal("同一标注者对同一结果只能有一份当前标注")
	}

	mustExec(t, db, ctx, `INSERT INTO eval_baselines(id,class_id,source_eval_run_id,version,dataset_hash,thresholds_json,approvals_json)
		VALUES(?,?,?,?,?,?,?)`, "baseline-1", scope.classA, "evalrun-a", 1, "dataset-hash", `{}`, `{}`)
	if err := tryExec(db, ctx, `INSERT INTO eval_baselines(id,class_id,source_eval_run_id,version,dataset_hash,thresholds_json,approvals_json)
		VALUES(?,?,?,?,?,?,?)`, "baseline-dup", scope.classA, "evalrun-a", 1, "dataset-hash", `{}`, `{}`); err == nil {
		t.Fatal("同班同版本号的第二个基线必须被拒绝")
	}

	if err := tryExec(db, ctx, `INSERT INTO eval_datasets(id,class_id,version,split,manifest_hash,source_versions_json,rubric_version)
		VALUES(?,?,?,?,?,?,?)`, "dataset-bad", scope.classA, 1, "validation", "h", `{}`, "r"); err == nil {
		t.Fatal("未知 split 必须被 CHECK 拒绝")
	}
	if err := tryExec(db, ctx, `INSERT INTO eval_cases(id,class_id,dataset_id,task_kind,input_json,expected_json)
		VALUES(?,?,?,?,?,?)`, "case-cross", scope.classB, "dataset-a", "qa", `{}`, `{}`); err == nil {
		t.Fatal("把 A 班评测集挂到 B 班用例必须被组合外键拒绝")
	}
}

// 已应用迁移不可修改：改动 005 的字节后重跑必须失败关闭。
func TestJobsEvalMigrationIsAppendOnly(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)
	if _, err := db.ExecContext(ctx, `UPDATE schema_migrations SET sha256=REPEAT('1',64) WHERE version='005_quiz_jobs_eval_audit.sql'`); err != nil {
		t.Fatal(err)
	}
	_, err := Apply(ctx, db)
	if err == nil {
		t.Fatal("已应用迁移的哈希被改动后必须失败")
	}
}
