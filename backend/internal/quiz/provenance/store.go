package provenance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// ErrNotFound 表示题目或来源不存在、或来源不属于该题目。
var ErrNotFound = errors.New("来源不存在")

// SourceObject 是经鉴权的来源视图。Validity 由服务端按当前活动代次判定。
type SourceObject struct {
	SourceID     string
	ItemID       string
	HandoutID    string
	GenerationID string
	ChunkID      string
	Ordinal      int
	CharStart    int
	CharEnd      int
	Quote        string
	Locator      json.RawMessage
	Validity     string
}

// Store 读取题目来源并判定失效。学习平台的讲义删除或代次重建后，
// 来源立即变为 invalid，旧引用不能继续读到正文。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Load 读取来源；题目必须属于该班级，来源必须属于该题目，否则返回 ErrNotFound。
func (s *Store) Load(ctx context.Context, classID, itemID, sourceID string) (SourceObject, error) {
	var source SourceObject
	var locator []byte
	query := `SELECT s.id,s.item_id,s.handout_id,s.generation_id,s.chunk_id,s.ordinal,s.char_start,s.char_end,s.quote,s.locator_json,
			CASE WHEN d.active_generation_id=s.generation_id AND g.status='ready' THEN 'valid' ELSE 'invalid' END
		FROM question_sources s
		JOIN question_items i ON i.id=s.item_id AND i.class_id=s.class_id
		LEFT JOIN knowledge_documents d ON d.handout_id=s.handout_id AND d.class_id=s.class_id
		LEFT JOIN knowledge_generations g ON g.id=s.generation_id
		WHERE s.class_id=? AND s.item_id=? AND s.id=?`
	err := s.db.QueryRowContext(ctx, query, classID, itemID, sourceID).
		Scan(&source.SourceID, &source.ItemID, &source.HandoutID, &source.GenerationID, &source.ChunkID,
			&source.Ordinal, &source.CharStart, &source.CharEnd, &source.Quote, &locator, &source.Validity)
	if errors.Is(err, sql.ErrNoRows) {
		return SourceObject{}, ErrNotFound
	}
	if err != nil {
		return SourceObject{}, err
	}
	source.Locator = json.RawMessage(locator)
	return source, nil
}
