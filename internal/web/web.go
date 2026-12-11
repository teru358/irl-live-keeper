package web

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/obs"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/switcher"
)

type loggerKey struct{}

func requestLogger(r *http.Request) *slog.Logger {
	if l, ok := r.Context().Value(loggerKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}

const commandTimeout = 5 * time.Second

const (
	username        = "admin"
	headerName      = "X-IRL-Live-Keeper"
	challenge       = `Basic realm="irl-live-keeper"`
	jsonContentType = "application/json; charset=utf-8"
)

// Backend は API が参照する状態と操作を提供する。
type Backend interface {
	Snapshot() core.Snapshot
	Command(ctx context.Context, kind switcher.CommandKind) error
}

// New は管理用の JSON API を返す。
func apiHandler(b Backend, events *Events, defaultLang ...i18n.Lang) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := i18n.Select(r.URL.Query().Get("lang"), r.Header.Get("Accept-Language"), defaultLang...)
		kind, method, known := route(r.URL.Path)
		if isSourcesPath(r.URL.Path) {
			method = r.Method
			if !sourcesMethod(r.URL.Path, r.Method) {
				method = "GET"
				if _, rename := renameTarget(r.URL.Path); rename {
					method = "POST"
				}
			}
		}
		if isSourceFilesAPI(r.URL.Path) {
			method = sourceFilesMethod(r.URL.Path, r.Method)
			if method == "" {
				method = http.MethodGet
			}
			known = true
		}
		if r.URL.Path == "/api/settings" && r.Method == http.MethodPut {
			method = http.MethodPut
		}
		if !known {
			writeError(w, http.StatusNotFound, lang, i18n.New("api.not_found"))
			return
		}

		if r.Method != method {
			w.Header().Set("Allow", method)
			writeError(w, http.StatusMethodNotAllowed, lang, i18n.New("api.method"))
			return
		}

		if (method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete) && r.Header.Get(headerName) != "1" {
			writeError(w, http.StatusForbidden, lang, i18n.New("api.forbidden"))
			return
		}

		// 未指定・不一致の間は、3ページに関わる API を断る（第4.5節。設定の API は serveSettings の中で決める）。
		if refusedWhileCollectionLocked(r.Method, r.URL.Path) && collectionLockedNow(b) {
			writeCollectionLocked(w, lang)
			return
		}

		if isSourcesPath(r.URL.Path) {
			if r.URL.Path == "/api/source-values" {
				serveSourceValues(w, r, b, events, lang)
				return
			}
			if serveSimulation(w, r, b, events, lang) {
				return
			}
			serveSources(w, r, b, events, lang)
			return
		}
		if isSourceFilesAPI(r.URL.Path) {
			serveSourceFilesAPI(w, r, b, events, lang)
			return
		}

		if r.URL.Path == "/api/settings" || r.URL.Path == "/api/settings/preview" || r.URL.Path == "/api/settings/regenerate" {
			serveSettings(w, r, b, lang)
			return
		}

		if r.URL.Path == "/api/obs/scenes" || r.URL.Path == "/api/obs/scene" {
			serveScenes(w, r, b, lang)
			return
		}
		if r.URL.Path == "/api/obs/collections" {
			serveCollections(w, b, lang)
			return
		}
		if r.URL.Path == "/api/obs/collection" {
			serveCollectionSwitch(w, r, b, lang)
			return
		}
		if r.URL.Path == "/api/obs/inputs" {
			serveInputs(w, b, lang)
			return
		}
		if r.URL.Path == "/api/notices/seen" {
			serveNoticesSeen(w, r, b, lang)
			return
		}
		if r.URL.Path == "/api/sender" {
			w.Header().Set("Cache-Control", "no-store")
			if provider, ok := b.(interface{ Sender() SenderSettings }); ok {
				writeJSON(w, 200, provider.Sender())
			} else {
				writeJSON(w, 503, map[string]string{"error": i18n.Render(lang, i18n.New("api.stopped"))})
			}
			return
		}

		if r.URL.Path == "/api/status" {
			snapshot := b.Snapshot()
			if snapshot.OBS.Warnings == nil {
				snapshot.OBS.Warnings = []i18n.Msg{}
			}
			snapshot.Cameras = slices.Clone(snapshot.Cameras) // 共有の列を書き換えない
			for i := range snapshot.Cameras {
				if snapshot.Cameras[i].Sources == nil {
					snapshot.Cameras[i].Sources = []string{}
				}
			}
			writeJSON(w, http.StatusOK, statusValue(b, snapshot.Render(lang)))
			return
		}

		if r.URL.Path == "/api/restart" {
			if b, ok := b.(interface{ RestartHTTP() (int, error) }); ok {
				code, err := b.RestartHTTP()
				if err != nil {
					writeError(w, code, lang, i18n.New("api.internal"))
					return
				}
				writeJSON(w, code, map[string]bool{"ok": true})
				return
			}
			writeError(w, 503, lang, i18n.New("api.stopped"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), commandTimeout)
		defer cancel()
		if err := b.Command(ctx, kind); err != nil {
			code := http.StatusInternalServerError
			message := i18n.New("api.internal")
			var invalid switcher.ErrInvalidState
			var disconnected switcher.ErrNotConnected
			switch {
			case errors.As(err, &invalid):
				code, message = http.StatusConflict, invalid.Message()
			case errors.As(err, &disconnected):
				code, message = http.StatusServiceUnavailable, i18n.New("api.disconnected")
			case errors.Is(err, core.ErrStopped), errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
				code = http.StatusServiceUnavailable
				switch {
				case errors.Is(err, core.ErrStopped):
					message = i18n.New("api.stopped")
				case errors.Is(err, context.DeadlineExceeded):
					message = i18n.New("api.deadline")
				default:
					message = i18n.New("api.canceled")
				}
			}
			writeError(w, code, lang, message)
			return
		}

		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

func route(path string) (switcher.CommandKind, string, bool) {
	if isSourceFilesAPI(path) {
		return 0, http.MethodGet, true
	}
	if isSourcesPath(path) {
		return 0, http.MethodGet, true
	}
	switch path {
	case "/api/settings":
		return 0, http.MethodGet, true
	case "/api/phone-link":
		return 0, http.MethodPost, true
	case "/api/settings/preview":
		return 0, http.MethodPost, true
	case "/api/settings/regenerate":
		return 0, http.MethodPost, true
	case "/api/sender", "/api/obs/scenes", "/api/obs/inputs", "/api/obs/collections", "/api/events", "/api/status":
		return 0, http.MethodGet, true
	case "/api/obs/scene", "/api/obs/collection":
		return 0, http.MethodPost, true
	case "/api/restart", "/api/notices/seen":
		return 0, http.MethodPost, true
	case "/api/stream/start":
		return switcher.CmdStreamStart, http.MethodPost, true
	case "/api/stream/stop":
		return switcher.CmdStreamStop, http.MethodPost, true
	case "/api/standby/on":
		return switcher.CmdStandbyOn, http.MethodPost, true
	case "/api/standby/off":
		return switcher.CmdStandbyOff, http.MethodPost, true
	case "/api/cameras/show-all":
		// カメラのソースをすべて表示に戻す（0b）。OBS に未接続なら 503、終了中なら 409。
		return switcher.CmdShowAllCameras, http.MethodPost, true
	default:
		return 0, "", false
	}
}

func serveInputs(w http.ResponseWriter, b Backend, lang i18n.Lang) {
	a, ok := b.(interface{ Inputs() ([]obs.Input, error) })
	if !ok {
		writeError(w, http.StatusServiceUnavailable, lang, i18n.New("api.disconnected"))
		return
	}
	list, err := a.Inputs()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, lang, i18n.New("api.disconnected"))
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func authorized(r *http.Request, password string) bool {
	if password == "" {
		return false
	}
	user, pass, ok := r.BasicAuth()
	if !ok {
		user, pass = "", ""
	}
	// 長さで比較の時間が変わらないよう、どちらも SHA-256 にしてから比べる。
	userOK := equalHashed(user, username)
	passOK := equalHashed(pass, password)
	return userOK&passOK == 1
}

func equalHashed(a, b string) int {
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:])
}

func writeError(w http.ResponseWriter, status int, lang i18n.Lang, message i18n.Msg) {
	body := map[string]string{"error": i18n.Render(lang, message), "code": message.Code}
	// 受け付けられない理由（api.invalid の中の reason）の文の名前。画面が理由で知らせを分ける（S2-101b）。
	if reason, ok := message.Values["reason"].(i18n.Msg); ok && strings.HasPrefix(reason.Code, "api.reason_") {
		body["reason"] = reason.Code
	}
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", jsonContentType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// statusValue は世代の表示情報を API と SSE に同じ形で加える。
func statusValue(b Backend, value any) any {
	raw, _ := json.Marshal(value)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	if extra, ok := b.(interface{ DisplayStatus() map[string]any }); ok {
		for k, v := range extra.DisplayStatus() {
			// 同じ名前の入れ物（obs）は、中身を足す（本体の値を消さない）。
			if add, ok := v.(map[string]any); ok {
				if base, ok := out[k].(map[string]any); ok {
					for name, value := range add {
						base[name] = value
					}
					continue
				}
			}
			out[k] = v
		}
	}
	return out
}

func serveScenes(w http.ResponseWriter, r *http.Request, b Backend, lang i18n.Lang) {
	a, ok := b.(interface {
		Scenes() ([]obs.Scene, error)
		SelectScene(context.Context, string) error
	})
	if !ok {
		writeError(w, 503, lang, i18n.New("api.disconnected"))
		return
	}
	var err error
	if r.Method == http.MethodGet {
		var list []obs.Scene
		list, err = a.Scenes()
		if err == nil {
			writeJSON(w, 200, list)
			return
		}
	} else {
		var body struct {
			UUID string `json:"scene_uuid"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&body) != nil || body.UUID == "" {
			writeError(w, 400, lang, i18n.New("api.invalid", "reason", "scene_uuid"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), commandTimeout)
		defer cancel()
		name := ""
		if scenes, e := a.Scenes(); e == nil {
			for _, scene := range scenes {
				if scene.UUID == body.UUID {
					name = scene.Name
					break
				}
			}
		}
		requestLogger(r).Info("scene selected from admin page", "scene", name, "scene_uuid", body.UUID, "source", sourceKind(r))
		err = a.SelectScene(ctx, body.UUID)
		if err == nil {
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
	}
	// 門が断った（SI-6）。閉じている間は SI-7 の入口の断りと同じ形（409 collection.locked）、停止中は Command の
	// 受け付けない理由と同じ形（409 api.invalid、reason api.reason_stopping）。「未接続」の 503 にしない
	var invalid switcher.ErrInvalidState
	if errors.As(err, &invalid) {
		if invalid.Reason == switcher.ReasonCollectionLocked {
			writeCollectionLocked(w, lang)
			return
		}
		writeError(w, http.StatusConflict, lang, invalid.Message())
		return
	}
	code, msg := 503, "api.disconnected"
	switch {
	case errors.Is(err, obs.ErrAuxRejected):
		code, msg = 502, "api.scene_failed"
	case errors.Is(err, core.ErrSceneMissing):
		code, msg = 404, "api.scene_missing"
	case errors.Is(err, obs.ErrAuxUncertain), errors.Is(err, obs.ErrAuxNotSent), errors.Is(err, obs.ErrAuxUnavailable), errors.Is(err, obs.ErrAuxClosed), errors.Is(err, obs.ErrAuxTimeout), errors.Is(err, obs.ErrAuxMismatch), errors.Is(err, core.ErrStopped), errors.Is(err, context.DeadlineExceeded):
		code, msg = 503, "api.disconnected"
	}
	writeError(w, code, lang, i18n.New(msg))
}
