package jobs

import "strings"

// isModerationBlockError 检查错误是否为内容审核拦截错误
func isModerationBlockError(err error) bool {
	if err == nil {
		return false
	}
	errMsg := err.Error()
	// 检查错误信息中是否包含 Moderation Block 关键字
	return strings.Contains(errMsg, "Moderation Block") ||
		strings.Contains(errMsg, "content_filter") ||
		strings.Contains(errMsg, "moderation")
}
