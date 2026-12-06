-- 评测标注的乐观并发版本与裁定溯源，对应契约 AnnotationRequest.expected_annotation_version
-- 与 AdjudicationRequest.annotation_ids/reason。
ALTER TABLE eval_annotations ADD COLUMN version int NOT NULL DEFAULT 1 AFTER labels_json;
ALTER TABLE eval_annotations ADD COLUMN annotation_ids_json json NULL AFTER adjudicated;
ALTER TABLE eval_annotations ADD COLUMN reason varchar(1000) NULL AFTER annotation_ids_json;
