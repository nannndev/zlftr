package worker

import (
	"context"
	"log"

	"github.com/username/zlftr/internal/api"
)

// refreshExpiringTokens memperbarui OAuth token akun aktif yang akan kadaluwarsa dalam 24 jam ke depan.
func (s *Scheduler) refreshExpiringTokens(ctx context.Context) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, platform, display_name, access_token_enc, refresh_token_enc
		FROM accounts
		WHERE status = 'active'
		  AND token_expires_at IS NOT NULL
		  AND datetime(token_expires_at) < datetime('now', '+24 hours')
	`)
	if err != nil {
		log.Printf("refresher query error: %v", err)
		return
	}

	type accRow struct {
		id         string
		platform   string
		name       string
		accessEnc  []byte
		refreshEnc []byte
	}
	var list []accRow
	for rows.Next() {
		var r accRow
		if err := rows.Scan(&r.id, &r.platform, &r.name, &r.accessEnc, &r.refreshEnc); err == nil {
			list = append(list, r)
		}
	}
	_ = rows.Close()

	for _, acc := range list {
		provider, ok := s.providers.Get(acc.platform)
		if !ok || !provider.IsConfigured() {
			continue
		}

		curAccess, err := s.cipher.Decrypt(acc.accessEnc)
		if err != nil {
			log.Printf("refresher gagal dekripsi access_token akun %s: %v", acc.id, err)
			continue
		}
		var curRefresh string
		if len(acc.refreshEnc) > 0 {
			curRefresh, _ = s.cipher.Decrypt(acc.refreshEnc)
		}

		bundle, err := provider.RefreshToken(ctx, curAccess, curRefresh)
		if err != nil {
			log.Printf("refresh token akun %s (%s) gagal: %v", acc.name, acc.platform, err)
			_, _ = s.db.ExecContext(ctx, `UPDATE accounts SET status = 'expired', updated_at = CURRENT_TIMESTAMP WHERE id = ?`, acc.id)
			s.broker.Publish(api.Event{
				Type:    "account.expired",
				Payload: map[string]any{"id": acc.id, "platform": acc.platform, "display_name": acc.name},
			})
			continue
		}

		newAccessEnc, err := s.cipher.Encrypt(bundle.AccessToken)
		if err != nil {
			continue
		}
		var newRefreshEnc []byte
		if bundle.RefreshToken != "" {
			newRefreshEnc, _ = s.cipher.Encrypt(bundle.RefreshToken)
		} else {
			newRefreshEnc = acc.refreshEnc
		}

		_, err = s.db.ExecContext(ctx, `
			UPDATE accounts
			SET access_token_enc = ?,
			    refresh_token_enc = ?,
			    token_expires_at = ?,
			    status = 'active',
			    updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, newAccessEnc, newRefreshEnc, bundle.ExpiresAt.UTC().Format(sqliteTimeLayout), acc.id)
		if err == nil {
			log.Printf("token akun %s (%s) berhasil diperbarui", acc.name, acc.platform)
			s.broker.Publish(api.Event{
				Type:    "account.refreshed",
				Payload: map[string]any{"id": acc.id, "platform": acc.platform, "display_name": acc.name},
			})
		}
	}
}
