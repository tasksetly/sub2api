package service

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIntelligenceTestPublicResponseLocalizeGroups(t *testing.T) {
	groupID := int64(7)
	i18n := GroupI18n{"en": {Name: "Standard"}}
	newResponse := func() *IntelligenceTestPublicResponse {
		return &IntelligenceTestPublicResponse{
			Groups: []IntelligenceTestPublicGroup{
				{ID: &groupID, Name: "标准", I18n: i18n},
				{Name: "无译文分组"},
			},
			Items: []*IntelligenceTestPublicResult{
				{GroupID: &groupID, GroupName: "标准", GroupI18n: i18n},
				{GroupName: "已删除分组"},
				nil,
			},
		}
	}

	english := newResponse()
	english.LocalizeGroups("en-US,en;q=0.9")
	require.Equal(t, "Standard", english.Groups[0].Name)
	require.Equal(t, "无译文分组", english.Groups[1].Name)
	require.Equal(t, "Standard", english.Items[0].GroupName)
	require.Equal(t, "已删除分组", english.Items[1].GroupName)

	chinese := newResponse()
	chinese.LocalizeGroups("zh")
	require.Equal(t, "标准", chinese.Groups[0].Name)
	require.Equal(t, "标准", chinese.Items[0].GroupName)

	var nilResponse *IntelligenceTestPublicResponse
	nilResponse.LocalizeGroups("en")
}

// 译文表只用于服务端选择展示名称，不能出现在公开接口的 JSON 里。
func TestIntelligenceTestPublicResponseHidesGroupI18n(t *testing.T) {
	groupID := int64(7)
	response := &IntelligenceTestPublicResponse{
		Groups: []IntelligenceTestPublicGroup{{ID: &groupID, Name: "标准", I18n: GroupI18n{"en": {Name: "Standard"}}}},
		Items:  []*IntelligenceTestPublicResult{{GroupID: &groupID, GroupName: "标准", GroupI18n: GroupI18n{"en": {Name: "Standard"}}}},
	}
	raw, err := json.Marshal(response)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "Standard")
	require.NotContains(t, string(raw), "i18n")
}
