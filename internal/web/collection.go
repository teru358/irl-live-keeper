package web

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/teru358/irl-live-keeper/internal/i18n"
	"github.com/teru358/irl-live-keeper/internal/obs"
)

// 第4.5節: 未指定と不一致の間は、カメラ・シーン切替・ソースの3ページに関わる API を断る。
// 状態は core の Snapshot の collection_state で決める（Machine の門の控えは読まない）。
// 未接続・古い OBS・一致は通す。空（世代がまだない）は分からないので通す。

const (
	collectionUnset    = "unset"
	collectionMismatch = "mismatch"
)

// collectionLockedState は、collection_state が API を断る状態（未指定・不一致）かどうか。
func collectionLockedState(state string) bool {
	return state == collectionUnset || state == collectionMismatch
}

// collectionLockedNow は、最新の Snapshot で、今 API を断る状態（未指定・不一致）かどうか。
// 入口の検査（web.go）は本文を読む前の1回だけなので、本文を受け取り終えたあとの書き込みの直前に、
// ソースの書き込みの各ハンドラがこの関数でもう一度確かめる（本文の送信が長いと、その間に状態が変わりうる）。
func collectionLockedNow(b Backend) bool {
	return collectionLockedState(b.Snapshot().OBS.CollectionState)
}

// writeCollectionLocked は専用の code（collection.locked）の断りを返す。画面はこの code を受けたら、
// エラーを出さずにページが閉じたものとして扱う。
func writeCollectionLocked(w http.ResponseWriter, lang i18n.Lang) {
	writeError(w, http.StatusConflict, lang, i18n.New("collection.locked"))
}

// refusedWhileCollectionLocked は、method の path の API を断る対象かどうか。
// ソースの API は、書き込み（GET・HEAD 以外のメソッド）だけ断る。読み取りの GET は通す
// （spec 第4.5節は「ソースの作成・削除・改名・保存」を断り、通す API は「書き込まないもの」）。
// /api/sources/test-obs は PUT・DELETE だけを受け付け、GET は 405 で OBS に何も書かないので、書き込みと同じ規則でよい。
// 設定の API（/api/settings 系）は、ページや対象を見て決めるので、ここでは扱わない。
func refusedWhileCollectionLocked(method, path string) bool {
	switch path {
	case "/api/obs/scene", "/api/standby/on", "/api/standby/off", "/api/cameras/show-all":
		return true
	case "/api/sources/preview", "/api/sources/frame", "/api/sources/test-obs/alive":
		return false // 書き込まないもの。未指定・不一致の間にも使う
	}
	if method == http.MethodGet || method == http.MethodHead {
		return false
	}
	return isSourcesPath(path) || isSourceFilesAPI(path) || path == "/api/source-values"
}

// 第4.6節の一覧と戻す。core（と、世代を包む pageBackend）がこの形で渡す。
type collectionList interface {
	CollectionList() (obs.CollectionList, error)
}
type collectionSwitch interface {
	SwitchCollection(name string) (obs.CollectionSwitchResult, error)
}

// serveCollections は GET /api/obs/collections。OBS のコレクションの一覧（OBS の並び）と今の名前。
// status には載せず、要るときに補助の接続で読む（/api/obs/scenes と同じ）。
func serveCollections(w http.ResponseWriter, b Backend, lang i18n.Lang) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := b.(collectionList)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, lang, i18n.New("api.disconnected"))
		return
	}
	list, err := a.CollectionList()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, lang, i18n.New("api.disconnected"))
		return
	}
	names := list.Names
	if names == nil {
		names = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"current": list.Current, "collections": names})
}

// serveCollectionSwitch は POST /api/obs/collection（「OBS を戻す」）。人が押したときだけ送る。
// 切替が始まると本体は補助の接続を落とすので、応答が戻る前に落ちることがある。そこで、送れたら受け付け
// （202）とする。送ったあとの不確かと期限切れも受け付け。断るのは、送れなかったときと、OBS の断りだけ。
func serveCollectionSwitch(w http.ResponseWriter, r *http.Request, b Backend, lang i18n.Lang) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := b.(collectionSwitch)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, lang, i18n.New("api.disconnected"))
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&body) != nil || d.Decode(new(any)) != io.EOF || body.Name == "" {
		writeError(w, http.StatusBadRequest, lang, i18n.New("api.invalid", "reason", "name"))
		return
	}
	result, _ := a.SwitchCollection(body.Name)
	requestLogger(r).Info("scene collection switch requested", "collection", body.Name, "result", result.String(), "source", sourceKind(r))
	switch result {
	case obs.CollectionSwitchAccepted:
		writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
	case obs.CollectionSwitchNotFound:
		writeError(w, http.StatusNotFound, lang, i18n.New("api.collection_missing", "name", body.Name))
	case obs.CollectionSwitchRejected:
		writeError(w, http.StatusBadGateway, lang, i18n.New("api.collection_failed"))
	default: // CollectionSwitchNotSent と、分からない値。OBS には届いていない
		writeError(w, http.StatusServiceUnavailable, lang, i18n.New("api.disconnected"))
	}
}

// settingsPageRefusedWhileLocked は、保存・プレビューのページが、未指定・不一致の間に断る対象か。
func settingsPageRefusedWhileLocked(page string) bool {
	return page == "cameras" || page == "switching"
}
