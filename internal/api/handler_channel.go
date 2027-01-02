package api

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/username/zlftr/internal/platform"
)

// accountChannelHandler membaca langsung dari platform, tidak disimpan di SQLite.
func accountChannelHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var plat, externalID string
		var accessEnc []byte
		err := d.DB.QueryRowContext(r.Context(), `SELECT platform, external_account_id, access_token_enc FROM accounts WHERE id = ?`, chi.URLParam(r, "id")).Scan(&plat, &externalID, &accessEnc)
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "akun tidak ditemukan"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		provider, _ := d.Providers.Get(plat)
		reader, ok := provider.(platform.ChannelProvider)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "isi channel " + plat + " belum bisa dibaca"})
			return
		}
		token, err := d.Cipher.Decrypt(accessEnc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal dekripsi token"})
			return
		}
		ch, err := reader.FetchChannel(r.Context(), token, externalID)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, ch)
	}
}
