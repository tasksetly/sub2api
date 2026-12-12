//go:build integration

package repository

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestSMTPPoolTransactionsSerializeAndRollback(t *testing.T) {
	repo := &settingRepository{client: testEntClient(t)}
	ctx := context.Background()
	before, err := repo.GetValue(ctx, service.SettingKeySMTPPool)
	require.True(t, err == nil || errors.Is(err, service.ErrSettingNotFound))
	t.Cleanup(func() {
		if errors.Is(err, service.ErrSettingNotFound) {
			require.NoError(t, repo.Delete(ctx, service.SettingKeySMTPPool))
		} else {
			require.NoError(t, repo.Set(ctx, service.SettingKeySMTPPool, before))
		}
	})
	require.NoError(t, repo.Set(ctx, service.SettingKeySMTPPool, "0"))
	results := make(chan error, 20)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- repo.WithSMTPPoolUpdate(ctx, func(txCtx context.Context) error {
				raw, err := repo.GetValue(txCtx, service.SettingKeySMTPPool)
				if err != nil {
					return err
				}
				n, err := strconv.Atoi(raw)
				if err != nil {
					return err
				}
				return repo.Set(txCtx, service.SettingKeySMTPPool, strconv.Itoa(n+1))
			})
		}()
	}
	wg.Wait()
	close(results)
	for result := range results {
		require.NoError(t, result)
	}
	raw, readErr := repo.GetValue(ctx, service.SettingKeySMTPPool)
	require.NoError(t, readErr)
	require.Equal(t, "20", raw)
	rejected := errors.New("reject write")
	require.ErrorIs(t, repo.WithSMTPPoolUpdate(ctx, func(txCtx context.Context) error {
		if err := repo.Set(txCtx, service.SettingKeySMTPPool, "21"); err != nil {
			return err
		}
		return rejected
	}), rejected)
	raw, readErr = repo.GetValue(ctx, service.SettingKeySMTPPool)
	require.NoError(t, readErr)
	require.Equal(t, "20", raw)
}
