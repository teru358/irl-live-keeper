package ingest

import (
	"errors"
	"math"
	"testing"
	"time"
)

var defaultTh = Thresholds{
	FailKbps:    800,
	RecoverKbps: 1500,
	LowSec:      5 * time.Second,
	RecoverSec:  10 * time.Second,
	DownSec:     2 * time.Second,
	AverageSec:  3 * time.Second,
}

const sec = time.Second

func zero(iv time.Duration) Sample { return Sample{Interval: iv, Online: false} }
func kbps(k float64, iv time.Duration) Sample {
	return Sample{Interval: iv, Online: true, Protocol: "rtmp", Kbps: k}
}

// newJudgeAt は状態と DOWN の理由を決め、窓に prior kbps の 1 秒の Sample を n 個入れた Judge を返す
// （「2000 が続いていた」などの始めの状態を作る。累積は 0）。
func newJudgeAt(th Thresholds, state LinkState, reason string, prior float64, n int) *Judge {
	j := NewJudge(th)
	j.state, j.reason = state, reason
	for range n {
		j.win = append(j.win, avgSample{prior, sec})
	}
	return j
}

// step は Sample の列の1要素。want はその Sample の後の状態、avg は平均（NaN なら見ない）。
type step struct {
	s      Sample
	want   LinkState
	avg    float64
	reason string // DOWN のときの理由
}

func st(s Sample, want LinkState, avg float64) step { return step{s: s, want: want, avg: avg} }
func stDown(s Sample, avg float64, reason string) step {
	return step{s: s, want: LinkDown, avg: avg, reason: reason}
}

func runJ(t *testing.T, j *Judge, steps []step) {
	t.Helper()
	for i, x := range steps {
		got := j.Update(x.s)
		if got != x.want || j.State() != x.want {
			t.Fatalf("t=%d: got %v, want %v", i+1, got, x.want)
		}
		if !math.IsNaN(x.avg) && math.Abs(j.AvgKbps()-x.avg) > 1 {
			t.Fatalf("t=%d: avg %.1f, want %.1f", i+1, j.AvgKbps(), x.avg)
		}
		if x.want == LinkDown && j.DownReason() != x.reason {
			t.Fatalf("t=%d: reason %q, want %q", i+1, j.DownReason(), x.reason)
		}
		if x.want != LinkDown && j.DownReason() != "" {
			t.Fatalf("t=%d: reason %q while not DOWN", i+1, j.DownReason())
		}
	}
}

// rep は同じ Sample を n 回、状態の期待だけで並べる（平均は見ない）。
func rep(n int, s Sample, want LinkState, reason string) []step {
	var out []step
	for range n {
		out = append(out, step{s: s, want: want, avg: math.NaN(), reason: reason})
	}
	return out
}

func TestJudgeInitialDown(t *testing.T) {
	j := NewJudge(defaultTh)
	if j.State() != LinkDown || j.DownReason() != "down" {
		t.Fatalf("got %v %q", j.State(), j.DownReason())
	}
}

func TestLinkStateString(t *testing.T) {
	for s, w := range map[LinkState]string{LinkOK: "OK", LinkLow: "LOW", LinkDown: "DOWN"} {
		if s.String() != w {
			t.Errorf("%d: got %q, want %q", int(s), s.String(), w)
		}
	}
}

// A1: 2000 が続いていた OK から 600 に落ちる。平均 1533、1067、600。t=3 で LOW、t=7 で DOWN（理由 low）。
func TestJudgeA1(t *testing.T) {
	j := newJudgeAt(defaultTh, LinkOK, "", 2000, 3)
	steps := []step{
		st(kbps(600, sec), LinkOK, 1533), st(kbps(600, sec), LinkOK, 1067), st(kbps(600, sec), LinkLow, 600),
	}
	steps = append(steps, rep(3, kbps(600, sec), LinkLow, "")...) // t=4..6
	steps = append(steps, stDown(kbps(600, sec), 600, "low"))     // t=7
	runJ(t, j, steps)
}

// A2: t=1 と 2 が 0。平均 1333、667。t=2 で DOWN（理由 down。LOW を経ない）。
func TestJudgeA2(t *testing.T) {
	j := newJudgeAt(defaultTh, LinkOK, "", 2000, 3)
	runJ(t, j, []step{st(zero(sec), LinkOK, 1333), stDown(zero(sec), 667, "down")})
}

// A3: t=1 だけ 0。平均 1333、1333、1333、2000。OK のまま（瞬断）。
func TestJudgeA3(t *testing.T) {
	j := newJudgeAt(defaultTh, LinkOK, "", 2000, 3)
	runJ(t, j, []step{
		st(zero(sec), LinkOK, 1333), st(kbps(2000, sec), LinkOK, 1333),
		st(kbps(2000, sec), LinkOK, 1333), st(kbps(2000, sec), LinkOK, 2000),
	})
}

// A4: t=1〜3 が 600、t=4 以降 2000。t=3 で LOW、t=4 の平均 1067 で OK（回復の秒数は待たない）。DOWN にならない。
func TestJudgeA4(t *testing.T) {
	j := newJudgeAt(defaultTh, LinkOK, "", 2000, 3)
	steps := []step{
		st(kbps(600, sec), LinkOK, 1533), st(kbps(600, sec), LinkOK, 1067), st(kbps(600, sec), LinkLow, 600),
		st(kbps(2000, sec), LinkOK, 1067),
	}
	steps = append(steps, rep(20, kbps(2000, sec), LinkOK, "")...)
	runJ(t, j, steps)
}

// A5: 起動直後（窓は空）の DOWN。平均は持っている分だけで 2000。t=1 から good、t=10 で OK。
func TestJudgeA5(t *testing.T) {
	j := NewJudge(defaultTh)
	var steps []step
	for range 9 {
		steps = append(steps, stDown(kbps(2000, sec), 2000, "down"))
	}
	steps = append(steps, st(kbps(2000, sec), LinkOK, 2000))
	runJ(t, j, steps)
}

// A6: 0 が続いていた DOWN から 2000。平均 667、1333、2000。t=3 から good、t=12 で OK。t=1〜11 は DOWN のまま。
func TestJudgeA6(t *testing.T) {
	j := newJudgeAt(defaultTh, LinkDown, "down", 0, 3)
	steps := []step{
		stDown(kbps(2000, sec), 667, "down"), stDown(kbps(2000, sec), 1333, "down"), stDown(kbps(2000, sec), 2000, "down"),
	}
	for range 8 { // t=4..11
		steps = append(steps, stDown(kbps(2000, sec), 2000, "down"))
	}
	steps = append(steps, st(kbps(2000, sec), LinkOK, 2000)) // t=12
	runJ(t, j, steps)
}

// A7: 理由 low の DOWN（600 が続いていた）に 1000。回復のしきい値に届かず DOWN のまま。
func TestJudgeA7(t *testing.T) {
	j := newJudgeAt(defaultTh, LinkDown, "low", 600, 10)
	runJ(t, j, rep(30, kbps(1000, sec), LinkDown, "low"))
}

// A8: LOW（600 が続き、LOW になって 2 秒）に t=1、2 が 0。t=2 で DOWN（理由 down）。
func TestJudgeA8(t *testing.T) {
	j := newJudgeAt(defaultTh, LinkLow, "", 600, 10)
	j.below = 2 * sec
	runJ(t, j, []step{st(zero(sec), LinkLow, 400), stDown(zero(sec), 200, "down")})
}

// A9: 2 秒ごとの Sample で t=2 以降 600。t=2 の平均は (2000×1+600×2)/3=1067、t=4 は 600 で LOW。
// below は Interval の合計で数え、t=8 で 5 秒を超えて DOWN（理由 low）。
func TestJudgeA9(t *testing.T) {
	j := newJudgeAt(defaultTh, LinkOK, "", 2000, 3)
	iv := 2 * sec
	runJ(t, j, []step{
		st(kbps(600, iv), LinkOK, 1067), st(kbps(600, iv), LinkLow, 600),
		st(kbps(600, iv), LinkLow, 600), stDown(kbps(600, iv), 600, "low"),
	})
}

func TestJudgeDownReasonSticksWhileDown(t *testing.T) {
	// 理由 low の DOWN の間に受信が 0 になっても low のまま。
	j := newJudgeAt(defaultTh, LinkDown, "low", 600, 10)
	runJ(t, j, rep(3, zero(sec), LinkDown, "low"))
}

func TestJudgeDownNoLowOnReceive(t *testing.T) {
	// DOWN で 0 でない受信が来ても LOW にならない（回復まで DOWN）。
	j := NewJudge(defaultTh)
	if got := j.Update(kbps(100, sec)); got != LinkDown {
		t.Fatalf("got %v", got)
	}
}

func TestJudgeFlappingNeverDown(t *testing.T) {
	// 平均が fail_kbps のあたりを行き来すると OK と LOW を行き来し、low_sec の数えが戻って DOWN にならない。
	j := newJudgeAt(defaultTh, LinkOK, "", 2000, 3)
	seq := []float64{100, 100, 100, 1500, 1500, 1500, 100, 100, 100, 1500, 1500, 1500, 100, 100, 100}
	sawLow := false
	for i, k := range seq {
		got := j.Update(kbps(k, sec))
		if got == LinkDown {
			t.Fatalf("i=%d: DOWN", i)
		}
		sawLow = sawLow || got == LinkLow
	}
	if !sawLow {
		t.Fatal("LOW を経ていない")
	}
}

func TestJudgeBoundaries(t *testing.T) {
	// 平均がちょうど fail_kbps なら below ではない（OK のまま）。
	j := newJudgeAt(defaultTh, LinkOK, "", 800, 3)
	runJ(t, j, rep(5, kbps(800, sec), LinkOK, ""))
	j = newJudgeAt(defaultTh, LinkOK, "", 799.9, 3)
	runJ(t, j, []step{st(kbps(799.9, sec), LinkLow, math.NaN())})
	// recover_kbps ちょうどは good。
	j = newJudgeAt(defaultTh, LinkDown, "low", 1500, 3)
	steps := rep(9, kbps(1500, sec), LinkDown, "low")
	runJ(t, j, append(steps, st(kbps(1500, sec), LinkOK, math.NaN())))
}

func TestJudgeZeroCountsErrAndOffline(t *testing.T) {
	// Err と !Online は 0 kbps で、zero に数える（Kbps が高くても）。
	e := Sample{Interval: sec, Online: true, Kbps: 5000, Err: errors.New("api")}
	j := newJudgeAt(defaultTh, LinkOK, "", 2000, 3)
	runJ(t, j, []step{st(e, LinkOK, 1333), stDown(e, 667, "down")})
	o := Sample{Interval: sec, Online: false, Kbps: 5000}
	j = newJudgeAt(defaultTh, LinkOK, "", 2000, 3)
	runJ(t, j, []step{st(o, LinkOK, 1333), stDown(o, 667, "down")})
}

func TestJudgeErrDoesNotBecomeGood(t *testing.T) {
	// Err の Sample は 0 として入るので、回復の数えを切る（回復は Err のあと 10 回の good が要る）。
	g := kbps(2000, sec)
	e := Sample{Interval: sec, Online: true, Kbps: 5000, Err: errors.New("x")}
	j := newJudgeAt(defaultTh, LinkDown, "down", 2000, 3)
	steps := rep(9, g, LinkDown, "down")
	steps = append(steps, stDown(e, math.NaN(), "down"))
	steps = append(steps, rep(3, g, LinkDown, "down")...) // 平均が戻るまでと、その後の数え直し
	steps = append(steps, rep(8, g, LinkDown, "down")...)
	runJ(t, j, steps)
	if got := j.Update(g); got != LinkOK {
		t.Fatalf("got %v, want OK", got)
	}
}

func TestJudgeIntervalZero(t *testing.T) {
	// Interval 0 の Sample は累積に何も足さない。
	j := NewJudge(defaultTh)
	if got := j.Update(Sample{Interval: 0, Online: false}); got != LinkDown {
		t.Fatalf("got %v", got)
	}
	j2 := newJudgeAt(defaultTh, LinkOK, "", 2000, 3)
	if got := j2.Update(Sample{Interval: 0, Online: false}); got != LinkOK {
		t.Fatalf("got %v, want OK", got)
	}
	if j2.zero != 0 || j2.below != 0 || j2.good != 0 {
		t.Fatalf("累積が 0 でない: %v %v %v", j2.zero, j2.below, j2.good)
	}
}

func TestJudgeWindowKeepsTenSeconds(t *testing.T) {
	j := NewJudge(defaultTh)
	for range 40 {
		j.Update(kbps(1000, sec))
	}
	var total time.Duration
	for _, w := range j.win {
		total += w.d
	}
	if total < 10*sec || total > 11*sec {
		t.Fatalf("窓の合計 %v", total)
	}
}

func TestJudgeAverageSecConfigurable(t *testing.T) {
	th := defaultTh
	th.AverageSec = time.Second // 窓 1 秒 = 生の値
	j := newJudgeAt(th, LinkOK, "", 2000, 3)
	runJ(t, j, []step{st(kbps(600, sec), LinkLow, 600)})
	th.AverageSec = 10 * sec
	j = newJudgeAt(th, LinkOK, "", 2000, 10)
	runJ(t, j, []step{st(kbps(600, sec), LinkOK, 1860)})
	th.AverageSec = 0 // 0 は既定の 3 秒
	j = newJudgeAt(th, LinkOK, "", 2000, 3)
	runJ(t, j, []step{st(kbps(600, sec), LinkOK, 1533)})
}

func TestSetThresholdsKeepsStateAndWindowResetsCounters(t *testing.T) {
	for _, state := range []LinkState{LinkOK, LinkLow, LinkDown} {
		j := newJudgeAt(Thresholds{}, state, "low", 1000, 5)
		j.zero, j.below, j.good = sec, sec, sec
		th := Thresholds{FailKbps: 100, RecoverKbps: 200, LowSec: 3 * sec, RecoverSec: 3 * sec, DownSec: 3 * sec, AverageSec: 5 * sec}
		j.SetThresholds(th)
		if j.State() != state || j.zero != 0 || j.below != 0 || j.good != 0 || j.th != th || len(j.win) != 5 {
			t.Fatalf("state %v: %+v", state, j)
		}
		if state == LinkDown && j.DownReason() != "low" {
			t.Fatalf("reason %q", j.DownReason())
		}
	}
}

func TestSetThresholdsCountsAgain(t *testing.T) {
	th := Thresholds{FailKbps: 100, RecoverKbps: 200, LowSec: 3 * sec, RecoverSec: 3 * sec, DownSec: 3 * sec, AverageSec: sec}
	for _, row := range []struct {
		name  string
		state LinkState
		kbps  float64
		want  LinkState
	}{
		{"low-to-down", LinkLow, 50, LinkDown}, {"zero", LinkLow, 0, LinkDown}, {"good", LinkDown, 300, LinkOK},
	} {
		t.Run(row.name, func(t *testing.T) {
			j := NewJudge(th)
			j.state = row.state
			j.reason = "low"
			sample := Sample{Online: true, Kbps: row.kbps, Interval: sec}
			j.Update(sample)
			j.Update(sample)
			j.SetThresholds(th)
			for range 2 {
				if got := j.Update(sample); got != row.state {
					t.Fatalf("early transition: %v", got)
				}
			}
			if got := j.Update(sample); got != row.want {
				t.Fatalf("got %v want %v", got, row.want)
			}
		})
	}
}
