-- 本班学生按发布版本交卷：每生每卷一份个人答卷。
-- 唯一键保证并发首次提交只有一份写入；answers_hash 用于识别「同内容重试」与「改答」。
CREATE TABLE IF NOT EXISTS practice_submissions (
  id varchar(64) NOT NULL,
  class_id varchar(64) NOT NULL,
  paper_id varchar(64) NOT NULL,
  student_id varchar(64) NOT NULL,
  paper_version int NOT NULL,
  answers_json json NOT NULL,
  answers_hash char(64) NOT NULL,
  submitted_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY practice_submissions_once (paper_id, student_id),
  KEY practice_submissions_student (class_id, student_id, submitted_at),
  CONSTRAINT practice_submissions_class_fk FOREIGN KEY (class_id) REFERENCES classrooms(id) ON DELETE CASCADE,
  CONSTRAINT practice_submissions_paper_fk FOREIGN KEY (paper_id, class_id) REFERENCES question_papers(id, class_id) ON DELETE CASCADE,
  CONSTRAINT practice_submissions_student_fk FOREIGN KEY (student_id) REFERENCES users(id),
  CONSTRAINT practice_submissions_version_check CHECK (paper_version >= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
