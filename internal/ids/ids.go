package ids

import (
	"crypto/rand"
	"encoding/hex"
)

// New 返回适合数据库主键和外部 API 使用的随机标识符。
func New(prefix string) string {
	buffer := make([]byte, 12)
	if _, err := rand.Read(buffer); err != nil {
		panic(err)
	}
	return prefix + "_" + hex.EncodeToString(buffer)
}
