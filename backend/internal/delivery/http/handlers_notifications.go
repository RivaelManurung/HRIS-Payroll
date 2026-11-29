package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

type notificationView struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	IsRead    bool      `json:"is_read"`
	Link      string    `json:"link"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) HandleListNotifications(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)

	rows, err := s.DB.Query(`
		SELECT id::text, title, COALESCE(message, ''), is_read, created_at, COALESCE(metadata_json->>'link', CASE WHEN metadata_json ? 'request_id' THEN '/portal/requests' ELSE '' END)
		FROM notifications WHERE user_id = $1
		ORDER BY created_at DESC LIMIT 20`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat notifikasi")
		return
	}
	defer rows.Close()

	list := []notificationView{}
	for rows.Next() {
		var n notificationView
		if err := rows.Scan(&n.ID, &n.Title, &n.Message, &n.IsRead, &n.CreatedAt, &n.Link); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat notifikasi")
			return
		}
		list = append(list, n)
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) HandleReadAllNotifications(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	if _, err := s.DB.Exec(`UPDATE notifications SET is_read = TRUE WHERE user_id = $1 AND is_read = FALSE`, claims.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memperbarui notifikasi")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Semua notifikasi ditandai dibaca"})
}

func (s *Server) HandleReadNotification(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	res, err := s.DB.Exec(`UPDATE notifications SET is_read = TRUE WHERE id = $1::uuid AND user_id = $2`, chi.URLParam(r, "id"), claims.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Permintaan tidak valid")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Notifikasi tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Notifikasi ditandai dibaca"})
}
