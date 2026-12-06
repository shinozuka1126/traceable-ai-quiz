# 高风险三：权限（班级逐资源授权）

- 手段：脚本（两个验收脚本）+ 单个 curl 复现
- 命令：`node scripts/practice-acceptance.mjs`、`node scripts/handout-reader-edge.mjs`
- 证据：`reports/practice-acceptance.log`、`reports/reader-edge.log`（如无，运行脚本即生成）

## 查了什么

1. 非本班学生访问本班学生做题列表与题面。
2. 他班学生按 ID 读取本班试卷。
3. 学生调用教师组卷端点。
4. 学生被移出班级后再次读取讲义。
5. 讲义被删除后从旧列表打开。

## 判据

- 非成员：403；跨班资源：404；教师端点：学生 403；被移出班级：403；资源删除：404。
- 所有拒绝都不返回文件或题面内容，不泄露目标卷标题与发布状态。

## 结果

```text
PASS 他班学生 403 | status=403
PASS 他班按 ID 取卷 404 | status=404
PASS 教师端点仍拒绝学生 | status=403
PASS 退班后阅读显示无权限（403）
PASS 删除后阅读显示不可用且可返回（404）
```

## 单人复现（可复制）

```powershell
# 1) 用教师账号取一份已发布试卷 ID
$token = (Invoke-RestMethod -Method Post -Uri http://127.0.0.1:18080/api/auth/token `
  -ContentType 'application/json' -Body '{"username":"dsmxap4rs5","password":"verify-teacher-pass"}').token
$papers = Invoke-RestMethod -Uri http://127.0.0.1:18080/api/classes/b67d096f533b8e5de7054faa6ba45ee8/quiz/papers -Headers @{ Authorization = "Bearer $token" }
$papers.items | Where-Object status -eq 'published' | Select-Object id,title

# 2) 未登录访问学生列表：应 401
Invoke-WebRequest -Uri http://127.0.0.1:18080/api/classes/b67d096f533b8e5de7054faa6ba45ee8/practice/papers -SkipHttpErrorCheck | Select-Object StatusCode

# 3) 学生调用教师端点：应 403
$student = (Invoke-RestMethod -Method Post -Uri http://127.0.0.1:18080/api/auth/token `
  -ContentType 'application/json' -Body '{"username":"ann_b_b67d09","password":"annotate-pass-2026"}').token
Invoke-WebRequest -Method Post -Uri http://127.0.0.1:18080/api/classes/b67d096f533b8e5de7054faa6ba45ee8/quiz/runs `
  -Headers @{ Authorization = "Bearer $student" } -ContentType 'application/json' `
  -Body '{"title":"x","sources":[],"question_count":1,"type_counts":{"single_choice":1,"true_false":0,"fill_blank":0},"difficulty_counts":{"easy":1,"medium":0,"hard":0}}' `
  -SkipHttpErrorCheck | Select-Object StatusCode
```

## 结论

权限以服务端逐资源授权为准：`authz.Practice` 对非成员返回 403（学生做题入口），教师端点继续只对教师开放；响应内容在拒绝路径上为空。实现位置：`backend/internal/quiz/authz/authz.go`、`backend/internal/quiz/httpapi/practice.go`、`backend/internal/platform/legacyapp/handouts.go`。
