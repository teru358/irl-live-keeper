package core

import (
	"context"
)

// お知らせの Core への接続（SI-10。生成・保存・既読の入口）。

// seenReq は SeenNotices の要求。reply は容量1。
type seenReq struct {
	upto  uint64
	reply chan error
}

// initNotices は New の最初の publish より前に、記録を読んで状態を作る（表 §1）。
// 保存の入れ物に未保存の全量があればファイルより優先する。NoticesPath が空ならメモリだけ。
// New は worker を開始せず、世代も登録しない（Run が始めてから）。
func (c *Core) initNotices(d Deps) {
	c.notices = &noticeState{}
	c.noticeTiming = noticesTiming{interval: d.NoticesInterval, retry: d.NoticesRetry, finalLimit: d.NoticesFinalLimit, timer: d.noticesTimer}
	if d.NoticesPath == "" {
		return
	}
	c.noticesPath = d.NoticesPath
	store := d.NoticesStore
	if store == nil {
		fs := osNoticesFS()
		if d.noticesFS != nil {
			fs = *d.noticesFS
		}
		store = newNoticesStore(fs)
	}
	c.noticesStore = store
	c.notices, c.noticeDirty, c.noticeLoad = store.load(d.NoticesPath, c.log)
}

// startNotices は Run の始めに世代を登録し、最新の全量を同期的に渡してから、書き込みの管理を始める。
// New だけで失敗した世代は、ここに来ないので何も登録しない。
func (c *Core) startNotices() {
	if c.noticesStore == nil {
		return
	}
	f, rev := c.notices.file(), c.notices.rev
	dirty := c.noticeDirty || rev > 0
	g := c.noticesStore.register(f, rev, dirty)
	c.noticePers = newNoticesPersister(c.noticesStore, c.noticesPath, g, c.log, c.noticeTiming)
	c.noticeSent = rev
	go c.noticePers.run()
	if dirty {
		c.noticePers.submit(f, rev)
	}
}

// noticesPublished は publish のあとに、保存する中身が変わっていれば、最新の全量を persister へ渡す。
// 可視性だけの変化では revision が進まないので、保存しない。
func (c *Core) noticesPublished() {
	if c.noticePers == nil || c.notices.rev == c.noticeSent {
		return
	}
	c.noticeSent = c.notices.rev
	c.noticePers.submit(c.notices.file(), c.notices.rev)
}

// flushNotices は loop が終わったあとの最後の保存。最後に公開した revision だけを、合計の上限まで書く。
// 再 publish も最後の照合もしない。
func (c *Core) flushNotices() {
	if c.noticePers == nil {
		return
	}
	c.noticePers.final(c.notices.file(), c.notices.rev)
}

// SeenNotices は既読の番号を進める。seen = max(seen, min(upto, latest)) にして公開してから戻る。
// ファイルの保存は待たない。停止が始まっていれば、新しい要求は ErrStopped。受理したあとに ctx が終わると
// 既読は適用済みのことがあるが、同じ要求の再送は安全。
func (c *Core) SeenNotices(ctx context.Context, upto uint64) error {
	req := seenReq{upto: upto, reply: make(chan error, 1)}
	select {
	case c.seenCh <- req:
	case <-c.stopped:
		return ErrStopped
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-req.reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Core) onSeen(req seenReq) {
	if c.stop.started {
		req.reply <- ErrStopped
		return
	}
	c.notices.markSeen(req.upto)
	c.publish()
	req.reply <- nil
}
