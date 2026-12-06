-- 组卷核心表：题卷、题目、来源、题位、尝试、自检与审核。
-- 说明：generation_runs 与 generation_slots 一并放在本文件，因为「尝试」与「题目」都以题位为父实体，
-- 拆到后续迁移会让这两张表在中间态没有可引用的父键；任务 1.7 只补任务队列、幂等、评测与审计。
-- 本文件沿用 000–003 的幂等写法：CREATE TABLE IF NOT EXISTS + 命名约束，迁移器按对象定义复核后跳过。
-- 跨班隔离一律通过 (id, class_id) 组合外键实现：父表提供 UNIQUE KEY，子表同时引用两列，
-- 仅校验单个 ID 不足以阻止把别的班级的题目挂到本题卷。

CREATE TABLE IF NOT EXISTS question_papers (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  title varchar(255) NOT NULL,
  status varchar(16) NOT NULL DEFAULT 'draft',
  version int NOT NULL DEFAULT 1,
  requested_count int NOT NULL,
  published_by varchar(64) NULL,
  published_at datetime(6) NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY question_papers_scope (id, class_id),
  KEY question_papers_class_created (class_id, created_at, id),
  CONSTRAINT question_papers_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT question_papers_published_by_fk FOREIGN KEY (published_by) REFERENCES users(id),
  CONSTRAINT question_papers_status_check CHECK (status IN ('draft','published')),
  CONSTRAINT question_papers_version_check CHECK (version >= 1),
  CONSTRAINT question_papers_count_check CHECK (requested_count BETWEEN 1 AND 30),
  CONSTRAINT question_papers_published_check CHECK (published_at IS NULL OR status = 'published')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS generation_runs (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  created_by varchar(64) NOT NULL,
  paper_id varchar(64) NULL,
  mode varchar(16) NOT NULL DEFAULT 'production',
  status varchar(16) NOT NULL DEFAULT 'queued',
  parameters_json json NOT NULL,
  source_snapshot_json json NOT NULL,
  prompt_version varchar(64) NOT NULL,
  model_config_version varchar(64) NOT NULL,
  requested_count int NOT NULL,
  settled_slots int NOT NULL DEFAULT 0,
  accepted_count int NOT NULL DEFAULT 0,
  rejected_attempts int NOT NULL DEFAULT 0,
  error_code varchar(64) NOT NULL DEFAULT '',
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  started_at datetime(6) NULL,
  finished_at datetime(6) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY generation_runs_scope (id, class_id),
  KEY generation_runs_class_created (class_id, created_at, id),
  KEY generation_runs_paper (paper_id),
  CONSTRAINT generation_runs_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT generation_runs_created_by_fk FOREIGN KEY (created_by) REFERENCES users(id),
  CONSTRAINT generation_runs_paper_fk FOREIGN KEY (paper_id) REFERENCES question_papers(id),
  CONSTRAINT generation_runs_mode_check CHECK (mode IN ('production','evaluation')),
  CONSTRAINT generation_runs_status_check CHECK (status IN ('queued','running','succeeded','partial','failed','cancelled')),
  CONSTRAINT generation_runs_count_check CHECK (requested_count BETWEEN 1 AND 30),
  CONSTRAINT generation_runs_counters_check CHECK (settled_slots >= 0 AND accepted_count >= 0 AND rejected_attempts >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS generation_slots (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  run_id varchar(64) NOT NULL,
  ordinal int NOT NULL,
  type varchar(32) NOT NULL,
  difficulty varchar(16) NOT NULL,
  status varchar(16) NOT NULL DEFAULT 'pending',
  accepted_item_id varchar(64) NULL,
  attempts int NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY generation_slots_scope (id, class_id),
  UNIQUE KEY generation_slots_ordinal (run_id, ordinal),
  CONSTRAINT generation_slots_run_fk FOREIGN KEY (run_id, class_id) REFERENCES generation_runs(id, class_id) ON DELETE CASCADE,
  CONSTRAINT generation_slots_type_check CHECK (type IN ('single_choice','true_false','fill_blank')),
  CONSTRAINT generation_slots_difficulty_check CHECK (difficulty IN ('easy','medium','hard')),
  CONSTRAINT generation_slots_status_check CHECK (status IN ('pending','running','accepted','exhausted','cancelled')),
  CONSTRAINT generation_slots_ordinal_check CHECK (ordinal >= 0),
  CONSTRAINT generation_slots_attempts_check CHECK (attempts BETWEEN 0 AND 3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS generation_attempts (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  slot_id varchar(64) NOT NULL,
  attempt_no int NOT NULL,
  status varchar(16) NOT NULL,
  reason_codes_json json NULL,
  output_hash varchar(64) NOT NULL DEFAULT '',
  restricted_output mediumtext NULL,
  started_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  finished_at datetime(6) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY generation_attempts_scope (id, class_id),
  UNIQUE KEY generation_attempts_no (slot_id, attempt_no),
  CONSTRAINT generation_attempts_slot_fk FOREIGN KEY (slot_id, class_id) REFERENCES generation_slots(id, class_id) ON DELETE CASCADE,
  CONSTRAINT generation_attempts_no_check CHECK (attempt_no BETWEEN 1 AND 3),
  CONSTRAINT generation_attempts_status_check CHECK (status IN ('started','succeeded','failed','unknown'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS question_items (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  run_id varchar(64) NOT NULL,
  slot_id varchar(64) NOT NULL,
  revision int NOT NULL DEFAULT 1,
  type varchar(32) NOT NULL,
  stem varchar(1000) NOT NULL,
  options_json json NOT NULL,
  answer_json json NOT NULL,
  explanation varchar(2000) NULL,
  difficulty varchar(16) NOT NULL,
  knowledge_points_json json NOT NULL,
  review_state varchar(16) NOT NULL DEFAULT 'draft',
  check_state varchar(16) NOT NULL DEFAULT 'pending',
  source_validity varchar(16) NOT NULL DEFAULT 'valid',
  content_hash varchar(64) NOT NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY question_items_scope (id, class_id),
  UNIQUE KEY question_items_slot (slot_id),
  KEY question_items_class_review (class_id, review_state, created_at),
  CONSTRAINT question_items_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT question_items_run_fk FOREIGN KEY (run_id, class_id) REFERENCES generation_runs(id, class_id),
  CONSTRAINT question_items_slot_fk FOREIGN KEY (slot_id, class_id) REFERENCES generation_slots(id, class_id),
  CONSTRAINT question_items_type_check CHECK (type IN ('single_choice','true_false','fill_blank')),
  CONSTRAINT question_items_difficulty_check CHECK (difficulty IN ('easy','medium','hard')),
  CONSTRAINT question_items_revision_check CHECK (revision >= 1),
  CONSTRAINT question_items_review_check CHECK (review_state IN ('draft','approved','rejected')),
  CONSTRAINT question_items_check_state_check CHECK (check_state IN ('pending','pass','fail','inconclusive')),
  CONSTRAINT question_items_validity_check CHECK (source_validity IN ('valid','invalid'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS question_sources (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  item_id varchar(64) NOT NULL,
  item_revision int NOT NULL,
  handout_id varchar(64) NOT NULL,
  generation_id varchar(64) NOT NULL DEFAULT '',
  chunk_id char(36) NOT NULL,
  ordinal int NOT NULL,
  locator_json json NOT NULL,
  char_start int NOT NULL,
  char_end int NOT NULL,
  quote mediumtext NOT NULL,
  content_hash varchar(64) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY question_sources_scope (id, class_id),
  KEY question_sources_item (item_id, item_revision),
  CONSTRAINT question_sources_item_fk FOREIGN KEY (item_id, class_id) REFERENCES question_items(id, class_id) ON DELETE CASCADE,
  CONSTRAINT question_sources_revision_check CHECK (item_revision >= 1),
  CONSTRAINT question_sources_ordinal_check CHECK (ordinal >= 1),
  CONSTRAINT question_sources_range_check CHECK (char_start >= 0 AND char_end > char_start)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS question_checks (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  item_id varchar(64) NULL,
  item_revision int NOT NULL,
  attempt_id varchar(64) NULL,
  overall varchar(16) NOT NULL,
  rule_version varchar(64) NOT NULL,
  judge_version varchar(64) NULL,
  checks_json json NOT NULL,
  duplicate_of varchar(64) NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY question_checks_scope (id, class_id),
  KEY question_checks_item (item_id, item_revision, created_at),
  KEY question_checks_attempt (attempt_id),
  CONSTRAINT question_checks_item_fk FOREIGN KEY (item_id, class_id) REFERENCES question_items(id, class_id) ON DELETE CASCADE,
  CONSTRAINT question_checks_overall_check CHECK (overall IN ('pass','fail','inconclusive')),
  CONSTRAINT question_checks_revision_check CHECK (item_revision >= 1),
  CONSTRAINT question_checks_link_check CHECK (item_id IS NOT NULL OR attempt_id IS NOT NULL)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS question_reviews (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  item_id varchar(64) NOT NULL,
  item_revision int NOT NULL,
  actor_id varchar(64) NOT NULL,
  decision varchar(16) NOT NULL,
  comment varchar(1000) NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY question_reviews_scope (id, class_id),
  KEY question_reviews_item (item_id, item_revision, created_at),
  CONSTRAINT question_reviews_item_fk FOREIGN KEY (item_id, class_id) REFERENCES question_items(id, class_id) ON DELETE CASCADE,
  CONSTRAINT question_reviews_actor_fk FOREIGN KEY (actor_id) REFERENCES users(id),
  CONSTRAINT question_reviews_decision_check CHECK (decision IN ('approve','reject')),
  CONSTRAINT question_reviews_revision_check CHECK (item_revision >= 1),
  CONSTRAINT question_reviews_comment_check CHECK (decision = 'approve' OR comment IS NOT NULL)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS question_paper_items (
  class_id varchar(64) NOT NULL,
  paper_id varchar(64) NOT NULL,
  item_id varchar(64) NOT NULL,
  item_revision int NOT NULL,
  position int NOT NULL,
  published_snapshot_json json NULL,
  PRIMARY KEY (paper_id, position),
  UNIQUE KEY question_paper_items_item (paper_id, item_id),
  KEY question_paper_items_class (class_id),
  CONSTRAINT question_paper_items_paper_fk FOREIGN KEY (paper_id, class_id) REFERENCES question_papers(id, class_id) ON DELETE CASCADE,
  CONSTRAINT question_paper_items_item_fk FOREIGN KEY (item_id, class_id) REFERENCES question_items(id, class_id),
  CONSTRAINT question_paper_items_position_check CHECK (position >= 1),
  CONSTRAINT question_paper_items_revision_check CHECK (item_revision >= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
