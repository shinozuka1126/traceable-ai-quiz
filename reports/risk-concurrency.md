# 高风险一：并发（交卷唯一性）

- 手段：脚本
- 命令：`node scripts/risk-concurrency.mjs`
- 证据：`reports/risk-concurrency.log`

## 查了什么

同一学生对同一份已发布试卷并发提交：

1. 10 路**完全相同**的答卷同时 PUT `/api/classes/{class_id}/practice/papers/{paper_id}/my-submission`。
2. 另一学生用 8 种不同选项组合并发提交。

## 判据

- 同内容并发：恰好 1 次 201、其余 200（同一回执），数据库只有 1 行。
- 不同内容并发：恰好 1 次 201、其余 409，且只有 1 行，不得出现 5xx。

## 结果

```text
PASS 10 路并发恰好一次 201 | 201=1 200=9 other=0
PASS 其余请求返回同一回执 | 200=9 other=0
PASS 数据库只有一行答卷 | rows=1
PASS 不同答案并发无 5xx | {"201":1,"409":7}
PASS 不同答案并发只创建一份 | {"201":1,"409":7}
PASS 第二个学生也只有一行 | rows=1
```

数据库直查：

```bash
docker compose --profile platform exec -T mysql sh -c \
  'mysql -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" -N \
   -e "SELECT COUNT(*) FROM practice_submissions WHERE paper_id='\''<paper_id>'\'' AND student_id=(SELECT id FROM users WHERE username='\''<student>'\'')"'
```

## 结论

唯一键 `UNIQUE(paper_id, student_id)` + 冲突后比对 `answers_hash` 的路径成立：并发首次提交只落一行，重试返回原回执，改答 409。该行为已在 `backend/migrations/008_practice_submissions.sql` 与 `backend/internal/quiz/httpapi/practice.go` 固化。
