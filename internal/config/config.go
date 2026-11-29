// Package config は、config.yaml の読み込み、検証、初回生成を行う。
package config

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/teru358/irl-live-keeper/internal/i18n"
	"io"
	"math/big"
	"net"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Config は config.yaml 全体。
type Config struct {
	Language      string        `yaml:"language"`
	Admin         Admin         `yaml:"admin"`
	MediaMTX      MediaMTX      `yaml:"mediamtx"`
	Stream        Stream        `yaml:"stream"`
	Cameras       []Camera      `yaml:"cameras"`
	OBS           OBS           `yaml:"obs"`
	OnStreamStart OnStreamStart `yaml:"on_stream_start"`
	Switch        Switch        `yaml:"switch"`
	Log           Log           `yaml:"log"`
	GUI           GUI           `yaml:"gui"`
}

// Admin は管理 API の設定。
type Admin struct {
	// Port は管理 API と管理ページのポート。
	Port int `yaml:"port"`
	// LAN が false なら 127.0.0.1 だけで待ち受け、true なら すべてのインターフェースで待ち受ける。
	LAN      bool   `yaml:"lan"`
	Password string `yaml:"password"`
}

// GUI は小さな窓の設定。
type GUI struct {
	// CloseAction は窓の「×」の動き。minimize / confirm / quit。
	CloseAction string `yaml:"close_action"`
}

// close_action に書ける値。
const (
	CloseMinimize = "minimize"
	CloseConfirm  = "confirm"
	CloseQuit     = "quit"
)

// MediaMTX は MediaMTX の設定。
type MediaMTX struct {
	Binary   string `yaml:"binary"`
	RTMPPort int    `yaml:"rtmp_port"`
	SRTPort  int    `yaml:"srt_port"`
	RTSPPort int    `yaml:"rtsp_port"`
	APIPort  int    `yaml:"api_port"`
	// RTMPEnabled / SRTEnabled は受付（RTMP・SRT）を使うか。既定は両方 true。
	RTMPEnabled bool `yaml:"rtmp_enabled"`
	SRTEnabled  bool `yaml:"srt_enabled"`
}

// Camera は監視するカメラ1台。
type Camera struct {
	ID          string `yaml:"id"`
	PublishPass string `yaml:"publish_pass"`
	Name        string `yaml:"name"`
	OnBad       string `yaml:"on_bad"`
	// Switch は共通の switch の閾値を上書きする値。省略可。書いた項目だけ上書きする。
	Switch *SwitchOverride `yaml:"switch"`
}

// SwitchOverride はカメラごとの閾値の上書き。nil の項目は共通の値を使う。
type SwitchOverride struct {
	FailKbps    *int `yaml:"fail_kbps"`
	LowSec      *int `yaml:"low_sec"`
	RecoverKbps *int `yaml:"recover_kbps"`
	RecoverSec  *int `yaml:"recover_sec"`
	DownSec     *int `yaml:"down_sec"`
}

// CameraSwitch は i 番目のカメラの閾値（共通の値に上書きを重ねたもの）を返す。
func (c *Config) CameraSwitch(i int) Switch {
	sw := c.Switch
	o := c.Cameras[i].Switch
	if o == nil {
		return sw
	}
	if o.FailKbps != nil {
		sw.FailKbps = *o.FailKbps
	}
	if o.LowSec != nil {
		sw.LowSec = *o.LowSec
	}
	if o.RecoverKbps != nil {
		sw.RecoverKbps = *o.RecoverKbps
	}
	if o.RecoverSec != nil {
		sw.RecoverSec = *o.RecoverSec
	}
	if o.DownSec != nil {
		sw.DownSec = *o.DownSec
	}
	return sw
}

// CameraPath はカメラの MediaMTX の path。app が空なら id、そうでなければ `<app>/<id>`。
func (c *Config) CameraPath(id string) string {
	if c.Stream.App == "" {
		return id
	}
	return c.Stream.App + "/" + id
}

// Stream は配信（path と資格情報）の設定。
type Stream struct {
	// App は MediaMTX の path の1段目（アプリ名）。path は `<app>/<カメラの id>` になる。既定は live。
	// 空は「1段の path（<カメラの id> だけ）」。
	App      string `yaml:"app"`
	ReadUser string `yaml:"read_user"`
	ReadPass string `yaml:"read_pass"`
	// ObsReadHost は OBS 用 URL の host。空なら 127.0.0.1。LAN の中継 PC に置くときは中継 PC の LAN のアドレス。
	ObsReadHost string `yaml:"obs_read_host"`
	// PublishRTMPPort / PublishSRTPort は送信用 URL に出すポート。0 なら受信のポート（mediamtx.*）と同じ。
	PublishRTMPPort int `yaml:"publish_rtmp_port"`
	PublishSRTPort  int `yaml:"publish_srt_port"`
	// PublishHost は送信用 URL の host。空なら起動時に LAN の IPv4 を自動で調べる。
	PublishHost string `yaml:"publish_host"`
}

// OBS は OBS への接続設定。
type OBS struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Password string `yaml:"password"`
	// StandbyScene は回線が悪い間に出す待機シーン名（1つ）。
	StandbyScene string `yaml:"standby_scene"`
	// SceneFallbacks はシーンごとの逃がし先。書かないシーンは StandbyScene（共通の逃がし先）へ逃がす。
	SceneFallbacks []SceneFallback `yaml:"scene_fallbacks"`
	// StudioModeHide は、Studio Mode がオンの間の、on_bad: hide のカメラの動き。standby / ignore / hide。
	StudioModeHide string `yaml:"studio_mode_hide"`
}

// obs.studio_mode_hide に書ける値。
const (
	StudioHideStandby = "standby"
	StudioHideIgnore  = "ignore"
	StudioHideHide    = "hide"
)

// OnStreamStart は配信開始時の切替（安全機能）の設定。
type OnStreamStart struct {
	Enabled bool   `yaml:"enabled"`
	Scene   string `yaml:"scene"`
}

// Switch はシーン切り替えのしきい値。秒は整数の秒、ビットレートは kbps。
type Switch struct {
	AutoEnabled bool `yaml:"auto_enabled"`
	FailKbps    int  `yaml:"fail_kbps"`
	LowSec      int  `yaml:"low_sec"`
	RecoverKbps int  `yaml:"recover_kbps"`
	RecoverSec  int  `yaml:"recover_sec"`
	DownSec     int  `yaml:"down_sec"`
}

// Log はログの出力設定。
type Log struct {
	Dir      string `yaml:"dir"`
	KeepDays int    `yaml:"keep_days"`
}

// defaults は未指定の項目に使う既定値。パスワード類は既定値を持たない（空のまま検証で落ちる）。
func defaults() *Config {
	return &Config{
		Language: "auto",
		Admin:    Admin{Port: 8787},
		MediaMTX: MediaMTX{
			RTMPPort: 1935, SRTPort: 8890, RTSPPort: 8554, APIPort: 9997, RTMPEnabled: true, SRTEnabled: true,
		},
		Stream: Stream{App: "live", ReadUser: "obs"},
		OBS: OBS{
			Host: "127.0.0.1", Port: 4455, StandbyScene: "", StudioModeHide: StudioHideStandby,
		},
		Switch: Switch{AutoEnabled: true, FailKbps: 800, LowSec: 5, RecoverKbps: 1500, RecoverSec: 10, DownSec: 2},
		Log:    Log{Dir: "logs", KeepDays: 14},
		GUI:    GUI{CloseAction: CloseConfirm},
	}
}

// Load は path の config.yaml を読み、未指定の項目に既定値を入れ、未知のキーを拒否し、検証する。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("設定ファイルを読めません: %w", err)
	}
	return parse(data)
}

// Parse はメモリ上の設定を Load と同じ規則で検証する。
func Parse(data []byte) (*Config, error) { return parse(data) }

func parse(data []byte) (*Config, error) {
	cfg := defaults()
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		if strings.Contains(err.Error(), "field listen not found in type config.Admin") {
			return nil, fmt.Errorf("設定ファイルの形式が不正です: admin.listen は使えなくなりました。admin.port（ポート番号）と admin.lan（LAN に公開するなら true）に書き直してください: %w", err)
		}
		if strings.Contains(err.Error(), "field name not found in type config.Stream") {
			return nil, fmt.Errorf("設定ファイルの形式が不正です: stream.name は使えなくなりました。cameras の id に書き直してください: %w", err)
		}
		if strings.Contains(err.Error(), "field media_source not found in type config.OBS") {
			return nil, fmt.Errorf("設定ファイルの形式が不正です: obs.media_source は使えなくなりました。カメラのメディアソースは OBS から調べます。OBS に、メディアソースを cameras の id ごとに作り、URL を rtsp://…/<id> にしてください（この項目は消して書き直してください）: %w", err)
		}
		if strings.Contains(err.Error(), "field monitored_scenes not found in type config.OBS") {
			return nil, fmt.Errorf("設定ファイルの形式が不正です: obs.monitored_scenes は使えなくなりました。監視対象のシーンは OBS の中身（カメラのメディアソースを映すシーン）から決めます。この項目は消して書き直してください: %w", err)
		}
		return nil, fmt.Errorf("設定ファイルの形式が不正です: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg.SortCameras()
	return cfg, nil
}

const secretChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
const secretLen = 24

func randomSecret() (string, error) {
	max := big.NewInt(int64(len(secretChars)))
	b := make([]byte, secretLen)
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = secretChars[n.Int64()]
	}
	return string(b), nil
}

// GeneratePassword は、パスワードの作り直し（S2-30）の値を、初回の生成と同じ規則（コア4章: 英数字24文字）で作る。
func GeneratePassword() (string, error) { return randomSecret() }

// defaultTemplate は初回生成するファイルの雛形。"*" は生成時にランダムな値へ置き換える。
const defaultTemplate = `language: auto             # 画面の言語。auto（OS の言語）/ ja / en

admin:
  port: 8787                 # 管理 API と管理ページのポート
  lan: false                 # false なら 127.0.0.1 だけで待ち受ける。true ならすべてのインターフェース（IPv4 と IPv6）。別 PC から操作するときと、OBS と別の PC（中継 PC）に置くときだけ true にする（通信は平文。ルーターで転送しない）
  password: ""               # Basic 認証のパスワード（ユーザー名は admin）

mediamtx:
  binary: ""                 # 空なら実行ファイルと同じディレクトリの mediamtx(.exe)
  rtmp_port: 1935
  srt_port: 8890
  rtsp_port: 8554            # OBS からの読み出し用（spike の結果で見直す）
  api_port: 9997             # 127.0.0.1 にだけ公開する
  rtmp_enabled: true         # RTMP の受付。使わないなら false にできる（RTMP と SRT のどちらかは true にする）
  srt_enabled: true          # SRT の受付。使わないなら false にできる。RTSP は OBS の読み出しに使うので止めない

cameras:                     # 1〜8台。番号の順に表示する
  - id: cam1                 # cam1〜cam8。重複不可。画面が空いている最小番号を付ける。作ったあとは変更不可
    publish_pass: "*"
    name: __CAM1_NAME__        # 表示名（日本語可）。1〜32 文字。初回は本体の言語で、日本語なら カメラ1、英語なら Camera1
    on_bad: standby          # 回線が悪いとき: standby（待機シーンへ送る）/ hide（このカメラのソースを OBS で隠す）
    # switch:                # 省略可。書いた項目だけ共通の switch を上書きする（fail_kbps、low_sec、recover_kbps、recover_sec、down_sec）
    #   fail_kbps: 400

stream:
  app: live                  # MediaMTX の path の1段目（アプリ名）。path は live/<カメラの id> になる。Larix や IRL Pro のように URL を「アプリ名」と「ストリームキー」に分けて入れるアプリ向け。空（""）にすると1段の path（<カメラの id> だけ）。使える文字は半角の英数字と _ - だけ
  read_user: obs             # OBS が読み出すときの資格情報（OBS 用 URL に埋め込む）
  read_pass: "*"
  obs_read_host: ""          # OBS 用 URL の host。空なら 127.0.0.1（本ツールを配信 PC に置く場合）。LAN の中継 PC に置くときは、中継 PC の LAN のアドレスを書く
  publish_rtmp_port: 0       # 送信用 URL に出す RTMP のポート。0 なら mediamtx.rtmp_port と同じ。ルーターのポート転送で外側のポートを変えたときに書く
  publish_srt_port: 0        # 送信用 URL に出す SRT のポート。0 なら mediamtx.srt_port と同じ
  publish_host: ""           # 送信用 URL の host。空なら起動時に LAN の IPv4 を自動で調べる（自動）。ポート転送やトンネル、VPN のアドレスが決まっていれば、そのホスト名か IP を書く（手動）

obs:
  host: 127.0.0.1
  port: 4455
  password: ""               # 空なら認証なしで接続する（OBS 側で認証を無効にしている場合）
  standby_scene: ""          # 待機シーン（1つ）。回線が悪い間に出す OBS のシーン名。空なら選んでいない（管理ページのシーン切替で OBS のシーンから選ぶ。空の間は、待機シーンへの自動の切替と手動の待機は動かない）。カメラのメディアソースは OBS から自動で調べる（cameras の id ごとに、URL が rtsp://…/<id> のメディアソースを作る）
  scene_fallbacks: []        # シーンごとの待機先（書かないシーンは standby_scene へ逃がす）。元のシーンが悪いとき fallback のシーンへ逃がす。fallback に別の行の scene を書けば 3 段以上つなげられる。同じ scene は 1 回だけ、輪にしない、scene に待機シーンは書けない。名前は OBS の実名のまま（前後の空白も含む）
  #  - scene: シーン1
  #    fallback: シーン2
  studio_mode_hide: standby   # Studio Mode がオンの間の、on_bad: hide のカメラの動き。standby（既定）: 隠す代わりに待機シーンへ送る / ignore: 何もしない（乱れた映像が出ることがある） / hide: 隠す（OBS の「シーンを複製」を切っているときだけ配信に効く）

on_stream_start:             # 配信開始時の切替（安全機能）
  enabled: false             # true にすると、配信が始まったときに scene へ切り替える
  scene: ""

switch:
  auto_enabled: true         # 自動切替。あえて乱れた映像を出したいときに false にする
  fail_kbps: 800             # これ未満が low_sec 続いたら LOW
  low_sec: 5
  recover_kbps: 1500         # これ以上が recover_sec 続いたら OK
  recover_sec: 10
  down_sec: 2                # 受信0または未接続がこれだけ続いたら DOWN

log:
  dir: logs
  keep_days: 14

gui:
  close_action: confirm      # 窓の「×」の動き（Windows の小さな窓だけ。第2段階）。minimize / confirm / quit。Linux と macOS では読むが使わない
`

// Generate は既定値の config.yaml を path に書き出して読み込み直す。
// パスワード類はランダムに作る。既にファイルがあるときは上書きせずエラーにする。
// 最初のカメラの名前は、作るときの本体の言語（language: auto と同じく OS の言語）に合わせる。
func Generate(path string) (*Config, error) {
	return GenerateFor(path, i18n.Resolve("auto", i18n.OSLang))
}

// FirstCameraName は初回に作る cam1 の表示名。日本語なら「カメラ1」、英語なら「Camera1」。
func FirstCameraName(lang i18n.Lang) string {
	if lang == i18n.JA {
		return "カメラ1"
	}
	return "Camera1"
}

// GenerateFor は Generate を、本体の言語 lang で行う。
func GenerateFor(path string, lang i18n.Lang) (*Config, error) {
	content := strings.Replace(defaultTemplate, "__CAM1_NAME__", FirstCameraName(lang), 1)
	for strings.Contains(content, `"*"`) {
		s, err := randomSecret()
		if err != nil {
			return nil, fmt.Errorf("乱数を生成できません: %w", err)
		}
		content = strings.Replace(content, `"*"`, `"`+s+`"`, 1)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("設定ファイルが既にあるため上書きしません: %s", path)
		}
		return nil, fmt.Errorf("設定ファイルを作成できません: %w", err)
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return nil, fmt.Errorf("設定ファイルを書き込めません: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("設定ファイルを閉じられません: %w", err)
	}
	return Load(path)
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// hostNameRe は publish_host に書けるホスト名の文字。
var hostNameRe = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)

// maxHostLen はホスト名の長さの上限。
const maxHostLen = 253

// FieldError は検証に落ちた項目1つ分。
type FieldError struct {
	Field, Reason string
	Message       i18n.Msg
}

// ValidationError は検証に落ちた項目すべて（見つけた順）。
type ValidationError struct{ Fields []FieldError }

// Error は1項目1行の "field: reason" をつないだ文を返す。
func (e *ValidationError) Error() string {
	lines := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		lines[i] = f.Field + ": " + f.Reason
	}
	return "設定が不正です:\n  - " + strings.Join(lines, "\n  - ")
}

// ByField は項目名 → 理由。同じ項目に複数あれば「。」でつなぐ。
func (e *ValidationError) ByField() map[string]string {
	m := make(map[string]string, len(e.Fields))
	for _, f := range e.Fields {
		if prev, ok := m[f.Field]; ok {
			m[f.Field] = prev + "。" + f.Reason
		} else {
			m[f.Field] = f.Reason
		}
	}
	return m
}

// Validate は設定値を検証する。違反はすべて集めて、項目名と理由を *ValidationError にまとめる。問題がなければ nil。
func (c *Config) Validate() error { return c.validate(nil) }

// ValidateChanged は Validate と同じ検査で、2つの欄を比べる誤り（down_sec と low_sec、recover_kbps と fail_kbps）を、
// old（今の保存した設定）から利用者が変えたほうの欄に出す。old が nil のとき、両方を変えたとき、どちらも変えていないときは、
// 今までどおり down_sec と recover_kbps に出す。
func (c *Config) ValidateChanged(old *Config) error { return c.validate(old) }

func (c *Config) validate(old *Config) error {
	var errs []FieldError
	add := func(field string, reason i18n.Msg) {
		errs = append(errs, FieldError{Field: field, Reason: i18n.Render(i18n.JA, reason), Message: reason})
	}
	if c.Language != "auto" && c.Language != "ja" && c.Language != "en" {
		add("language", i18n.New("config.validation_34", "a", fmt.Sprintf("%q", c.Language)))
	}

	// 閾値
	var oldCommon *Switch
	if old != nil {
		oldCommon = &old.Switch
	}
	checkThresholds(c.Switch, "switch", add, thresholdScope{old: oldCommon})

	// カメラ
	c.validateCameras(add, old)

	// 受付
	if !c.MediaMTX.RTMPEnabled && !c.MediaMTX.SRTEnabled {
		add("mediamtx.rtmp_enabled", i18n.New("config.validation_01"))
	}

	// ポート
	type portEntry struct {
		field string
		port  int
	}
	var ports []portEntry
	for _, p := range []portEntry{
		{"mediamtx.rtmp_port", c.MediaMTX.RTMPPort},
		{"mediamtx.srt_port", c.MediaMTX.SRTPort},
		{"mediamtx.rtsp_port", c.MediaMTX.RTSPPort},
		{"mediamtx.api_port", c.MediaMTX.APIPort},
	} {
		if p.port < 1 || p.port > 65535 {
			add(p.field, i18n.New("config.validation_02", "a", fmt.Sprintf("%d", p.port)))
			continue
		}
		ports = append(ports, p)
	}
	if c.OBS.Port < 1 || c.OBS.Port > 65535 {
		add("obs.port", i18n.New("config.validation_02", "a", fmt.Sprintf("%d", c.OBS.Port)))
	}
	if c.Admin.Port < 1 || c.Admin.Port > 65535 {
		add("admin.port", i18n.New("config.validation_02", "a", fmt.Sprintf("%d", c.Admin.Port)))
	} else {
		ports = append(ports, portEntry{"admin.port", c.Admin.Port})
	}
	for i := range ports {
		for j := i + 1; j < len(ports); j++ {
			if ports[i].port == ports[j].port {
				add(ports[j].field, i18n.New("config.validation_03", "a", fmt.Sprintf("%s", ports[i].field), "b", fmt.Sprintf("%d", ports[i].port)))
			}
		}
	}

	// path の1段目（空は1段の path）。/ ? # : 空白は URL や SRT の streamid を壊す
	if strings.ContainsAny(c.Stream.App, "/?#: \t\r\n\u3000") {
		add("stream.app", i18n.New("config.validation_04"))
	} else if c.Stream.App != "" && !nameRe.MatchString(c.Stream.App) {
		add("stream.app", i18n.New("config.validation_05"))
	}

	// 資格情報と path 名
	for _, f := range []struct{ field, v string }{
		{"stream.read_user", c.Stream.ReadUser},
		{"stream.read_pass", c.Stream.ReadPass},
	} {
		if f.v == "" {
			add(f.field, i18n.New("config.validation_06"))
		} else if !nameRe.MatchString(f.v) {
			add(f.field, i18n.New("config.validation_07"))
		}
	}
	for _, f := range []struct{ field, v string }{
		{"stream.read_pass", c.Stream.ReadPass},
	} {
		if f.v != "" && len(f.v) < 8 {
			add(f.field, i18n.New("config.validation_08", "a", fmt.Sprintf("%d", len(f.v))))
		}
	}
	for _, f := range []struct{ field, v string }{
		{"stream.read_user", c.Stream.ReadUser},
	} {
		if f.v == "any" {
			add(f.field, i18n.New("config.validation_09"))
		}
	}
	if regexp.MustCompile(`^cam[1-8]$`).MatchString(c.Stream.ReadUser) {
		add("stream.read_user", i18n.New("config.validation_10"))
	}

	for _, cam := range c.Cameras {
		field := "cameras[" + cam.ID + "].publish_pass"
		if cam.PublishPass == "" {
			add(field, i18n.New("config.validation_06"))
		} else if !nameRe.MatchString(cam.PublishPass) {
			add(field, i18n.New("config.validation_07"))
		} else if len(cam.PublishPass) < 8 {
			add(field, i18n.New("config.validation_08", "a", fmt.Sprint(len(cam.PublishPass))))
		}
	}

	// 送信用 URL と OBS 用 URL の host。IP アドレスか、スキーム・ポート・パス・角括弧を含まないホスト名
	for _, f := range []struct{ field, v string }{
		{"stream.publish_host", c.Stream.PublishHost},
		{"stream.obs_read_host", c.Stream.ObsReadHost},
	} {
		if h := f.v; h != "" && net.ParseIP(h) == nil && (len(h) > maxHostLen || !hostNameRe.MatchString(h)) {
			add(f.field, i18n.New("config.validation_11"))
		}
	}
	// 送信用 URL に出すポート。0 は受信のポートと同じ。外側のポートなので受信のポートとの重複は問わない
	for _, f := range []struct {
		field string
		v     int
	}{
		{"stream.publish_rtmp_port", c.Stream.PublishRTMPPort},
		{"stream.publish_srt_port", c.Stream.PublishSRTPort},
	} {
		if f.v < 0 || f.v > 65535 {
			add(f.field, i18n.New("config.validation_12", "a", fmt.Sprintf("%d", f.v)))
		}
	}

	// シーン名
	// obs.standby_scene は空を許す（選んでいない。OBS に待機シーンがないときと同じに扱う。core の spec v2.19）
	if c.OnStreamStart.Enabled {
		if c.OnStreamStart.Scene == "" {
			add("on_stream_start.scene", i18n.New("config.validation_13"))
		} else if c.OnStreamStart.Scene == c.OBS.StandbyScene {
			add("on_stream_start.scene", i18n.New("config.validation_14"))
		}
	}

	c.validateSceneFallbacks(add)

	if c.Admin.Password != "" && utf8.RuneCountInString(c.Admin.Password) < 8 {
		add("admin.password", i18n.New("config.validation_08", "a", fmt.Sprint(utf8.RuneCountInString(c.Admin.Password))))
	}

	// ログ
	if c.Log.Dir == "" {
		add("log.dir", i18n.New("config.validation_06"))
	}
	if c.Log.KeepDays < 0 {
		add("log.keep_days", i18n.New("config.validation_15", "a", fmt.Sprintf("%d", c.Log.KeepDays)))
	}

	switch c.OBS.StudioModeHide {
	case StudioHideStandby, StudioHideIgnore, StudioHideHide:
	default:
		add("obs.studio_mode_hide", i18n.New("config.validation_16", "a", fmt.Sprintf("%q", c.OBS.StudioModeHide)))
	}

	// GUI
	switch c.GUI.CloseAction {
	case CloseMinimize, CloseConfirm, CloseQuit:
	default:
		add("gui.close_action", i18n.New("config.validation_17", "a", fmt.Sprintf("%q", c.GUI.CloseAction)))
	}

	errs = dedupeErrors(dropCompareBehindOwn(errs))
	if len(errs) == 0 {
		return nil
	}
	return &ValidationError{Fields: errs}
}

// dropCompareBehindOwn は、1つの欄に自分の誤り（1 以上にしてください）と比べる誤りが両方あるとき、自分の誤りだけを残す（S2-107）。
// 自分の誤りを直したあとの保存で比べる誤りが残れば、そのとき出る。出す欄を移したあとの欄（共通の欄）も同じ扱い。
func dropCompareBehindOwn(errs []FieldError) []FieldError {
	own := map[string]bool{}
	for _, e := range errs {
		if e.Message.Code == "config.validation_19" {
			own[e.Field] = true
		}
	}
	if len(own) == 0 {
		return errs
	}
	out := errs[:0:0]
	for _, e := range errs {
		switch e.Message.Code {
		case "config.validation_18", "config.validation_20", "config.validation_35", "config.validation_36":
			if own[e.Field] {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// dedupeErrors は同じ欄に同じ文が2つ出るのを1つにする。カメラが共通の値を引き継ぐとき、共通の欄の比べる誤りが
// 共通の検査とカメラの検査の両方から出るため（S2-107 の実機の確認で見つけた）。
func dedupeErrors(errs []FieldError) []FieldError {
	seen := map[string]bool{}
	out := errs[:0:0]
	for _, e := range errs {
		key := e.Field + "\x00" + e.Reason
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	return out
}

// Warnings は起動のたびにログへ出す警告を返す。admin.lan が true のときだけ警告がある。
func (c *Config) Warnings() []string { return i18n.Strings(i18n.JA, c.WarningMessages()) }

func (c *Config) WarningMessages() []i18n.Msg {
	if !c.Admin.LAN {
		return nil
	}
	return []i18n.Msg{i18n.New("config.lan")}
}

// thresholdScope は比べる誤りの出す欄を決めるための材料。old は変える前の同じ範囲の値（nil なら知らない）、
// own はカメラの上書き（共通の switch の検査では nil）。
type thresholdScope struct {
	old *Switch
	own *SwitchOverride
}

var thresholdValue = map[string]func(Switch) int{
	"fail_kbps":    func(s Switch) int { return s.FailKbps },
	"low_sec":      func(s Switch) int { return s.LowSec },
	"recover_kbps": func(s Switch) int { return s.RecoverKbps },
	"down_sec":     func(s Switch) int { return s.DownSec },
}

var thresholdOverride = map[string]func(*SwitchOverride) *int{
	"fail_kbps":    func(o *SwitchOverride) *int { return o.FailKbps },
	"low_sec":      func(o *SwitchOverride) *int { return o.LowSec },
	"recover_kbps": func(o *SwitchOverride) *int { return o.RecoverKbps },
	"down_sec":     func(o *SwitchOverride) *int { return o.DownSec },
}

// compareTarget は 2つの欄 def と other を比べる誤りを、どちらの欄に出すかを返す（欄の名前と、移したかどうか）。
// other だけを変えたときは other、それ以外（def だけ、両方、どちらも、変える前が分からない）は def。
// 出す欄を変えた（値が変わった）ときは、上書きしていなければ共通の欄に出す（共通の値が変わって食い違った）。
func (sc thresholdScope) compareTarget(prefix string, sw Switch, def, other string) (path string, moved bool) {
	field := def
	if sc.old != nil {
		changedDef := thresholdValue[def](sw) != thresholdValue[def](*sc.old)
		changedOther := thresholdValue[other](sw) != thresholdValue[other](*sc.old)
		if changedOther && !changedDef {
			field, moved = other, true
		}
		if sc.own != nil && thresholdOverride[field](sc.own) == nil && (changedDef || moved) {
			return "switch." + field, moved
		}
	}
	return prefix + "." + field, moved
}

// checkThresholds は閾値の規則を確かめる。prefix は項目名の前につける（"switch" や "cameras[cam1].switch"）。
func checkThresholds(sw Switch, prefix string, add func(field string, reason i18n.Msg), sc thresholdScope) {
	if sw.RecoverKbps <= sw.FailKbps {
		if path, moved := sc.compareTarget(prefix, sw, "recover_kbps", "fail_kbps"); moved {
			add(path, i18n.New("config.validation_36", "b", fmt.Sprintf("%d", sw.RecoverKbps), "c", fmt.Sprintf("%d", sw.FailKbps)))
		} else {
			add(path, i18n.New("config.validation_18", "b", fmt.Sprintf("%d", sw.FailKbps), "c", fmt.Sprintf("%d", sw.RecoverKbps)))
		}
	}
	for _, f := range []struct {
		field string
		v     int
	}{
		{"low_sec", sw.LowSec},
		{"recover_sec", sw.RecoverSec},
		{"down_sec", sw.DownSec},
	} {
		if f.v < 1 {
			add(prefix+"."+f.field, i18n.New("config.validation_19", "a", fmt.Sprintf("%d", f.v)))
		}
	}
	if sw.DownSec > sw.LowSec {
		if path, moved := sc.compareTarget(prefix, sw, "down_sec", "low_sec"); moved {
			add(path, i18n.New("config.validation_35", "b", fmt.Sprintf("%d", sw.DownSec), "c", fmt.Sprintf("%d", sw.LowSec)))
		} else {
			add(path, i18n.New("config.validation_20", "b", fmt.Sprintf("%d", sw.LowSec), "c", fmt.Sprintf("%d", sw.DownSec)))
		}
	}
}

var cameraIDRe = regexp.MustCompile(`^cam[1-8]$`)

const (
	minCameras = 1
	maxCameras = 8
	maxNameLen = 32
)

func (c *Config) validateCameras(add func(field string, reason i18n.Msg), old *Config) {
	if n := len(c.Cameras); n < minCameras || n > maxCameras {
		add("cameras", i18n.New("config.validation_21", "a", fmt.Sprintf("%d", minCameras), "b", fmt.Sprintf("%d", maxCameras), "c", fmt.Sprintf("%d", n)))
	}
	seen := map[string]bool{}
	for i, cam := range c.Cameras {
		p := fmt.Sprintf("cameras[%s]", cam.ID)
		switch {
		case !cameraIDRe.MatchString(cam.ID):
			add(p+".id", i18n.New("config.validation_23", "a", fmt.Sprintf("%q", cam.ID)))
		default:
			if seen[cam.ID] {
				add(p+".id", i18n.New("config.validation_24", "a", cam.ID, "b", fmt.Sprintf("%q", cam.ID)))
			} else {
				seen[cam.ID] = true
			}
		}
		if n := utf8.RuneCountInString(cam.Name); n > maxNameLen {
			add(p+".name", i18n.New("config.validation_25", "a", fmt.Sprintf("%d", maxNameLen), "b", fmt.Sprintf("%d", n)))
		} else if strings.ContainsFunc(cam.Name, unicode.IsControl) {
			add(p+".name", i18n.New("config.validation_26"))
		}
		if cam.OnBad != "standby" && cam.OnBad != "hide" {
			add(p+".on_bad", i18n.New("config.validation_27", "a", fmt.Sprintf("%q", cam.OnBad)))
		}
		if cam.Switch != nil {
			sc := thresholdScope{own: cam.Switch}
			if old != nil {
				// 足したカードは、今の共通の値と比べる。
				before := old.Switch
				for j := range old.Cameras {
					if old.Cameras[j].ID == cam.ID {
						before = old.CameraSwitch(j)
					}
				}
				sc.old = &before
			}
			checkThresholds(c.CameraSwitch(i), p+".switch", add, sc)
		}
	}
}

// RenderFields は API 用に項目ごとの理由を組み立てる。
func (e *ValidationError) RenderFields(lang i18n.Lang) map[string]string {
	out := map[string]string{}
	for _, f := range e.Fields {
		reason := i18n.Render(lang, f.Message)
		if prev, ok := out[f.Field]; ok {
			sep := ". "
			if lang == i18n.JA {
				sep = "。"
			}
			// 文がすでに句点で終わっているときは、つなぎを足さない（「。。」にしない）。
			if strings.HasSuffix(prev, "。") {
				sep = ""
			} else if strings.HasSuffix(prev, ".") {
				sep = " "
			}
			reason = prev + sep + reason
		}
		out[f.Field] = reason
	}
	return out
}

// SortCameras は読み込みと保存でカメラを番号順にする（id は cam1〜cam8）。
func (c *Config) SortCameras() {
	sort.SliceStable(c.Cameras, func(i, j int) bool { return c.Cameras[i].ID < c.Cameras[j].ID })
}
