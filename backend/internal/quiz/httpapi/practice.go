package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"traceable-ai-quiz/internal/quiz/authz"
)

var (
	errPracticePaperNotFound = errors.New("试卷不存在或未发布")
	errPracticeVersion       = errors.New("试卷版本与当前发布版本不一致")
	errPracticeSourceInvalid = errors.New("试卷来源已失效")
	errPracticeSubmitted     = errors.New("已经交过卷，不能修改答案")
)

// practiceAnswerInput 是交卷请求里的一条作答。
type practiceAnswerInput struct {
	Position int `json:"position"`
	Value    any `json:"value"`
}
type practiceItem struct {
	Position int              `json:"position"`
	Type     string           `json:"type"`
	Stem     string           `json:"stem"`
	Options  []practiceOption `json:"options"`
}

// practiceOption 是选项的可见部分。
type practiceOption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// practicePaper 是一份可作答的已发布试卷。
type practicePaper struct {
	ID           string
	Title        string
	Version      int
	Requested    int
	PublishedAt  sql.NullTime
	Items        []practiceItem
	SourcesValid bool
}

// loadPracticePaper 读取已发布试卷的题面；草稿、跨班、不存在一律视为不存在。
func (s *PaperStore) loadPracticePaper(ctx context.Context, classID, paperID string) (practicePaper, error) {
	var paper practicePaper
	err := s.db.QueryRowContext(ctx, `SELECT id,title,version,requested_count,published_at
		FROM question_papers WHERE id=? AND class_id=? AND status='published'`, paperID, classID).
		Scan(&paper.ID, &paper.Title, &paper.Version, &paper.Requested, &paper.PublishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return practicePaper{}, errPracticePaperNotFound
	}
	if err != nil {
		return practicePaper{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT pi.position,pi.published_snapshot_json,i.source_validity
		FROM question_paper_items pi
		JOIN question_items i ON i.id=pi.item_id AND i.class_id=pi.class_id
		WHERE pi.paper_id=? AND pi.class_id=? ORDER BY pi.position`, paperID, classID)
	if err != nil {
		return practicePaper{}, err
	}
	defer rows.Close()
	paper.SourcesValid = true
	for rows.Next() {
		var position int
		var snapshot []byte
		var validity string
		if err = rows.Scan(&position, &snapshot, &validity); err != nil {
			return practicePaper{}, err
		}
		if validity != "valid" {
			paper.SourcesValid = false
		}
		if len(snapshot) == 0 {
			return practicePaper{}, errors.New("发布快照缺失")
		}
		var raw struct {
			Type    string          `json:"type"`
			Stem    string          `json:"stem"`
			Options json.RawMessage `json:"options"`
		}
		if err = json.Unmarshal(snapshot, &raw); err != nil {
			return practicePaper{}, err
		}
		options := []practiceOption{}
		if len(raw.Options) > 0 {
			var parsed []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			}
			if err = json.Unmarshal(raw.Options, &parsed); err != nil {
				return practicePaper{}, err
			}
			for _, option := range parsed {
				options = append(options, practiceOption{ID: option.ID, Text: option.Text})
			}
		}
		paper.Items = append(paper.Items, practiceItem{Position: position, Type: raw.Type, Stem: raw.Stem, Options: options})
	}
	return paper, rows.Err()
}

// GET /api/classes/{class_id}/practice/papers
func (h *Handler) listPracticePapers(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := parseSmallInt(raw); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	rows, err := h.papers.db.QueryContext(r.Context(), `SELECT p.id,p.title,p.version,p.requested_count,p.published_at,
		(SELECT COUNT(*) FROM question_paper_items pi WHERE pi.paper_id=p.id),
		(SELECT COUNT(*) FROM practice_submissions s WHERE s.paper_id=p.id AND s.student_id=?)
		FROM question_papers p WHERE p.class_id=? AND p.status='published'
		ORDER BY p.published_at DESC,p.id DESC LIMIT ?`, access.User.ID, access.ClassID, limit)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取可作答试卷失败")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, title string
		var version, requested, itemCount, submitted int
		var published sql.NullTime
		if err = rows.Scan(&id, &title, &version, &requested, &published, &itemCount, &submitted); err != nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取可作答试卷失败")
			return
		}
		entry := map[string]any{
			"id": id, "title": title, "version": version,
			"requested_count": requested, "item_count": itemCount, "submitted": submitted > 0,
		}
		if published.Valid {
			entry["published_at"] = published.Time.UTC().Format(time.RFC3339Nano)
		}
		items = append(items, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// GET /api/classes/{class_id}/practice/papers/{paper_id}
func (h *Handler) getPracticePaper(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	paper, err := h.papers.loadPracticePaper(r.Context(), access.ClassID, r.PathValue("paper_id"))
	if errors.Is(err, errPracticePaperNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "试卷不存在或未发布")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取题面失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": paper.ID, "title": paper.Title, "version": paper.Version,
		"requested_count": paper.Requested, "items": paper.Items,
		"published_at": formatNullTime(paper.PublishedAt),
	})
}

// PUT /api/classes/{class_id}/practice/papers/{paper_id}/my-submission
func (h *Handler) submitPractice(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	if access.User.Role != "student" {
		writeAPIError(w, r, http.StatusForbidden, "FORBIDDEN", "只有学生可以交卷")
		return
	}
	if access.Archived {
		writeAPIError(w, r, http.StatusForbidden, "FORBIDDEN", "班级已归档，不能交卷")
		return
	}
	var body struct {
		PaperVersion int                   `json:"paper_version"`
		Answers      []practiceAnswerInput `json:"answers"`
	}
	if !decodeEvalBody(w, r, &body, 256<<10) {
		return
	}
	paper, err := h.papers.loadPracticePaper(r.Context(), access.ClassID, r.PathValue("paper_id"))
	if errors.Is(err, errPracticePaperNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "试卷不存在或未发布")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取试卷失败")
		return
	}
	if !paper.SourcesValid {
		writeAPIError(w, r, http.StatusConflict, "SOURCE_INVALID", errPracticeSourceInvalid.Error())
		return
	}
	if body.PaperVersion != paper.Version {
		writeAPIError(w, r, http.StatusConflict, "VERSION_CONFLICT", errPracticeVersion.Error())
		return
	}
	answers, normalized, message := validatePracticeAnswers(paper.Items, body.Answers)
	if message != "" {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", message)
		return
	}
	hash := hashAnswers(normalized)

	id := newPracticeID()
	_, err = h.papers.db.ExecContext(r.Context(), `INSERT INTO practice_submissions(
		id,class_id,paper_id,student_id,paper_version,answers_json,answers_hash)
		VALUES(?,?,?,?,?,?,?)`,
		id, access.ClassID, paper.ID, access.User.ID, paper.Version, answers, hash)
	if err != nil {
		existing, lookupErr := h.loadSubmission(r.Context(), access.ClassID, paper.ID, access.User.ID)
		if lookupErr != nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "提交答卷失败")
			return
		}
		if existing.Hash == hash {
			writeJSON(w, http.StatusOK, practiceReceipt(paper, existing))
			return
		}
		writeAPIError(w, r, http.StatusConflict, "ALREADY_SUBMITTED", errPracticeSubmitted.Error())
		return
	}
	created, err := h.loadSubmission(r.Context(), access.ClassID, paper.ID, access.User.ID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取回执失败")
		return
	}
	writeJSON(w, http.StatusCreated, practiceReceipt(paper, created))
}

// practiceSubmission 是一份已落库的答卷。
type practiceSubmission struct {
	ID          string
	PaperID     string
	Version     int
	Hash        string
	SubmittedAt time.Time
}

// loadSubmission 读取个人答卷。
func (h *Handler) loadSubmission(ctx context.Context, classID, paperID, studentID string) (practiceSubmission, error) {
	var item practiceSubmission
	err := h.papers.db.QueryRowContext(ctx, `SELECT id,paper_id,paper_version,answers_hash,submitted_at
		FROM practice_submissions WHERE class_id=? AND paper_id=? AND student_id=?`,
		classID, paperID, studentID).
		Scan(&item.ID, &item.PaperID, &item.Version, &item.Hash, &item.SubmittedAt)
	return item, err
}

// practiceReceipt 是交卷回执，只含本人状态与卷版本。
func practiceReceipt(paper practicePaper, submission practiceSubmission) map[string]any {
	return map[string]any{
		"paper_id": paper.ID, "paper_version": submission.Version,
		"status": "submitted", "submitted_at": submission.SubmittedAt.UTC().Format(time.RFC3339Nano),
	}
}

// validatePracticeAnswers 校验答案并返回规范化 JSON；第二个返回值用于哈希比较。
func validatePracticeAnswers(items []practiceItem, answers []practiceAnswerInput) (json.RawMessage, []map[string]any, string) {
	if len(answers) != len(items) {
		return nil, nil, "题数与试卷不一致，请每题都作答"
	}
	byPosition := make(map[int]practiceAnswerInput, len(answers))
	for _, answer := range answers {
		if _, exists := byPosition[answer.Position]; exists {
			return nil, nil, "同一题位不能重复作答"
		}
		byPosition[answer.Position] = answer
	}
	normalized := make([]map[string]any, 0, len(items))
	for _, item := range items {
		answer, exists := byPosition[item.Position]
		if !exists {
			return nil, nil, "有题目未作答"
		}
		switch item.Type {
		case "single_choice":
			value, ok := answer.Value.(string)
			if !ok {
				return nil, nil, "单选题答案必须是选项 ID"
			}
			valid := false
			for _, option := range item.Options {
				if option.ID == value {
					valid = true
					break
				}
			}
			if !valid {
				return nil, nil, "单选题答案不是有效选项"
			}
			normalized = append(normalized, map[string]any{"position": item.Position, "value": value})
		case "true_false":
			value, ok := answer.Value.(bool)
			if !ok {
				return nil, nil, "判断题答案必须是布尔值"
			}
			normalized = append(normalized, map[string]any{"position": item.Position, "value": value})
		case "fill_blank":
			value, ok := answer.Value.(string)
			if !ok {
				return nil, nil, "填空题答案必须是字符串"
			}
			trimmed := strings.TrimSpace(value)
			if count := utf8.RuneCountInString(trimmed); count < 1 || count > 500 {
				return nil, nil, "填空题答案须为 1–500 字"
			}
			normalized = append(normalized, map[string]any{"position": item.Position, "value": trimmed})
		default:
			return nil, nil, "未知题型"
		}
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return nil, nil, "答案序列化失败"
	}
	return encoded, normalized, ""
}

// hashAnswers 对规范化答案做稳定哈希：题位排序后序列化。
func hashAnswers(normalized []map[string]any) string {
	sorted := make([]map[string]any, len(normalized))
	copy(sorted, normalized)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i]["position"].(int) < sorted[j]["position"].(int)
	})
	encoded, _ := json.Marshal(sorted)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// newPracticeID 生成答卷主键。
func newPracticeID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf)
}

// formatNullTime 把可空时间格式化成 RFC3339 或 nil。
func formatNullTime(value sql.NullTime) any {
	if !value.Valid {
		return nil
	}
	return value.Time.UTC().Format(time.RFC3339Nano)
}

// parseSmallInt 解析小整数查询参数。
func parseSmallInt(raw string) (int, error) {
	value := 0
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, errors.New("不是整数")
		}
		value = value*10 + int(r-'0')
		if value > 1000 {
			return 0, errors.New("过大")
		}
	}
	return value, nil
}
