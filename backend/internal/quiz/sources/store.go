package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// NotFound 表示引用的讲义不存在、未发布或不属于该班级；传输层映射 404。
func NotFound(field, reason string) error {
	return &ValidationError{Code: "NOT_FOUND", Field: field, Reason: reason}
}

// HandoutInfo 是一份可用于组卷的讲义摘要。
type HandoutInfo struct {
	HandoutID    string
	Title        string
	Filename     string
	GenerationID string
	MaxOrdinal   int
}

// Candidate 是送入生成阶段的候选切片。正文以 MySQL 为权威，定位用于溯源。
type Candidate struct {
	ChunkID     string
	HandoutID   string
	Ordinal     int
	CharStart   int
	CharEnd     int
	Content     string
	ContentHash string
	Locator     json.RawMessage
}

type locator struct {
	Type  string `json:"type"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// Store 读取已发布讲义与其切片。只依赖 database/sql，不认识 HTTP 与平台类型。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Handouts 返回本班中“已发布且属于活动嵌入配置”的讲义摘要。
// 未出现在结果里的 ID 表示未发布、已删除、索引失败或没有活动代次。
func (s *Store) Handouts(ctx context.Context, classID string, handoutIDs []string) (map[string]HandoutInfo, error) {
	out := map[string]HandoutInfo{}
	if len(handoutIDs) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(handoutIDs))
	args := make([]any, 0, len(handoutIDs)+1)
	args = append(args, classID)
	for index, id := range handoutIDs {
		placeholders[index] = "?"
		args = append(args, id)
	}
	query := `SELECT h.id,h.title,h.filename,d.active_generation_id,COALESCE(MAX(k.ordinal),0)
		FROM handouts h
		JOIN knowledge_documents d ON d.handout_id=h.id AND d.class_id=h.class_id
		JOIN knowledge_generations g ON g.id=d.active_generation_id AND g.status='ready'
		JOIN knowledge_profiles p ON p.id=g.profile_id AND p.active=1
		LEFT JOIN knowledge_chunks k ON k.generation_id=g.id AND k.class_id=h.class_id
		WHERE h.class_id=? AND h.id IN (` + strings.Join(placeholders, ",") + `)
		GROUP BY h.id,h.title,h.filename,d.active_generation_id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var info HandoutInfo
		if err = rows.Scan(&info.HandoutID, &info.Title, &info.Filename, &info.GenerationID, &info.MaxOrdinal); err != nil {
			return nil, err
		}
		out[info.HandoutID] = info
	}
	return out, rows.Err()
}

// Listed 是工作台选材列表的一项：只包含已发布且有活动代次的讲义。
type Listed struct {
	HandoutID    string
	Title        string
	Filename     string
	GenerationID string
	MaxOrdinal   int
	UploadedAt   time.Time
}

// ListCursor 是选材列表的稳定游标：按 (uploaded_at, id) 降序。
type ListCursor struct {
	UploadedAt time.Time
	ID         string
}

// ListPage 是一页可选材讲义。
type ListPage struct {
	Items []Listed
	Next  *ListCursor
}

// List 列出本班已发布且可用的讲义摘要。handoutID 非空时只返回该份讲义。
// 排序固定为 uploaded_at DESC,id DESC，游标同时携带两个排序键。
func (s *Store) List(ctx context.Context, classID, handoutID string, limit int, cursor *ListCursor) (ListPage, error) {
	if limit < 1 || limit > 100 {
		return ListPage{}, invalid("limit", "页大小须为 1–100")
	}
	query := `SELECT h.id,h.title,h.filename,d.active_generation_id,COALESCE(MAX(k.ordinal),0),h.uploaded_at
		FROM handouts h
		JOIN knowledge_documents d ON d.handout_id=h.id AND d.class_id=h.class_id
		JOIN knowledge_generations g ON g.id=d.active_generation_id AND g.status='ready'
		JOIN knowledge_profiles p ON p.id=g.profile_id AND p.active=1
		LEFT JOIN knowledge_chunks k ON k.generation_id=g.id AND k.class_id=h.class_id
		WHERE h.class_id=?`
	args := []any{classID}
	if handoutID != "" {
		query += ` AND h.id=?`
		args = append(args, handoutID)
	}
	if cursor != nil {
		query += ` AND (h.uploaded_at<? OR (h.uploaded_at=? AND h.id<?))`
		args = append(args, cursor.UploadedAt, cursor.UploadedAt, cursor.ID)
	}
	query += ` GROUP BY h.id,h.title,h.filename,d.active_generation_id,h.uploaded_at
		ORDER BY h.uploaded_at DESC,h.id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return ListPage{}, err
	}
	defer rows.Close()
	items := []Listed{}
	for rows.Next() {
		var item Listed
		if err = rows.Scan(&item.HandoutID, &item.Title, &item.Filename, &item.GenerationID,
			&item.MaxOrdinal, &item.UploadedAt); err != nil {
			return ListPage{}, err
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return ListPage{}, err
	}
	page := ListPage{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		last := page.Items[len(page.Items)-1]
		page.Next = &ListCursor{UploadedAt: last.UploadedAt, ID: last.HandoutID}
	}
	return page, nil
}

// Validate 校验计划引用的讲义都存在、可发布且定位类型受支持。
func (s *Store) Validate(ctx context.Context, classID string, plan *Plan) (map[string]HandoutInfo, error) {
	ids := make([]string, 0, len(plan.Handouts))
	for _, item := range plan.Handouts {
		ids = append(ids, item.HandoutID)
	}
	infos, err := s.Handouts(ctx, classID, ids)
	if err != nil {
		return nil, err
	}
	for _, item := range plan.Handouts {
		info, ok := infos[item.HandoutID]
		if !ok {
			return nil, NotFound("sources", "讲义不可用或尚未完成索引："+item.HandoutID)
		}
		for _, scope := range item.Ranges {
			if !Supports(info.Filename, scope.Kind) {
				return nil, UnsupportedScope("sources", "讲义格式不支持 "+scope.Kind+"："+info.Filename)
			}
		}
	}
	return infos, nil
}

// Candidates 按计划取候选切片：整份取全部，区间要求 locator 完整落在区间内。
// 跨出所选范围的切片被排除，避免把范围外的文字当作考查依据。
func (s *Store) Candidates(ctx context.Context, classID string, plan *Plan) ([]Candidate, error) {
	infos, err := s.Validate(ctx, classID, plan)
	if err != nil {
		return nil, err
	}
	all := []Candidate{}
	for _, item := range plan.Handouts {
		chunks, queryErr := s.chunks(ctx, classID, infos[item.HandoutID].HandoutID)
		if queryErr != nil {
			return nil, queryErr
		}
		for _, chunk := range chunks {
			if item.All || inScope(chunk, item.Ranges) {
				all = append(all, chunk)
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].HandoutID != all[j].HandoutID {
			return all[i].HandoutID < all[j].HandoutID
		}
		return all[i].Ordinal < all[j].Ordinal
	})
	if len(all) == 0 {
		return nil, SourceEmpty("sources", "所选范围内没有可用文本切片")
	}
	return all, nil
}

func (s *Store) chunks(ctx context.Context, classID, handoutID string) ([]Candidate, error) {
	query := `SELECT k.id,k.handout_id,k.ordinal,k.char_start,k.char_end,k.content,g.content_hash,k.locator
		FROM knowledge_chunks k
		JOIN knowledge_documents d ON d.handout_id=k.handout_id AND d.class_id=k.class_id AND d.active_generation_id=k.generation_id
		JOIN knowledge_generations g ON g.id=k.generation_id AND g.status='ready'
		JOIN knowledge_profiles p ON p.id=g.profile_id AND p.active=1
		WHERE k.class_id=? AND k.handout_id=?
		ORDER BY k.ordinal`
	rows, err := s.db.QueryContext(ctx, query, classID, handoutID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Candidate{}
	for rows.Next() {
		var candidate Candidate
		var raw []byte
		if err = rows.Scan(&candidate.ChunkID, &candidate.HandoutID, &candidate.Ordinal,
			&candidate.CharStart, &candidate.CharEnd, &candidate.Content, &candidate.ContentHash, &raw); err != nil {
			return nil, err
		}
		candidate.Locator = json.RawMessage(raw)
		out = append(out, candidate)
	}
	return out, rows.Err()
}

// inScope 判断切片的定位是否完整落在任一区间内，且定位类型与范围类型一致。
func inScope(candidate Candidate, ranges []Range) bool {
	var loc locator
	if err := json.Unmarshal(candidate.Locator, &loc); err != nil {
		return false
	}
	for _, r := range ranges {
		if loc.Type != LocatorType(r.Kind) {
			continue
		}
		if loc.Start >= r.Start && loc.End <= r.End {
			return true
		}
	}
	return false
}
