package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
)

// noticesSeenBodyLimit は /api/notices/seen の本文の上限（バイト）。
const noticesSeenBodyLimit = 4096

// noticesSeen は既読を進める backend の口（core.Core）。Backend の静的な形には入れず、小さな optional interface にする
// （pageBackend は明示的に転送する）。
type noticesSeen interface {
	SeenNotices(ctx context.Context, upto uint64) error
}

// serveNoticesSeen は POST /api/notices/seen（本文 {"upto":42}）。認証と X-IRL-Live-Keeper は呼び出し側が確かめ済み。
// upto は0以上の整数（uint64）だけを受け付ける。小数・負数・範囲外・欠落・null・文字列・未知のフィールド・
// 余分な JSON・上限を超える本文は 400。どのコレクションの状態でも通し、OBS を呼ばない。
// 成功は 200 {"ok":true}。未対応の backend・停止中・ctx の終了は 503。
func serveNoticesSeen(w http.ResponseWriter, r *http.Request, b Backend, lang i18n.Lang) {
	w.Header().Set("Cache-Control", "no-store")
	var body struct {
		Upto *uint64 `json:"upto"` // nil は欠落か null
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, noticesSeenBodyLimit))
	d.DisallowUnknownFields()
	if d.Decode(&body) != nil || d.Decode(new(any)) != io.EOF || body.Upto == nil {
		writeError(w, http.StatusBadRequest, lang, i18n.New("api.invalid", "reason", "upto"))
		return
	}
	a, ok := b.(noticesSeen)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, lang, i18n.New("api.stopped"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), commandTimeout)
	defer cancel()
	if err := a.SeenNotices(ctx, *body.Upto); err != nil {
		code, message := http.StatusInternalServerError, i18n.New("api.internal")
		switch {
		case errors.Is(err, core.ErrStopped):
			code, message = http.StatusServiceUnavailable, i18n.New("api.stopped")
		case errors.Is(err, context.DeadlineExceeded):
			code, message = http.StatusServiceUnavailable, i18n.New("api.deadline")
		case errors.Is(err, context.Canceled):
			code, message = http.StatusServiceUnavailable, i18n.New("api.canceled")
		}
		writeError(w, code, lang, message)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
