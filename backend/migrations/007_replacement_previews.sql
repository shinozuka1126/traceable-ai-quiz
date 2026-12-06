-- 换题预览草稿：教师先看清「旧题 vs 新题 vs 引用原文」，确认后才替换。
-- 草稿保存的是已经通过结构、来源与重点校验的候选，应用时按原样写入，避免二次生成得到不同的题。
CREATE TABLE IF NOT EXISTS question_replacement_previews (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  paper_id varchar(64) NOT NULL,
  item_id varchar(64) NOT NULL,
  focus_point varchar(50) NOT NULL,
  item_revision int NOT NULL,
  payload_json json NOT NULL,
  sources_json json NOT NULL,
  check_json json NOT NULL,
  created_by varchar(64) NOT NULL,
  created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  expires_at datetime(6) NOT NULL,
  PRIMARY KEY (id),
  KEY previews_item (item_id, created_at),
  CONSTRAINT previews_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT previews_paper_fk FOREIGN KEY (paper_id, class_id) REFERENCES question_papers(id, class_id) ON DELETE CASCADE,
  CONSTRAINT previews_item_fk FOREIGN KEY (item_id, class_id) REFERENCES question_items(id, class_id) ON DELETE CASCADE,
  CONSTRAINT previews_creator_fk FOREIGN KEY (created_by) REFERENCES users(id),
  CONSTRAINT previews_revision_check CHECK (item_revision >= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
