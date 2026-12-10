package obs

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/teru358/irl-live-keeper/internal/switcher"
)

// rawOBS は goobs を通さない素の接続。フレームの順を見るのに使う（goobs は応答とイベントを別の経路で渡す）。
type rawOBS struct {
	t *testing.T
	c *websocket.Conn
}

// rawFrame は相手から届いた1フレーム。op 5 はイベント、op 7 は要求への応答。
type rawFrame struct {
	Op int `json:"op"`
	D  struct {
		EventType     string         `json:"eventType"`
		EventData     map[string]any `json:"eventData"`
		RequestType   string         `json:"requestType"`
		RequestID     string         `json:"requestId"`
		RequestStatus struct {
			Result bool `json:"result"`
			Code   int  `json:"code"`
		} `json:"requestStatus"`
		ResponseData json.RawMessage `json:"responseData"`
	} `json:"d"`
}

// key は並びの比べに使う名前（応答は reply:要求の種類、イベントは event:イベントの種類）。
func (f rawFrame) key() string {
	if f.Op == 5 {
		return "event:" + f.D.EventType
	}
	return "reply:" + f.D.RequestType
}

// dialRaw は s へ素の接続をつなぎ、Identify（イベントを受ける）まで済ませる。
func dialRaw(t *testing.T, s *auxServer) *rawOBS {
	t.Helper()
	return dialRawSubs(t, s, 1)
}

// dialRawSubs は、eventSubscriptions を subs にして素の接続をつなぐ（0 はイベントを受けない）。
func dialRawSubs(t *testing.T, s *auxServer, subs int) *rawOBS {
	t.Helper()
	c, _, err := websocket.DefaultDialer.Dial("ws://"+s.srv.Listener.Addr().String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	r := &rawOBS{t: t, c: c}
	if hello := r.read(); hello.Op != 0 {
		t.Fatalf("Hello（op 0）が先に来るはずが op %d", hello.Op)
	}
	r.send(map[string]any{"op": 1, "d": map[string]any{"rpcVersion": 1, "eventSubscriptions": subs}})
	if id := r.read(); id.Op != 2 {
		t.Fatalf("Identified（op 2）のはずが op %d", id.Op)
	}
	return r
}

func (r *rawOBS) send(v any) {
	r.t.Helper()
	if err := r.c.WriteJSON(v); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rawOBS) read() rawFrame {
	r.t.Helper()
	_ = r.c.SetReadDeadline(time.Now().Add(3 * time.Second))
	var f rawFrame
	if err := r.c.ReadJSON(&f); err != nil {
		r.t.Fatalf("相手からの読み取り: %v", err)
	}
	return f
}

// request は要求を1つ送る（応答は読まない）。
func (r *rawOBS) request(id, typ string, data map[string]any) {
	r.t.Helper()
	if data == nil {
		data = map[string]any{}
	}
	r.send(map[string]any{"op": 6, "d": map[string]any{"requestType": typ, "requestId": id, "requestData": data}})
}

// frames は届いたフレームを n 個、届いた順に読む。
func (r *rawOBS) frames(n int) []rawFrame {
	r.t.Helper()
	out := make([]rawFrame, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, r.read())
	}
	return out
}

// keys は並びの比べ用に、フレームの名前を順に並べる。
func keys(fs []rawFrame) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.key())
	}
	return out
}

// sceneList は GetSceneList の応答（responseData）の、UUID から名前への対応。
func sceneList(t *testing.T, rep rawFrame) map[string]string {
	t.Helper()
	var d struct {
		Scenes []struct {
			Name string `json:"sceneName"`
			UUID string `json:"sceneUuid"`
		} `json:"scenes"`
	}
	if err := json.Unmarshal(rep.D.ResponseData, &d); err != nil {
		t.Fatalf("GetSceneList の応答: %v", err)
	}
	got := map[string]string{}
	for _, s := range d.Scenes {
		got[s.UUID] = s.Name
	}
	return got
}

// collFixture は、今の「ライブ」（Live・Wait）と、「練習」（Practice・Practice2）、「予備」（Spare）を持つ偽の OBS。
func collFixture(t *testing.T) (*auxServer, *fakeOBS) {
	t.Helper()
	s := newAuxServer(t)
	f := newFakeOBS()
	f.update(func(f *fakeOBS) {
		f.collection = "ライブ"
		f.scenes = []fakeScene{{UUID: "uuid-live", Name: "Live"}, {UUID: "uuid-wait", Name: "Wait"}}
	})
	f.addCollection("練習", fakeScene{UUID: "uuid-p1", Name: "Practice"}, fakeScene{UUID: "uuid-p2", Name: "Practice2"})
	f.addCollection("予備", fakeScene{UUID: "uuid-s1", Name: "Spare"})
	s.setHandler(f.handle)
	f.update(func(f *fakeOBS) { f.srv = s })
	return s, f
}

// switchTo は name へ切り替える要求を送り、続く3つのフレームを読む（順は changingFirst の印のとおり）。
func switchTo(r *rawOBS, name string) []rawFrame {
	r.request("sw", "SetCurrentSceneCollection", map[string]any{"sceneCollectionName": name})
	return r.frames(3)
}

func TestCollectionListShowsAllAndCurrent(t *testing.T) {
	s, _ := collFixture(t)
	r := dialRaw(t, s)
	r.request("l1", "GetSceneCollectionList", nil)
	rep := r.read()
	var d struct {
		Current string   `json:"currentSceneCollectionName"`
		List    []string `json:"sceneCollections"`
	}
	if err := json.Unmarshal(rep.D.ResponseData, &d); err != nil {
		t.Fatal(err)
	}
	if d.Current != "ライブ" {
		t.Fatalf("今のコレクション: %q", d.Current)
	}
	if want := []string{"ライブ", "練習", "予備"}; !slices.Equal(d.List, want) {
		t.Fatalf("一覧: %v（want %v）", d.List, want)
	}
}

// 既定の順は、応答のあとに Changing と Changed。
func TestCollectionSwitchDefaultOrder(t *testing.T) {
	s, _ := collFixture(t)
	r := dialRaw(t, s)
	fs := switchTo(r, "練習")
	if want := []string{"reply:SetCurrentSceneCollection", "event:CurrentSceneCollectionChanging", "event:CurrentSceneCollectionChanged"}; !slices.Equal(keys(fs), want) {
		t.Fatalf("順: %v（want %v）", keys(fs), want)
	}
	if !fs[0].D.RequestStatus.Result || fs[0].D.RequestStatus.Code != 100 {
		t.Fatalf("応答が成功でない: %+v", fs[0].D.RequestStatus)
	}
	if fs[1].D.EventData["sceneCollectionName"] != "ライブ" || fs[2].D.EventData["sceneCollectionName"] != "練習" {
		t.Fatalf("Changing は前の名前、Changed は新しい名前のはず: %v / %v", fs[1].D.EventData, fs[2].D.EventData)
	}
	// 切り替えたあとの地図の読み取りは、新しいコレクションのシーン（先頭が今のシーン）
	r.request("g1", "GetSceneList", nil)
	got := sceneList(t, r.read())
	if len(got) != 2 || got["uuid-p1"] != "Practice" || got["uuid-p2"] != "Practice2" {
		t.Fatalf("切替のあとの地図: %v", got)
	}
	r.request("c1", "GetCurrentProgramScene", nil)
	var cur struct {
		Name string `json:"sceneName"`
	}
	if err := json.Unmarshal(r.read().D.ResponseData, &cur); err != nil {
		t.Fatal(err)
	}
	if cur.Name != "Practice" {
		t.Fatalf("切替のあとの今のシーン: %q（先頭のはず）", cur.Name)
	}
	// 戻すと、ライブの地図（練習の地図は stored に残っている）に戻る
	fs = switchTo(r, "ライブ")
	if want := []string{"reply:SetCurrentSceneCollection", "event:CurrentSceneCollectionChanging", "event:CurrentSceneCollectionChanged"}; !slices.Equal(keys(fs), want) {
		t.Fatalf("戻すときの順: %v", keys(fs))
	}
	r.request("g2", "GetSceneList", nil)
	if got := sceneList(t, r.read()); len(got) != 2 || got["uuid-live"] != "Live" || got["uuid-wait"] != "Wait" {
		t.Fatalf("戻したあとの地図: %v", got)
	}
}

// 印を立てたときは、応答の前に Changing が来て、Changed は応答のあと。
func TestCollectionSwitchChangingBeforeReply(t *testing.T) {
	s, f := collFixture(t)
	f.update(func(f *fakeOBS) { f.changingFirst = true })
	r := dialRaw(t, s)
	fs := switchTo(r, "練習")
	if want := []string{"event:CurrentSceneCollectionChanging", "reply:SetCurrentSceneCollection", "event:CurrentSceneCollectionChanged"}; !slices.Equal(keys(fs), want) {
		t.Fatalf("順: %v（want %v）", keys(fs), want)
	}
}

// 一覧にない名前は 600 の失敗の応答。イベントは出ず、次の要求の応答がすぐ来る。
func TestCollectionSwitchUnknownNameFails(t *testing.T) {
	s, _ := collFixture(t)
	r := dialRaw(t, s)
	r.request("bad", "SetCurrentSceneCollection", map[string]any{"sceneCollectionName": "なし"})
	fs := r.frames(1)
	if fs[0].Op != 7 || fs[0].D.RequestStatus.Result || fs[0].D.RequestStatus.Code != 600 {
		t.Fatalf("600 の失敗のはずが %+v", fs[0].D.RequestStatus)
	}
	r.request("l1", "GetSceneCollectionList", nil)
	next := r.read()
	if next.key() != "reply:GetSceneCollectionList" || next.D.RequestID != "l1" {
		t.Fatalf("失敗のあとに別のフレームが来た: %s（id %s）", next.key(), next.D.RequestID)
	}
	var d struct {
		Current string `json:"currentSceneCollectionName"`
	}
	_ = json.Unmarshal(next.D.ResponseData, &d)
	if d.Current != "ライブ" {
		t.Fatalf("失敗なのに切り替わった: %q", d.Current)
	}
}

// シーンの改名は、名前だけを替えて UUID を替えない。SceneNameChanged が流れ、地図の読み取りに新しい名前が出る。
func TestRenameSceneKeepsUUID(t *testing.T) {
	s, f := collFixture(t)
	r := dialRaw(t, s)
	old, ok := f.renameScene("uuid-live", "Live改")
	if !ok || old != "Live" {
		t.Fatalf("改名: 前の名前 %q、見つかった %v", old, ok)
	}
	fs := r.frames(1)
	if fs[0].key() != "event:SceneNameChanged" {
		t.Fatalf("SceneNameChanged のはずが %s", fs[0].key())
	}
	ev := fs[0].D.EventData
	if ev["sceneUuid"] != "uuid-live" || ev["oldSceneName"] != "Live" || ev["sceneName"] != "Live改" {
		t.Fatalf("SceneNameChanged の中身: %v", ev)
	}
	r.request("g1", "GetSceneList", nil)
	got := sceneList(t, r.read())
	if len(got) != 2 || got["uuid-live"] != "Live改" || got["uuid-wait"] != "Wait" {
		t.Fatalf("改名のあとの地図: %v", got)
	}
}

// eventSubscriptions が 0 の接続（aux の接続）には、改名のイベントは流れない。
func TestRenameEventSkipsConnectionWithoutEvents(t *testing.T) {
	s, f := collFixture(t)
	quiet := dialRawSubs(t, s, 0)
	loud := dialRaw(t, s)
	if _, ok := f.renameScene("uuid-live", "Live改"); !ok {
		t.Fatal("改名する UUID が見つからない")
	}
	if fs := loud.frames(1); fs[0].key() != "event:SceneNameChanged" {
		t.Fatalf("受ける接続に SceneNameChanged が届かない: %s", fs[0].key())
	}
	// 改名のあとの最初のフレームが、この接続の応答のはず（イベントが混ざれば違う）
	quiet.request("g1", "GetSceneList", nil)
	if next := quiet.read(); next.key() != "reply:GetSceneList" {
		t.Fatalf("受けない接続にイベントが届いた: %s", next.key())
	}
}

// 製品の側: 別の接続から切り替えると、つなぎ直したあとの地図が新しいコレクションのものになる。
func TestProductMapFollowsSwitch(t *testing.T) {
	s, f := collFixture(t)
	h := startWSHarness(t, s, f, nil)
	h.awaitConnected(1)
	r := dialRaw(t, s)
	switchTo(r, "練習")
	evs := h.await("切替のあとの OBSConnected", func(evs []switcher.Event) bool {
		return countOf[switcher.OBSConnected](evs) >= 2
	})
	c, _ := lastOf[switcher.OBSConnected](evs)
	if c.Map == nil || c.Map.Collection != "練習" || c.Scene != "Practice" {
		t.Fatalf("切替のあとの地図: コレクション %v、今のシーン %q", c.Map, c.Scene)
	}
	if _, ok := c.Map.Scenes["uuid-p1"]; !ok || len(c.Map.Scenes) != 2 {
		t.Fatalf("地図のシーン: %v", c.Map.Scenes)
	}
}

// 製品の側: 改名は SceneMapChanged に新しい名前で出て、UUID は同じ。
func TestProductMapFollowsRename(t *testing.T) {
	s, f := collFixture(t)
	h := startWSHarness(t, s, f, nil)
	h.awaitConnected(1)
	f.renameScene("uuid-wait", "Wait改")
	h.await("改名のあとの地図", func(evs []switcher.Event) bool {
		for _, e := range evs {
			if m, ok := e.(switcher.SceneMapChanged); ok && m.Map != nil {
				if c, ok := m.Map.Scenes["uuid-wait"]; ok && c.Name == "Wait改" {
					return true
				}
			}
		}
		return false
	})
}
