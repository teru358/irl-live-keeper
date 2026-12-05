package sources

import (
	"fmt"
	"github.com/teru358/irl-live-keeper/internal/core"
	"github.com/teru358/irl-live-keeper/internal/scenemap"
	"github.com/teru358/irl-live-keeper/internal/sources/template"
	"math"
	"sort"
	"strings"
	"time"
)

// CameraSim は1台のカメラの回線の差し替え。State は OK / LOW / DOWN。Kbps が nil なら状態の決まった値（OK 4200、LOW 600、DOWN 0）。
// 状態と kbps の組み合わせは調べない（OK で 300 も入れられる）。
type CameraSim struct {
	State string   `json:"state"`
	Kbps  *float64 `json:"kbps,omitempty"`
}

// Simulation は表示だけの差し替え（第9章「回線の状況のテスト」）。
// カメラごとの回線と、待機・配信の軸は、それぞれ別の値だけを決める。Cameras に書かないカメラと、空か "actual" の軸は実際の値のまま。
type Simulation struct {
	Cameras map[string]CameraSim `json:"cameras,omitempty"`
	Standby string               `json:"standby,omitempty"`
	Stream  string               `json:"stream,omitempty"`
}

func (c CameraSim) valid() bool {
	if _, ok := stateKbps[c.State]; !ok {
		return false
	}
	return c.Kbps == nil || !(math.IsNaN(*c.Kbps) || math.IsInf(*c.Kbps, 0) || *c.Kbps < 0)
}

const actualChoice = "actual"

var stateKbps = map[string]float64{"OK": 4200, "LOW": 600, "DOWN": 0}

func axisChoice(v string, choices ...string) (string, bool) {
	if v == "" {
		return actualChoice, true
	}
	for _, c := range append(choices, actualChoice) {
		if v == c {
			return v, true
		}
	}
	return "", false
}

func (sim Simulation) cameraNames() string {
	if len(sim.Cameras) == 0 {
		return actualChoice
	}
	ids := make([]string, 0, len(sim.Cameras))
	for id := range sim.Cameras {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for i, id := range ids {
		ids[i] = id + "=" + sim.Cameras[id].State
	}
	return strings.Join(ids, " ")
}

// SameChoices は選びが同じか（ログで状況が変わったかを見るため。kbps は見ない）。
func (sim Simulation) SameChoices(o Simulation) bool {
	return fmt.Sprint(sim.LogFields()) == fmt.Sprint(o.LogFields())
}

// LogFields はログに書く状況の名前（値は書かない）。
func (sim Simulation) LogFields() []any {
	standby, _ := axisChoice(sim.Standby, "none", "auto")
	stream, _ := axisChoice(sim.Stream, "streaming", "offline")
	return []any{"cameras", sim.cameraNames(), "standby", standby, "stream", stream}
}

// Apply は実際の値に差し替えを当てる。s は変えない。s にないカメラの id は無視する（設定から消えたカメラ）。
func (sim Simulation) Apply(s core.Snapshot, now time.Time, stats map[string]template.Value) (map[string]template.Value, error) {
	standby, ok2 := axisChoice(sim.Standby, "none", "auto")
	stream, ok3 := axisChoice(sim.Stream, "streaming", "offline")
	if !ok2 || !ok3 {
		return nil, fmt.Errorf("invalid simulation axis")
	}
	for _, c := range sim.Cameras {
		if !c.valid() {
			return nil, fmt.Errorf("invalid camera simulation")
		}
	}
	v := Values(s, now, stats)
	defs := Definitions(s)
	set := func(n string, x any) error {
		d, ok := defs[n]
		if !ok || n == "now" {
			return fmt.Errorf("unknown simulation value: %s", n)
		}
		a := template.Value{Type: d.Type, Defined: x != nil}
		if x != nil {
			switch d.Type {
			case template.String:
				var ok bool
				a.String, ok = x.(string)
				if !ok {
					return fmt.Errorf("invalid %s", n)
				}
			case template.Bool:
				var ok bool
				a.Bool, ok = x.(bool)
				if !ok {
					return fmt.Errorf("invalid %s", n)
				}
			default:
				var ok bool
				a.Number, ok = x.(float64)
				if !ok {
					return fmt.Errorf("invalid %s", n)
				}
			}
		}
		v[n] = a
		return nil
	}
	put := func(n string, x any) { _ = set(n, x) }
	if len(sim.Cameras) == 0 && standby == actualChoice && stream == actualChoice {
		return v, nil
	}
	put("obs.connected", true)
	put("obs.fps", float64(60))
	put("obs.render_skipped", float64(0))
	put("mediamtx.state", "running")

	monitored, standbyScene := scenesFor(s)
	if len(sim.Cameras) > 0 {
		effective := map[string]string{}
		for _, c := range s.Cameras {
			effective[c.ID] = c.State
			cs, ok := sim.Cameras[c.ID]
			if !ok {
				continue
			}
			effective[c.ID] = cs.State
			p := "srt"
			if c.Online && c.Protocol != "" {
				p = c.Protocol
			}
			kbps, online := stateKbps[cs.State], cs.State != "DOWN"
			if cs.Kbps != nil {
				kbps = *cs.Kbps
			}
			if !online {
				p = ""
			}
			prefix := c.ID + "."
			put(prefix+"state", cs.State)
			put(prefix+"kbps", kbps)
			put(prefix+"online", online)
			if p == "" {
				put(prefix+"protocol", nil)
			} else {
				put(prefix+"protocol", p)
			}
			put(prefix+"state_for", float64(12))
			sp := prefix + "srt."
			for _, n := range []string{"rtt", "loss", "mbps"} {
				put(sp+n, nil)
			}
			if p == "srt" {
				rtt, loss := float64(250), 0.05
				if cs.State == "OK" {
					rtt, loss = 80, 0
				}
				put(sp+"rtt", rtt)
				put(sp+"loss", loss)
				put(sp+"mbps", kbps/1000)
			}
		}
		// scene_health は、OBS のシーンにカメラが映るときだけ、映るカメラのうちいちばん悪い状態になる（映るカメラが分からないときはすべてのカメラ）。
		shows := s.OBS.Connected && (s.OBS.SceneClass == "monitored" || len(s.OBS.SceneCameras) > 0)
		switch standby {
		case "none":
			shows = monitored != ""
		case "auto":
			shows = false
		}
		health := ""
		if shows {
			shown := s.OBS.SceneCameras
			if len(shown) == 0 || standby == "none" {
				shown = shown[:0:0]
				for _, c := range s.Cameras {
					shown = append(shown, c.ID)
				}
			}
			// core と同じ規則（scenemap.Health）で、テストの状態に置き換えたカメラの状態から計算する。
			// Studio Mode の studio_mode_hide の設定は Snapshot にないので、Studio Mode の hide は standby と同じに扱う（既定）。
			states := map[string]scenemap.CameraState{}
			motions := map[string]scenemap.Motion{}
			unusable := map[string]bool{}
			order := make([]string, 0, len(s.Cameras))
			for _, c := range s.Cameras {
				// LOW は注意の段階で切り替えないので、core と同じく switcher の計算では OK として渡す（spec v0.71）。
				states[c.ID] = scenemap.CameraState(effective[c.ID])
				if states[c.ID] == scenemap.StateLow {
					states[c.ID] = scenemap.StateOK
				}
				motions[c.ID] = scenemap.MotionStandby
				if c.OnBad == string(scenemap.MotionHide) && !s.OBS.StudioMode {
					motions[c.ID] = scenemap.MotionHide
				}
				unusable[c.ID] = c.Unusable
				order = append(order, c.ID)
			}
			if h, _, has := scenemap.Health(shown, states, motions, false, unusable, order); has {
				health = string(h)
				// switcher の結果が OK でも、映る（隠れていない）カメラに LOW があれば LOW にする。
				if h == scenemap.StateOK {
					for _, id := range shown {
						if effective[id] == string(scenemap.StateLow) {
							health = string(scenemap.StateLow)
							break
						}
					}
				}
			}
		}
		if health != "" {
			put("obs.scene_health", health)
		} else {
			put("obs.scene_health", nil)
		}
	}
	switch standby {
	case "none":
		put("standby.owner", "none")
		put("standby.return", nil)
		put("standby.for", nil)
		putText(put, "obs.scene", monitored)
		if monitored != "" {
			put("obs.scene_class", "monitored")
		} else {
			put("obs.scene_class", nil)
		}
	case "auto":
		put("standby.owner", "auto")
		putText(put, "standby.return", monitored)
		put("standby.for", float64(12))
		putText(put, "obs.scene", standbyScene)
		put("obs.scene_class", "standby")
	}
	switch stream {
	case "streaming":
		put("obs.streaming", true)
		put("stream.elapsed", float64(5025))
		put("stream.kbps", float64(6000))
		put("stream.dropped", float64(0))
		put("stream.congestion", float64(0))
	case "offline":
		put("obs.streaming", false)
		for _, n := range []string{"stream.elapsed", "stream.kbps", "stream.dropped", "stream.congestion"} {
			put(n, nil)
		}
	}
	return v, nil
}

// putText は空の文字を未定義として入れる。
func putText(put func(string, any), n, text string) {
	if text == "" {
		put(n, nil)
		return
	}
	put(n, text)
}

// scenesFor は監視対象のシーンの最初のものと待機シーンの名前を返す（ないときは空）。
func scenesFor(s core.Snapshot) (monitored, standby string) {
	keys := make([]string, 0, len(s.SceneDetails))
	for k := range s.SceneDetails {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := s.SceneDetails[keys[i]], s.SceneDetails[keys[j]]
		if a.Name == b.Name {
			return keys[i] < keys[j]
		}
		return a.Name < b.Name
	})
	for _, k := range keys {
		sc := s.SceneDetails[k]
		if monitored == "" && (sc.Kind == "camera" || sc.Kind == "monitored") {
			monitored = sc.Name
		}
		if standby == "" && sc.Kind == "standby" {
			standby = sc.Name
		}
	}
	if monitored == "" && s.OBS.SceneClass == "monitored" {
		monitored = s.OBS.Scene // 地図がなければ、今のシーン名だけを使う。カメラは推測しない。
	}
	return monitored, standby
}

// RenderSimulation assembles the source. versions (nil for none) adds ?v=<version>
// to every asset path it knows.
func RenderSimulation(src Source, s core.Snapshot, now time.Time, stats map[string]template.Value, sim Simulation, versions AssetVersions) (string, error) {
	if src.Broken != nil {
		return "", nil
	}
	p, err := CompileHTML(src.Body, Definitions(s))
	if err != nil {
		return "", err
	}
	v, err := sim.Apply(s, now, stats)
	if err != nil {
		return "", err
	}
	return versionedHTML(p.Render(v), versions)
}

// Prune は、スナップショット（今の設定）にないカメラの id を捨てた写しを返す。ログの前に使う。
func (sim Simulation) Prune(s core.Snapshot) Simulation {
	if len(sim.Cameras) == 0 {
		return sim
	}
	known := make(map[string]bool, len(s.Cameras))
	for _, c := range s.Cameras {
		known[c.ID] = true
	}
	kept := make(map[string]CameraSim, len(sim.Cameras))
	for id, c := range sim.Cameras {
		// 形の誤りは、id が今の設定にあるかにかかわらず残す（Apply が断る）。
		if known[id] || !c.valid() {
			kept[id] = c
		}
	}
	sim.Cameras = kept
	return sim
}
