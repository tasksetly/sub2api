package repository

import (
	"context"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/setting"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *settingRepository) WithSMTPPoolUpdate(ctx context.Context, fn func(context.Context) error) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	// Ent expects RETURNING id even on conflict. Ignore keeps the stored value
	// and returns its ID; DO NOTHING would produce sql.ErrNoRows instead.
	if err := client.Setting.Create().SetKey(service.SettingKeySMTPPool).SetValue("{}").
		OnConflictColumns(setting.FieldKey).Ignore().Exec(ctx); err != nil {
		return err
	}
	if _, err := client.Setting.Query().Where(setting.KeyEQ(service.SettingKeySMTPPool)).ForUpdate().Only(ctx); err != nil {
		return err
	}
	if err := fn(ent.NewTxContext(ctx, tx)); err != nil {
		return err
	}
	return tx.Commit()
}
