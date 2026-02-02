package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

// FeedCursor 文章查询游标（使用 PubTime + ID 复合游标）
type FeedCursor struct {
	PubTime *time.Time `json:"pub_time"` // 文章发布时间
	ID      int64      `json:"id"`       // 文章ID，用于处理相同 PubTime 的情况
}

// EncodeCursor 编码游标为 base64 字符串
func EncodeCursor(cursor *FeedCursor) (string, error) {
	if cursor == nil {
		return "", nil
	}

	data, err := json.Marshal(cursor)
	if err != nil {
		return "", fmt.Errorf("failed to marshal cursor: %w", err)
	}

	return base64.URLEncoding.EncodeToString(data), nil
}

// DecodeCursor 解码 base64 字符串为游标
func DecodeCursor(encoded string) (*FeedCursor, error) {
	if encoded == "" {
		return nil, nil
	}

	data, err := base64.URLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("failed to decode cursor: %w", err)
	}

	var cursor FeedCursor
	if err := json.Unmarshal(data, &cursor); err != nil {
		return nil, fmt.Errorf("failed to unmarshal cursor: %w", err)
	}

	return &cursor, nil
}
