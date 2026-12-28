package service

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func isWorkBuddyResponsesClient(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	for _, header := range [...]string{"X-IDE-Type", "X-IDE-Name"} {
		if strings.EqualFold(strings.TrimSpace(c.GetHeader(header)), "WorkBuddy") {
			return true
		}
	}
	for product := range strings.FieldsSeq(c.Request.UserAgent()) {
		name, version, ok := strings.Cut(product, "/")
		if ok && version != "" && strings.EqualFold(name, "WorkBuddy") {
			return true
		}
	}
	return false
}

const workBuddyCacheWriteDetailsPath = "response.usage.input_tokens_details.cache_write_tokens_details"

// WorkBuddy expects numeric values inside input_tokens_details and rejects
// the object-valued TTL breakdown at the end of the turn. Omit that optional
// field from its wire copy; billing must still use the original event.
func stripWorkBuddyResponsesCacheWriteDetails(payload []byte) ([]byte, bool) {
	if !gjson.GetBytes(payload, workBuddyCacheWriteDetailsPath).IsObject() {
		return payload, false
	}
	updated, err := sjson.DeleteBytes(payload, workBuddyCacheWriteDetailsPath)
	if err != nil {
		return payload, false
	}
	return updated, true
}
