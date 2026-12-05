package ingest

import "time"

// LinkState は受信状態。
type LinkState int

const (
	// LinkOK は十分なビットレートで受信できている状態。
	LinkOK LinkState = iota
	// LinkLow は回線が不安定（平均の速度が低い）な注意の段階。まだ切り替えない。
	LinkLow
	// LinkDown は低い状態が続くか受信が途切れて、切り替えに移った状態。起動直後はこの状態。
	LinkDown
)

func (s LinkState) String() string {
	switch s {
	case LinkOK:
		return "OK"
	case LinkLow:
		return "LOW"
	case LinkDown:
		return "DOWN"
	}
	return "UNKNOWN"
}

// DefaultAverageSec は平均の窓の既定の秒数、MaxAverageSec は上限。
const (
	DefaultAverageSec = 3
	MaxAverageSec     = 10
)

// DOWN の理由。ログの理由（low / down）にそのまま使う。
const (
	DownReasonLow  = "low"  // 低い状態が low_sec 続いた
	DownReasonDown = "down" // 受信が途切れた（起動直後を含む）
)

// Thresholds は Judge の閾値。
type Thresholds struct {
	FailKbps    float64       // 平均がこれ未満は below（LOW にする）
	RecoverKbps float64       // 平均がこれ以上は good
	LowSec      time.Duration // LOW で below がこの時間続くと DOWN
	RecoverSec  time.Duration // DOWN で good がこの時間続くと OK に復帰
	DownSec     time.Duration // zero（生の値）がこの時間続くと DOWN
	AverageSec  time.Duration // 平均の窓の長さ（0 以下は既定の 3 秒）
}

type avgSample struct {
	kbps float64
	d    time.Duration
}

// Judge は Sample の列から受信状態を判定する。時計は読まず、Sample の
// Interval だけを使う純粋な処理である。
//
// LOW は注意の段階で切り替えない。DOWN が切り替えに移った状態で、
// 低い状態が続いた（理由 low）か、途切れた（理由 down）かを覚える。
// LOW と回復は直近 AverageSec 秒の時間の重みの平均で、zero は生の値で判定する。
type Judge struct {
	th     Thresholds
	state  LinkState
	reason string        // DOWN の理由。DOWN でない間は空
	win    []avgSample   // 古い順。合計で最大 MaxAverageSec 秒分
	avg    float64       // 直近の Update の平均
	zero   time.Duration // zero の Sample が連続している間の Interval の合計
	below  time.Duration // 平均が below の間の同上
	good   time.Duration // 平均が good の間の同上
}

// NewJudge は初期状態 DOWN（理由 down）の Judge を返す。
func NewJudge(th Thresholds) *Judge {
	return &Judge{th: th, state: LinkDown, reason: DownReasonDown}
}

// State は現在の受信状態を返す。
func (j *Judge) State() LinkState { return j.state }

// DownReason は DOWN の理由（"low" / "down"）を返す。DOWN でないときは空。
// 起動直後の DOWN は "down"。
func (j *Judge) DownReason() string {
	if j.state != LinkDown {
		return ""
	}
	return j.reason
}

// AvgKbps は直近の Update で使った平均の速度（kbps）を返す。
func (j *Judge) AvgKbps() float64 { return j.avg }

func (j *Judge) avgWindow() time.Duration {
	if j.th.AverageSec <= 0 {
		return DefaultAverageSec * time.Second
	}
	return j.th.AverageSec
}

// push は Sample を窓に入れ、10 秒を超える古い分を捨て、平均を求める。
func (j *Judge) push(kbps float64, iv time.Duration) {
	j.win = append(j.win, avgSample{kbps, iv})
	limit := MaxAverageSec * time.Second
	var total time.Duration
	for _, w := range j.win {
		total += w.d
	}
	for len(j.win) > 1 && total-j.win[0].d >= limit {
		total -= j.win[0].d
		j.win = j.win[1:]
	}
	// 新しい方から average_sec 秒分を時間の重みで足す。古い Sample は窓の中の分だけ。
	remain := j.avgWindow()
	var sum float64
	var weight time.Duration
	for i := len(j.win) - 1; i >= 0 && remain > 0; i-- {
		d := j.win[i].d
		if d > remain {
			d = remain
		}
		sum += j.win[i].kbps * float64(d)
		weight += d
		remain -= d
	}
	if weight == 0 {
		j.avg = kbps
		return
	}
	j.avg = sum / float64(weight)
}

// Update は Sample を取り込み、更新後の受信状態を返す。
func (j *Judge) Update(s Sample) LinkState {
	isZero := !s.Online || s.Err != nil || s.Kbps == 0
	k := s.Kbps
	if !s.Online || s.Err != nil {
		k = 0
	}
	j.push(k, s.Interval)
	isBelow := j.avg < j.th.FailKbps
	isGood := j.avg >= j.th.RecoverKbps

	j.zero = accumulate(j.zero, isZero, s.Interval)
	j.below = accumulate(j.below, isBelow, s.Interval)
	j.good = accumulate(j.good, isGood, s.Interval)

	// 上から評価し、最初に当てはまったものだけを適用する。
	switch {
	case j.state == LinkDown && j.good >= j.th.RecoverSec:
		j.state, j.reason = LinkOK, ""
	case (j.state == LinkOK || j.state == LinkLow) && j.zero >= j.th.DownSec:
		j.state, j.reason = LinkDown, DownReasonDown
	case j.state == LinkLow && j.below >= j.th.LowSec:
		j.state, j.reason = LinkDown, DownReasonLow
	case j.state == LinkOK && isBelow:
		j.state = LinkLow
	case j.state == LinkLow && !isBelow:
		j.state = LinkOK
	}
	return j.state
}

// accumulate は条件を満たす間だけ Interval を足し、満たさなければ 0 に戻す。
func accumulate(acc time.Duration, met bool, d time.Duration) time.Duration {
	if !met {
		return 0
	}
	return acc + d
}

// SetThresholds は状態と平均の窓を保って閾値を替え、連続時間（zero・below・good）を捨てる。
func (j *Judge) SetThresholds(th Thresholds) {
	j.th = th
	j.zero, j.below, j.good = 0, 0, 0
}
