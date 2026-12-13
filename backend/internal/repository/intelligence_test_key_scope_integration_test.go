//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestIntelligenceTestKeyOptionsOnlyIncludeRequestedUser(t *testing.T) {
	ctx := context.Background()
	fixture := fmt.Sprintf("intelligence-key-scope-%d", time.Now().UnixNano())
	var groupID int64
	err := integrationDB.QueryRowContext(ctx, `INSERT INTO groups (name, platform, rate_multiplier, status)
VALUES ($1, 'openai', 1, 'active') RETURNING id`, fixture).Scan(&groupID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(ctx, `DELETE FROM groups WHERE id=$1`, groupID)
		require.NoError(t, err)
	})

	var userIDs [2]int64
	for i := range userIDs {
		err := integrationDB.QueryRowContext(ctx, `INSERT INTO users (email, password_hash)
VALUES ($1, 'unused') RETURNING id`, fmt.Sprintf("%s-%d@test.com", fixture, i)).Scan(&userIDs[i])
		require.NoError(t, err)
		userID := userIDs[i]
		t.Cleanup(func() {
			_, err := integrationDB.ExecContext(ctx, `DELETE FROM users WHERE id=$1`, userID)
			require.NoError(t, err)
		})
	}

	deletedAt := time.Now()
	var ownKeyID, otherKeyID int64
	for _, key := range []struct {
		name      string
		userID    int64
		status    string
		groupID   *int64
		deletedAt *time.Time
	}{
		{name: "own", userID: userIDs[0], status: service.StatusActive, groupID: &groupID},
		{name: "other", userID: userIDs[1], status: service.StatusActive, groupID: &groupID},
		{name: "disabled", userID: userIDs[0], status: service.StatusAPIKeyDisabled, groupID: &groupID},
		{name: "deleted", userID: userIDs[0], status: service.StatusActive, groupID: &groupID, deletedAt: &deletedAt},
		{name: "unbound", userID: userIDs[0], status: service.StatusActive},
	} {
		var keyID int64
		err := integrationDB.QueryRowContext(ctx, `INSERT INTO api_keys (user_id, key, name, status, group_id, deleted_at)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, key.userID, "sk-"+fixture+"-"+key.name,
			key.name, key.status, key.groupID, key.deletedAt).Scan(&keyID)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := integrationDB.ExecContext(ctx, `DELETE FROM api_keys WHERE id=$1`, keyID)
			require.NoError(t, err)
		})
		switch key.name {
		case "own":
			ownKeyID = keyID
		case "other":
			otherKeyID = keyID
		}
	}

	repo := NewIntelligenceTestRepository(integrationDB)
	items, err := repo.ListAPIKeyOptions(ctx, userIDs[0])
	require.NoError(t, err)
	require.Len(t, items, 1, "other users, disabled, deleted, and unbound keys must be excluded")
	require.Equal(t, ownKeyID, items[0].ID)
	require.Equal(t, "own", items[0].Name)
	require.Equal(t, groupID, *items[0].GroupID)
	require.Equal(t, fixture, items[0].GroupName)

	items, err = repo.ListAPIKeyOptions(ctx, userIDs[1])
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, otherKeyID, items[0].ID)

	items, err = repo.ListAPIKeyOptions(ctx, 0)
	require.NoError(t, err)
	require.Empty(t, items, "an invalid user must never fall back to a global list")
}
