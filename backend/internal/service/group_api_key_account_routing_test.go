package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyPreferredAccountAuthCacheRoundtrip(t *testing.T) {
	ctx := context.Background()
	groupID, otherGroupID := int64(60), int64(61)
	key := &APIKey{ID: 92, GroupID: &groupID, PreferredAccountID: 8, User: &User{ID: 46}}
	svc := &APIKeyService{}
	payload, err := json.Marshal(APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(ctx, key)})
	require.NoError(t, err)
	var cached APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &cached))
	authenticated, hit, err := svc.applyAuthCacheEntry("test-key", &cached)
	require.NoError(t, err)
	require.True(t, hit)
	require.Equal(t, int64(8), authenticated.PreferredAccountID)
	ctx = WithAPIKeyAccountPreference(ctx, authenticated)
	require.Equal(t, int64(8), preferredAPIKeyAccount(ctx, &groupID, nil))
	require.Zero(t, preferredAPIKeyAccount(ctx, &otherGroupID, nil))
	require.Zero(t, preferredAPIKeyAccount(ctx, &groupID, map[int64]struct{}{8: {}}))
}

func TestAPIKeyPreferredAccountScheduling(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	groupID := int64(60)
	for _, platform := range []string{PlatformAnthropic, PlatformOpenAI} {
		t.Run(platform, func(t *testing.T) {
			for _, tc := range []struct {
				name       string
				preference int64
				busy       bool
				disabled   bool
				wrongModel bool
				excluded   map[int64]struct{}
				want       int64
			}{
				{name: "preferred overrides priority", preference: 8, want: 8},
				{name: "busy falls back", preference: 8, busy: true, want: 7},
				{name: "disabled falls back", preference: 8, disabled: true, want: 7},
				{name: "unsupported model falls back", preference: 8, wrongModel: true, want: 7},
				{name: "failed account stays excluded", preference: 8, excluded: map[int64]struct{}{8: {}}, want: 7},
				{name: "removed from group falls back", preference: 9, want: 7},
				{name: "unbound key uses normal priority", want: 7},
			} {
				t.Run(tc.name, func(t *testing.T) {
					accounts := []Account{
						{ID: 7, Platform: platform, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Priority: 1, Concurrency: 1, AccountGroups: []AccountGroup{{GroupID: groupID}}},
						{ID: 8, Platform: platform, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: !tc.disabled, Priority: 20, Concurrency: 1, AccountGroups: []AccountGroup{{GroupID: groupID}}},
						{ID: 9, Platform: platform, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Priority: 0, Concurrency: 1, AccountGroups: []AccountGroup{{GroupID: 99}}},
					}
					if tc.wrongModel {
						accounts[1].Credentials = map[string]any{"model_mapping": map[string]any{"different-model": "different-model"}}
					}
					stickyID := int64(7)
					if tc.busy {
						stickyID = 8 // The fallback must not queue behind the busy preferred account.
					}
					cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"session": stickyID}}
					key := &APIKey{GroupID: &groupID, PreferredAccountID: tc.preference}
					ctx := WithAPIKeyAccountPreference(context.Background(), key)
					concurrency := NewConcurrencyService(schedulerTestConcurrencyCache{acquireResults: map[int64]bool{8: !tc.busy}})
					cfg := &config.Config{}
					cfg.Gateway.Scheduling.LoadBatchEnabled = true
					group := &Group{ID: groupID, Platform: platform, Status: StatusActive, Hydrated: true}
					var result *AccountSelectionResult
					var err error
					if platform == PlatformOpenAI {
						svc := &OpenAIGatewayService{cfg: cfg, cache: cache, concurrencyService: concurrency, accountRepo: schedulerGroupAwareOpenAIAccountRepo{schedulerTestOpenAIAccountRepo{accounts: accounts}}}
						result, _, err = svc.SelectAccountWithScheduler(ctx, &groupID, "", "session", "gpt-5.1", tc.excluded, OpenAIUpstreamTransportAny, false)
					} else {
						svc := &GatewayService{cfg: cfg, cache: cache, concurrencyService: concurrency, accountRepo: newGroupAwareMockRepo(accounts), groupRepo: &mockGroupRepoForGateway{groups: map[int64]*Group{groupID: group}}}
						result, err = svc.SelectAccountWithLoadAwareness(ctx, &groupID, "session", "claude-sonnet-4-5", tc.excluded, "", 0)
					}
					require.NoError(t, err)
					require.NotNil(t, result)
					require.True(t, result.Acquired)
					defer result.ReleaseFunc()
					require.Equal(t, tc.want, result.Account.ID)
				})
			}
		})
	}
}
