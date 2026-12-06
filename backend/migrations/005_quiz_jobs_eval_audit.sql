-- 异步任务、提示词版本、请求幂等、评测与审计表。
-- 与 004 的关系：quiz_jobs 的 business_id 指向 generation_runs / eval_runs 等不同实体，
-- 因此不作外键，只保留 (kind, business_id) 唯一键；跨班一致性由业务层按 class_id 复核。
-- 本文件同样只追加，已应用后任何字节变化都会被迁移器的哈希校验拒绝。

CREATE TABLE IF NOT EXISTS quiz_prompt_versions (
  id varchar(64) NOT NULL,
  kind varchar(32) NOT NULL,
  version varchar(64) NOT NULL,
  body mediumtext NOT NULL,
  content_hash char(64) NOT NULL,
  created_by varchar(64) NOT NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY quiz_prompt_versions_kind_version (kind, version),
  CONSTRAINT quiz_prompt_versions_creator_fk FOREIGN KEY (created_by) REFERENCES users(id),
  CONSTRAINT quiz_prompt_versions_kind_check CHECK (kind IN ('generation','judge'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS quiz_jobs (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  kind varchar(32) NOT NULL,
  business_id varchar(64) NOT NULL,
  status varchar(16) NOT NULL DEFAULT 'queued',
  attempts int NOT NULL DEFAULT 0,
  lease_token varchar(64) NULL,
  lease_until datetime(6) NULL,
  next_attempt_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  last_error varchar(255) NOT NULL DEFAULT '',
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY quiz_jobs_kind_business (kind, business_id),
  KEY quiz_jobs_claim (status, next_attempt_at, lease_until),
  KEY quiz_jobs_class_created (class_id, created_at),
  CONSTRAINT quiz_jobs_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT quiz_jobs_kind_check CHECK (kind IN ('generation','recheck','evaluation')),
  CONSTRAINT quiz_jobs_status_check CHECK (status IN ('queued','running','succeeded','failed','cancelled','paused')),
  CONSTRAINT quiz_jobs_attempts_check CHECK (attempts >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS request_idempotency (
  class_id varchar(64) NOT NULL,
  actor_id varchar(64) NOT NULL,
  operation varchar(64) NOT NULL,
  idempotency_key varchar(128) NOT NULL,
  request_hash char(64) NOT NULL,
  status_code int NOT NULL,
  result_json json NULL,
  business_id varchar(64) NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (class_id, actor_id, operation, idempotency_key),
  KEY request_idempotency_created (class_id, created_at),
  CONSTRAINT request_idempotency_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT request_idempotency_actor_fk FOREIGN KEY (actor_id) REFERENCES users(id),
  CONSTRAINT request_idempotency_status_check CHECK (status_code BETWEEN 100 AND 599)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS eval_datasets (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  version int NOT NULL,
  split varchar(16) NOT NULL,
  manifest_hash char(64) NOT NULL,
  source_versions_json json NOT NULL,
  rubric_version varchar(64) NOT NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY eval_datasets_scope (id, class_id),
  UNIQUE KEY eval_datasets_version (class_id, id, version),
  KEY eval_datasets_class_created (class_id, created_at),
  CONSTRAINT eval_datasets_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT eval_datasets_split_check CHECK (split IN ('development','holdout')),
  CONSTRAINT eval_datasets_version_check CHECK (version >= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS eval_cases (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  dataset_id varchar(64) NOT NULL,
  task_kind varchar(32) NOT NULL,
  input_json json NOT NULL,
  expected_json json NOT NULL,
  topic_labels_json json NULL,
  source_refs_json json NULL,
  PRIMARY KEY (id),
  UNIQUE KEY eval_cases_scope (id, class_id),
  UNIQUE KEY eval_cases_dataset_case (dataset_id, id),
  CONSTRAINT eval_cases_dataset_fk FOREIGN KEY (dataset_id, class_id) REFERENCES eval_datasets(id, class_id) ON DELETE CASCADE,
  CONSTRAINT eval_cases_task_check CHECK (task_kind IN ('qa','generation'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS eval_runs (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  dataset_id varchar(64) NOT NULL,
  config_json json NOT NULL,
  config_hash char(64) NOT NULL,
  baseline_id varchar(64) NULL,
  status varchar(24) NOT NULL DEFAULT 'queued',
  gate_status varchar(16) NULL,
  metrics_json json NULL,
  report_json json NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  started_at datetime(6) NULL,
  finished_at datetime(6) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY eval_runs_scope (id, class_id),
  KEY eval_runs_class_created (class_id, created_at, id),
  CONSTRAINT eval_runs_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT eval_runs_dataset_fk FOREIGN KEY (dataset_id, class_id) REFERENCES eval_datasets(id, class_id),
  CONSTRAINT eval_runs_status_check CHECK (status IN ('queued','running','awaiting_annotation','completed','failed','cancelled')),
  CONSTRAINT eval_runs_gate_check CHECK (gate_status IS NULL OR gate_status IN ('passed','failed','blocked'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS eval_results (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  eval_run_id varchar(64) NOT NULL,
  case_id varchar(64) NOT NULL,
  repeat_no int NOT NULL,
  output_ref varchar(255) NOT NULL DEFAULT '',
  metrics_json json NULL,
  status varchar(16) NOT NULL DEFAULT 'succeeded',
  PRIMARY KEY (id),
  UNIQUE KEY eval_results_scope (id, class_id),
  UNIQUE KEY eval_results_repeat (eval_run_id, case_id, repeat_no),
  CONSTRAINT eval_results_run_fk FOREIGN KEY (eval_run_id, class_id) REFERENCES eval_runs(id, class_id) ON DELETE CASCADE,
  CONSTRAINT eval_results_case_fk FOREIGN KEY (case_id, class_id) REFERENCES eval_cases(id, class_id),
  CONSTRAINT eval_results_repeat_check CHECK (repeat_no BETWEEN 1 AND 3),
  CONSTRAINT eval_results_status_check CHECK (status IN ('succeeded','failed','invalid'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS eval_annotations (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  result_id varchar(64) NOT NULL,
  annotator_id varchar(64) NOT NULL,
  rubric_version varchar(64) NOT NULL,
  labels_json json NOT NULL,
  adjudicated tinyint(1) NOT NULL DEFAULT 0,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY eval_annotations_scope (id, class_id),
  UNIQUE KEY eval_annotations_annotator (result_id, annotator_id),
  CONSTRAINT eval_annotations_result_fk FOREIGN KEY (result_id, class_id) REFERENCES eval_results(id, class_id) ON DELETE CASCADE,
  CONSTRAINT eval_annotations_annotator_fk FOREIGN KEY (annotator_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS eval_baselines (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  source_eval_run_id varchar(64) NOT NULL,
  version int NOT NULL,
  dataset_hash char(64) NOT NULL,
  thresholds_json json NOT NULL,
  approvals_json json NOT NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY eval_baselines_scope (id, class_id),
  UNIQUE KEY eval_baselines_version (class_id, version),
  CONSTRAINT eval_baselines_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT eval_baselines_run_fk FOREIGN KEY (source_eval_run_id) REFERENCES eval_runs(id),
  CONSTRAINT eval_baselines_version_check CHECK (version >= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS audit_events (
  id varchar(64) NOT NULL,
  class_id varchar(64) NULL,
  actor_id varchar(64) NULL,
  action varchar(64) NOT NULL,
  resource_type varchar(32) NOT NULL,
  resource_id varchar(64) NOT NULL DEFAULT '',
  revision int NULL,
  request_id varchar(64) NOT NULL DEFAULT '',
  metadata_json json NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  KEY audit_events_class_created (class_id, created_at),
  KEY audit_events_actor_created (actor_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
