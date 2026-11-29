package switcher

import "slices"

// このファイルは手動の待機（0c T4）の、ON の戻り先と OFF 専用の探索を持つ。通常の auto の履歴探索（decide）とは別。

// offPlanResult は手動の OFF の専用の計画（Handle で作って固定し、承認で最新の状態から計算し直して比べる）。
type offPlanResult struct {
	Purpose Purpose
	Target  string
	Actions []Action
	Plan    ArrivalPlan
	// Immediate は候補が今のシーン（待機）で、切替を送らずその場で auto にすること。
	Immediate bool
}

// offPlan は manual の戻り先 R そのもの（戻る方向で検査）から始め、入れなければ R の逃がし先の列（休止履歴 H を履歴とみなして探索）を調べて、
// 最初に入れる候補を選ぶ。
//   - R が管理外（監視対象でない）なら、そのまま StandbyOffOther（再起動なし。到着で今の H を稼働中のスタックへ移す）。
//   - auto_enabled が false なら、健康・表示待ち・実表示0・逆向きの待ちを見ず R そのものへ（存在だけ要る。到着で R・H を全部消す）。
//   - R へ入れれば再起動つきの復帰（到着で今の H を稼働中のスタックへ移す）。
//   - 入れなければ列の次から。H にない候補は逃がす方向（SetScene だけ。到着で今の H に [R, …飛ばした監視対象] を足して auto）、
//     H にある候補は戻る方向（R と同じ再起動・待ち。到着で今の H のその要素自身と上を捨てる）。到着の知らせの種類も固定する。
//
// 計画の Rest は生成時の H の写しで、承認で最新の状態から計算し直して比べるためだけに持つ（到着では今の H に作用を当てる）。
// reason が空でなければ受け付けない。名前がどこにも引けないときは ReasonOffNoTarget（C-01）。
func (m *Machine) offPlan() (offPlanResult, string) {
	s := &m.st
	origin := s.ReturnScene
	if origin == "" || (!mapIsEmpty(s.Map) && !m.sceneExists(origin)) {
		return offPlanResult{}, ReasonNotManual // 戻り先の削除は整理で全解除済み。存在しない元へ強制しない
	}
	rest := slices.Clone(s.Rest)
	if !m.isMonitored(origin) {
		return offPlanResult{Purpose: PurposeStandbyOffOther, Target: origin, Actions: []Action{SetScene{SceneUUID: origin}},
			Plan: ArrivalPlan{Rest: rest}}, ""
	}
	back := func() (offPlanResult, string) {
		return offPlanResult{Purpose: PurposeStandbyOffMonitored, Target: origin, Actions: m.restoreActions(origin),
			Plan: ArrivalPlan{Rest: rest}}, "" // R そのものへ届けば、今の H を移すだけ（追加・切り詰めなし）
	}
	enter := m.enterFunc()
	er := enter(origin, DirReturn)
	if !s.AutoEnabled || er.Allowed {
		return back()
	}
	note := OffNoteWait // 健康以外（表示待ち・実表示0・逆向きの待ち）。不調と断定しない
	if er.Reason == ReasonBadHealth {
		note = OffNoteBad
	}
	pl := FindEscape(EscapeInput{Current: origin, Stack: rest, Chain: m.resolved(), Enter: enter})
	plan := ArrivalPlan{Plan: pl, Rest: rest, OffNote: note}
	switch pl.Kind {
	case PlanEscape:
		return offPlanResult{Purpose: PurposeStandbyOffMonitored, Target: pl.Target, Actions: []Action{SetScene{SceneUUID: pl.Target}},
			Plan: plan, Immediate: pl.Target == s.Scene}, ""
	case PlanReturn:
		return offPlanResult{Purpose: PurposeStandbyOffMonitored, Target: pl.Target, Actions: m.restoreActions(pl.Target), Plan: plan}, ""
	}
	return offPlanResult{}, ReasonOffNoTarget
}

// sceneExists は地図にシーン uuid があるか。
func (m *Machine) sceneExists(uuid string) bool {
	if m.st.Map == nil {
		return false
	}
	_, ok := m.st.Map.Scenes[uuid]
	return ok
}
