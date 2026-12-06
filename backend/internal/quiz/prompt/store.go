package prompt

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// ErrVersionConflict 表示同一 (kind, version) 已存在且正文不同——版本不可变。
var ErrVersionConflict = errors.New("提示词版本已存在且正文不同")

// ErrNotFound 表示提示词版本不存在。
var ErrNotFound = errors.New("提示词版本不存在")

// Version 是一个不可变的提示词版本。
type Version struct {
	ID          string
	Kind        string
	Version     string
	Body        string
	ContentHash string
	CreatedBy   string
	CreatedAt   time.Time
}

// Store 读写 quiz_prompt_versions。版本只追加，不提供更新方法。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// EnsureDefault 幂等写入平台内置的生成提示词版本：v1 作为历史版本保留，v2 为当前默认。
// v1 作为历史版本保留（旧运行仍可能引用），当前默认版本是 v2。
func (s *Store) EnsureDefault(ctx context.Context, createdBy string) (Version, error) {
	if _, err := s.Ensure(ctx, KindGeneration, LegacyGenerationVersion, LegacyGenerationBody, createdBy); err != nil {
		return Version{}, err
	}
	if _, err := s.Ensure(ctx, KindGeneration, LegacyGenerationVersion, LegacyGenerationBody, createdBy); err != nil {
		return Version{}, err
	}
	return s.Ensure(ctx, KindGeneration, DefaultGenerationVersion, DefaultGenerationBody, createdBy)
}

// Hash 计算提示词正文的 SHA-256。
func Hash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// Ensure 幂等写入版本：已存在且正文哈希一致时返回原记录，不一致返回 ErrVersionConflict。
func (s *Store) Ensure(ctx context.Context, kind, version, body, createdBy string) (Version, error) {
	if kind != KindGeneration && kind != KindJudge {
		return Version{}, fmt.Errorf("未知的提示词类型 %q", kind)
	}
	if version == "" || len(version) > 64 {
		return Version{}, errors.New("提示词版本号须为 1–64 个字符")
	}
	if body == "" {
		return Version{}, errors.New("提示词正文不能为空")
	}
	hash := Hash(body)
	if existing, err := s.Get(ctx, kind, version); err == nil {
		if existing.ContentHash != hash {
			return Version{}, ErrVersionConflict
		}
		return existing, nil
	} else if !errors.Is(err, ErrNotFound) {
		return Version{}, err
	}

	id := newID()
	_, err := s.db.ExecContext(ctx, `INSERT INTO quiz_prompt_versions(id,kind,version,body,content_hash,created_by)
		VALUES(?,?,?,?,?,?)`, id, kind, version, body, hash, createdBy)
	if err != nil {
		// 并发写入同一版本：重新读取后按哈希判定。
		if existing, readErr := s.Get(ctx, kind, version); readErr == nil {
			if existing.ContentHash != hash {
				return Version{}, ErrVersionConflict
			}
			return existing, nil
		}
		return Version{}, err
	}
	return Version{ID: id, Kind: kind, Version: version, Body: body, ContentHash: hash, CreatedBy: createdBy}, nil
}

// Get 读取指定版本。
func (s *Store) Get(ctx context.Context, kind, version string) (Version, error) {
	var item Version
	err := s.db.QueryRowContext(ctx, `SELECT id,kind,version,body,content_hash,created_by,created_at
		FROM quiz_prompt_versions WHERE kind=? AND version=?`, kind, version).
		Scan(&item.ID, &item.Kind, &item.Version, &item.Body, &item.ContentHash, &item.CreatedBy, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Version{}, ErrNotFound
	}
	if err != nil {
		return Version{}, err
	}
	return item, nil
}

func newID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}
