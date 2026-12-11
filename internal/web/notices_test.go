package web

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/i18n"
)

// SI-10: POST /api/notices/seen と status の notices（表 notices-table v0.2 の NT-15）。

// seenBackend は core の代わり。SeenNotices の呼び出しを記録し、seen の更新を Snapshot に映す。
type seenBackend struct {
	*fakeBackend
	mu    sync.Mutex
	upto  []uint64
	err   error
	state string
}

func (b *seenBackend) SeenNotices(ctx context.Context, upto uint64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.upto = append(b.upto, upto)
	if b.err != nil {
		return b.err
	}
	n := &b.fakeBackend.snap.Notices
	n.Seen = min(max(n.Seen, upto), n.Latest)
	return nil
}

func (b *seenBackend) calls() []uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]uint64(nil), b.upto...)
}

func newSeenBackend(state string) *seenBackend {
	snap := sampleSnapshot()
	snap.OBS.CollectionState = state
	snap.Notices = core.Notices{Latest: 5, Seen: 3, Unread: 2, Items: []core.Notice{
		{ID: 5, Kind: "event", Message: i18n.Text("e5")}, {ID: 4, Kind: "condition", Message: i18n.New("obs.collection_unset"), Page: "settings"}}}
	return &seenBackend{fakeBackend: &fakeBackend{snap: snap}, state: state}
}

func postSeen(h http.Handler, body string, o reqOpt, method string) *httptest.ResponseRecorder {
	if method == "" {
		method = http.MethodPost
	}
	r := httptest.NewRequest(method, "/api/notices/seen", strings.NewReader(body))
	if !o.noAuth {
		r.SetBasicAuth("admin", testPass)
	}
	if o.header != nil {
		r.Header.Set(headerName, *o.header)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestNT15SeenAllStates(t *testing.T) {
	for _, state := range collectionStates {
		t.Run("NT-15 状態 "+state+": 正しい POST は200で、collection.locked にならず、OBS を呼ばない", func(t *testing.T) {
			b := newSeenBackend(state)
			w := postSeen(New(b, testPass), `{"upto":4}`, reqOpt{header: ok1}, "")
			if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"ok":true}` {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			if got := b.calls(); len(got) != 1 || got[0] != 4 {
				t.Errorf("SeenNotices への upto = %v", got)
			}
			if b.callCount() != 0 {
				t.Errorf("Command を呼んだ")
			}
		})
	}
}

func TestNT15SeenBadBodies(t *testing.T) {
	bad := map[string]string{
		"欠落":        `{}`,
		"null":      `{"upto":null}`,
		"文字列":       `{"upto":"5"}`,
		"小数":        `{"upto":1.5}`,
		"整数の小数表記":   `{"upto":5.0}`,
		"指数":        `{"upto":1e2}`,
		"負数":        `{"upto":-1}`,
		"範囲外":       `{"upto":18446744073709551616}`,
		"真偽":        `{"upto":true}`,
		"配列":        `{"upto":[1]}`,
		"未知のフィールド":  `{"upto":1,"x":2}`,
		"余分な JSON":  `{"upto":1} {"upto":2}`,
		"余分な文字":     `{"upto":1}x`,
		"空の本文":      ``,
		"オブジェクトでない": `5`,
		"壊れた JSON":  `{"upto":`,
		"上限を超える本文":  `{"upto":1}` + strings.Repeat(" ", noticesSeenBodyLimit-len(`{"upto":1}`)+1), // 正しい JSON に空白を足して 4097 bytes
	}
	for name, body := range bad {
		t.Run("NT-15 400 "+name, func(t *testing.T) {
			b := newSeenBackend("match")
			w := postSeen(New(b, testPass), body, reqOpt{header: ok1}, "")
			if w.Code != http.StatusBadRequest {
				t.Fatalf("%d %s, want 400", w.Code, w.Body.String())
			}
			if n := len(b.calls()); n != 0 {
				t.Errorf("400 なのに SeenNotices を呼んだ")
			}
			if errorCode(t, w) != "api.invalid" {
				t.Errorf("code = %q", errorCode(t, w))
			}
		})
	}
	t.Run("NT-15 本文がちょうど 4096 bytes（正しい JSON＋空白）なら成功、1 byte 超えると 400", func(t *testing.T) {
		exact := `{"upto":1}` + strings.Repeat(" ", noticesSeenBodyLimit-len(`{"upto":1}`))
		if len(exact) != 4096 {
			t.Fatalf("前提: len = %d", len(exact))
		}
		for _, tc := range []struct {
			name, body string
			want       int
		}{{"4096", exact, 200}, {"4097", exact + " ", 400}, {"先頭の空白で 4097", " " + exact, 400}} {
			b := newSeenBackend("match")
			if w := postSeen(New(b, testPass), tc.body, reqOpt{header: ok1}, ""); w.Code != tc.want {
				t.Errorf("%s: %d %s, want %d", tc.name, w.Code, w.Body.String(), tc.want)
			}
		}
	})
	t.Run("NT-15 upto=0 と uint64 の最大値は正しい", func(t *testing.T) {
		b := newSeenBackend("match")
		for _, body := range []string{`{"upto":0}`, `{"upto":18446744073709551615}`, ` {"upto":7}` + "\n"} {
			if w := postSeen(New(b, testPass), body, reqOpt{header: ok1}, ""); w.Code != 200 {
				t.Errorf("%s: %d %s", body, w.Code, w.Body.String())
			}
		}
		if got := b.calls(); len(got) != 3 || got[0] != 0 || got[1] != ^uint64(0) || got[2] != 7 {
			t.Errorf("calls = %v", got)
		}
	})
}

func TestNT15SeenAuthMethodStopped(t *testing.T) {
	t.Run("NT-15 GET は405、未認証は401、ヘッダなしは403", func(t *testing.T) {
		b := newSeenBackend("match")
		h := New(b, testPass)
		if w := postSeen(h, ``, reqOpt{header: ok1}, http.MethodGet); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "POST" {
			t.Errorf("GET = %d allow=%q", w.Code, w.Header().Get("Allow"))
		}
		if w := postSeen(h, `{"upto":1}`, reqOpt{noAuth: true, header: ok1}, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("未認証 = %d", w.Code)
		}
		if w := postSeen(h, `{"upto":1}`, reqOpt{}, ""); w.Code != http.StatusForbidden {
			t.Errorf("ヘッダなし = %d", w.Code)
		}
		if len(b.calls()) != 0 {
			t.Errorf("断ったのに SeenNotices を呼んだ")
		}
	})
	t.Run("NT-15 停止中・期限・取り消し・未対応の backend は503", func(t *testing.T) {
		for name, tc := range map[string]struct {
			err  error
			code string
		}{
			"停止中": {core.ErrStopped, "api.stopped"},
			"期限":  {context.DeadlineExceeded, "api.deadline"},
			"取消":  {context.Canceled, "api.canceled"},
		} {
			b := newSeenBackend("match")
			b.err = tc.err
			w := postSeen(New(b, testPass), `{"upto":1}`, reqOpt{header: ok1}, "")
			if w.Code != http.StatusServiceUnavailable || errorCode(t, w) != tc.code {
				t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
			}
		}
		b := newSeenBackend("match")
		b.err = errors.New("boom")
		if w := postSeen(New(b, testPass), `{"upto":1}`, reqOpt{header: ok1}, ""); w.Code != http.StatusInternalServerError {
			t.Errorf("その他 = %d", w.Code)
		}
		// SeenNotices を持たない backend
		plain := &fakeBackend{snap: sampleSnapshot()}
		if w := postSeen(New(plain, testPass), `{"upto":1}`, reqOpt{header: ok1}, ""); w.Code != http.StatusServiceUnavailable {
			t.Errorf("未対応 = %d", w.Code)
		}
	})
}

func TestNT15StatusAfterSeen(t *testing.T) {
	t.Run("NT-15 seen を進めたあとの status が、更新後の notices を返し、items が空なら [] になる", func(t *testing.T) {
		b := newSeenBackend("match")
		h := New(b, testPass)
		if w := postSeen(h, `{"upto":5}`, reqOpt{header: ok1}, ""); w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		w := do(t, h, http.MethodGet, "/api/status", reqOpt{})
		var m struct {
			Notices struct {
				Latest, Seen uint64
				Unread       int
				Items        []struct {
					ID      uint64
					Kind    string
					Message string
					Page    string
				}
			}
			LastError struct {
				NoticeID uint64 `json:"notice_id"`
			} `json:"last_error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		if m.Notices.Seen != 5 || m.Notices.Latest != 5 || len(m.Notices.Items) != 2 || m.Notices.Items[1].Message == "" {
			t.Errorf("notices = %+v", m.Notices)
		}
		if m.Notices.Items[1].Message != i18n.Render(i18n.JA, i18n.New("obs.collection_unset")) && m.Notices.Items[1].Message != i18n.Render(i18n.EN, i18n.New("obs.collection_unset")) {
			t.Errorf("文が言語に直っていない: %q", m.Notices.Items[1].Message)
		}
		// items が空でも null にしない
		empty := &fakeBackend{snap: core.Snapshot{}}
		w = do(t, New(empty, testPass), http.MethodGet, "/api/status", reqOpt{})
		var e map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &e)
		if items, ok := e["notices"].(map[string]any)["items"].([]any); !ok || len(items) != 0 {
			t.Errorf("空の items = %s, want []", w.Body.String())
		}
	})
}

func TestNT15SSEStatusHasNotices(t *testing.T) {
	t.Run("NT-15 SSE の status も同じ notices を運び、seen を進めたあとの値を読める", func(t *testing.T) {
		b := newSeenBackend("match")
		if err := b.SeenNotices(context.Background(), 5); err != nil {
			t.Fatal(err)
		}
		e := NewEvents(b, nil, nil)
		defer e.Close()
		srv := httptest.NewServer(NewWithEvents(b, testPass, 8787, NewAuth(nil), e))
		defer srv.Close()
		req, _ := http.NewRequest("GET", srv.URL+"/api/events?topics=status", nil)
		req.SetBasicAuth("admin", testPass)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		got := make(chan map[string]any, 1)
		go func() {
			sc := bufio.NewScanner(resp.Body)
			sc.Buffer(make([]byte, 1<<20), 1<<20)
			for sc.Scan() {
				if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
					var v map[string]any
					if json.Unmarshal([]byte(data), &v) == nil && v["notices"] != nil {
						got <- v
						return
					}
				}
			}
			got <- nil
		}()
		select {
		case v := <-got:
			n, _ := v["notices"].(map[string]any)
			if n == nil || n["seen"] != float64(5) || n["unread"] != float64(2) {
				t.Fatalf("SSE の notices = %v", v)
			}
			if items, ok := n["items"].([]any); !ok || len(items) != 2 {
				t.Errorf("items = %v", n["items"])
			}
		case <-time.After(10 * time.Second):
			t.Fatal("status を受けられない")
		}
	})
}
