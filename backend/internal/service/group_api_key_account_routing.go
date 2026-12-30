package service

import (
	"context"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const maxGroupAPIKeyAccountRules = 100

func (s *adminServiceImpl) validateGroupAPIKeyAccountRouting(ctx context.Context, group *Group, rules map[int64]int64) error {
	badRule := func(message string) error {
		return infraerrors.BadRequest("INVALID_API_KEY_ACCOUNT_ROUTING", message)
	}
	if len(rules) > maxGroupAPIKeyAccountRules {
		return badRule("At most 100 API key account routing rules per group")
	}
	accountIDs := make([]int64, 0, len(rules))
	for keyID, accountID := range rules {
		if keyID <= 0 || accountID <= 0 {
			return badRule("API key ID and account ID must be positive integers")
		}
		// A removed key or account must not block saving unrelated group settings.
		if group.APIKeyAccountRouting[keyID] == accountID {
			continue
		}
		key, err := s.apiKeyRepo.GetByID(ctx, keyID)
		if errors.Is(err, ErrAPIKeyNotFound) || (err == nil && (key == nil || derefGroupID(key.GroupID) != group.ID)) {
			return badRule("The API key must belong to this group")
		}
		if err != nil {
			return err
		}
		accountIDs = append(accountIDs, accountID)
	}
	if len(accountIDs) == 0 {
		return nil
	}
	accounts, err := s.accountRepo.GetByIDs(ctx, accountIDs)
	if err != nil {
		return err
	}
	members := make(map[int64]bool, len(accounts))
	for _, account := range accounts {
		if account != nil && account.matchesSchedulingGroup(&group.ID) {
			members[account.ID] = true
		}
	}
	for _, accountID := range accountIDs {
		if !members[accountID] {
			return badRule("The upstream account must belong to this group")
		}
	}
	return nil
}

type apiKeyAccountPreferenceContextKey struct{}

type apiKeyAccountPreference struct {
	groupID   int64
	accountID int64
}

// WithAPIKeyAccountPreference carries the preference of the authenticated key,
// not a value supplied by the client. It is scoped to the original group.
func WithAPIKeyAccountPreference(ctx context.Context, key *APIKey) context.Context {
	if key == nil || key.GroupID == nil || key.PreferredAccountID <= 0 {
		return ctx
	}
	return context.WithValue(ctx, apiKeyAccountPreferenceContextKey{}, apiKeyAccountPreference{*key.GroupID, key.PreferredAccountID})
}

func preferredAPIKeyAccount(ctx context.Context, groupID *int64, excludedIDs map[int64]struct{}) int64 {
	if groupID == nil {
		return 0
	}
	pref, ok := ctx.Value(apiKeyAccountPreferenceContextKey{}).(apiKeyAccountPreference)
	if !ok || pref.groupID != *groupID {
		return 0
	}
	if _, excluded := excludedIDs[pref.accountID]; excluded {
		return 0
	}
	return pref.accountID
}

func excludePreferredAPIKeyAccount(excludedIDs map[int64]struct{}, accountID int64) map[int64]struct{} {
	out := make(map[int64]struct{}, len(excludedIDs)+1)
	for id := range excludedIDs {
		out[id] = struct{}{}
	}
	out[accountID] = struct{}{}
	return out
}

func (s *GatewayService) findPreferredGatewayAccount(ctx context.Context, groupID *int64, platform string, forcePlatform bool, model string, accountID int64) *Account {
	if groupID == nil || smartRoutingForGroup(groupID).isAbnormal(accountID, time.Now()) {
		return nil
	}
	accounts, useMixed, err := s.listSchedulableAccounts(ctx, groupID, platform, forcePlatform)
	if err != nil {
		return nil
	}
	for i := range accounts {
		if accounts[i].ID != accountID {
			continue
		}
		account, err := s.schedulerSnapshot.hydrateSelectedAccount(ctx, groupID, &accounts[i])
		if err != nil || !account.matchesSchedulingGroup(groupID) || !s.isAccountSchedulableForSelection(account) ||
			!s.gatewaySchedulingPlatformMatchesAccount(ctx, account, platform, useMixed) ||
			!s.isGatewayAccountProfitEligible(ctx, account) ||
			(model != "" && !s.gatewaySchedulingModelSupported(ctx, account, model)) ||
			s.isStickyAccountUpstreamRestricted(ctx, groupID, account, model) ||
			!s.isAccountSchedulableForModelSelection(ctx, account, model) ||
			!s.isAccountSchedulableForQuota(account) {
			return nil
		}
		if group, _ := ctx.Value(ctxkey.Group).(*Group); group != nil && group.ID == *groupID && group.RequirePrivacySet && !account.IsPrivacySet() {
			return nil
		}
		if s.isAccountSchedulableForWindowCost(ctx, account, false) && s.isAccountSchedulableForRPM(ctx, account, false) {
			return account
		}
		break
	}
	return nil
}
