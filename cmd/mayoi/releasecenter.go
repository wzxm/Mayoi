package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	rc "mayoi/internal/releasecenter"
	"mayoi/locales"
)

const releaseSection = "release"

var iconRelease = lucide(`<path d="M4.5 16.5c-1.5 1.26-2 5-2 5s3.74-.5 5-2a2.12 2.12 0 0 0-3-3ZM12 15l-3-3C11 5 16 2 22 2c0 6-3 11-10 13ZM9 12H3s1-4 3-5c1-.5 3-.5 5 0M12 15v6s4-1 5-3c.5-1 .5-3 0-5"/><circle cx="16.5" cy="7.5" r="1.5"/>`)

type releaseRecord struct {
	Batch                    int64
	Env, Action, Path, Issue string
	Task                     rc.Task
	Notified                 bool
}

func (r releaseRecord) pending() bool {
	return r.Task.Queue != "" && (r.Task.Status == "QUEUED" || r.Task.Status == "RUNNING")
}

// A record identity survives polling and a newer operation inserting rows above it.
type releaseRecordKey struct {
	Batch                                        int64
	Action, Env, Path, Site, Job, Queue, Project string
}

func (r releaseRecord) key() releaseRecordKey {
	return releaseRecordKey{r.Batch, r.Action, r.Env, r.Path, r.Task.Site, r.Task.Job, r.Task.Queue, r.Task.Project}
}

// All mutable fields belong to the UI thread. A single manager owns installation,
// confirmation and queue state across all editor and preferences windows.
type releaseCenter struct {
	m                                                *mayoi
	root                                             string
	tool                                             rc.Tool
	latest                                           rc.Package
	node, notice, progress, checkError, historyError string
	busy, checking, polling                          bool
	checked                                          time.Time
	hello                                            rc.Event
	accounts, apps                                   []rc.Item
	history                                          []releaseRecord
	historyDetails                                   *releaseRecordKey
	buildReviewDetails                               string
	prompt                                           rc.Event
	answer                                           chan rc.Answer
	input                                            string
	form                                             releaseForm
	batch                                            int64
	cancelled                                        bool
	verification                                     *releaseVerification
}

func (m *mayoi) releaseManager() *releaseCenter {
	if m.release == nil {
		r := &releaseCenter{m: m}
		m.release = r
		if p := settingsPath(); p != "" {
			r.root = filepath.Join(filepath.Dir(p), "release-center")
		}
		if r.root != "" {
			if data, err := os.ReadFile(filepath.Join(r.root, "history.json")); err == nil {
				if json.Unmarshal(data, &r.history) != nil {
					r.history = nil
					r.historyError = "历史文件无法解析，已停止覆盖"
				}
			}
		}
	}
	return m.release
}
func (m *mayoi) resumeReleaseCenter() {
	if p := settingsPath(); p != "" {
		if _, err := os.Stat(filepath.Join(filepath.Dir(p), "release-center", "history.json")); err == nil {
			r := m.releaseManager()
			if slices.ContainsFunc(r.history, releaseRecord.pending) {
				r.refresh(false)
			}
		}
	}
}
func (r *releaseCenter) redraw() {
	for _, h := range r.m.wins {
		h.a.invalidate()
	}
	if w := r.m.prefs; w != nil {
		w.invalidate()
	}
}
func (r *releaseCenter) refresh(check bool) {
	if r.root == "" {
		r.notice = "无法访问本机用户目录"
		return
	}
	if check && !r.checking && time.Since(r.checked) > time.Hour {
		r.checking = true
		go func() {
			p, err := rc.Latest(context.Background())
			mygo.RunOnMain(func() {
				r.checking = false
				r.checkError = ""
				if err != nil {
					r.checkError = err.Error()
				} else {
					r.latest = p
					r.checked = time.Now()
				}
				r.redraw()
			})
		}()
	}
	if r.busy {
		return
	}
	r.busy = true
	r.progress = "正在检查运行环境与凭证…"
	go func() {
		<-shellPathReady
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := os.MkdirAll(r.root, 0700)
		var t rc.Tool
		var hello, config rc.Event
		var version string
		if err == nil {
			var node string
			node, version = rc.Runtime(ctx, r.root)
			t = rc.Current(r.root, node)
			if t.CLI == "" {
				t = rc.Linked(node)
			}
			if t.CLI != "" {
				config, err = t.Run(ctx, map[string]any{"method": "config"}, nil)
				if err == nil {
					hello, err = rc.Hello(ctx, t)
				}
			}
		}
		mygo.RunOnMain(func() {
			r.busy = false
			r.progress = ""
			r.notice = ""
			r.tool = t
			r.hello = hello
			r.node = version
			r.accounts = config.Items
			if err != nil {
				r.notice = err.Error()
			}
			r.redraw()
			r.poll()
		})
	}()
}
func (r *releaseCenter) install() {
	if r.busy || r.latest.Version == "" {
		return
	}
	p := r.latest
	r.busy = true
	r.progress = "正在准备 Node.js 并安装 mogu-build " + p.Version + "…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_, err := rc.Install(ctx, r.root, p)
		mygo.RunOnMain(func() {
			r.busy = false
			r.progress = ""
			if err != nil {
				r.notice = err.Error()
			} else {
				r.refresh(false)
			}
			r.redraw()
		})
	}()
}
func (r *releaseCenter) writeHistory(history []releaseRecord) bool {
	if r.historyError != "" || r.root == "" {
		return false
	}
	file := filepath.Join(r.root, "history.json")
	b, err := json.Marshal(history)
	if err == nil {
		err = os.WriteFile(file+".tmp", b, 0600)
	}
	if err == nil {
		err = os.Rename(file+".tmp", file)
	}
	if err != nil {
		_ = os.Remove(file + ".tmp")
		r.historyError = "无法保存操作记录，请检查磁盘与权限"
		return false
	}
	return true
}

func (r *releaseCenter) save() { r.writeHistory(r.history) }

func (r *releaseCenter) canDeleteRecord(row releaseRecord) bool {
	switch row.Task.Status {
	case "", "QUEUED", "RUNNING", "UNKNOWN":
		return false
	}
	return (r.batch == 0 || row.Batch != r.batch) && r.historyError == "" && r.root != ""
}

func (r *releaseCenter) deleteRecordWithReport(key releaseRecordKey, physical bool) bool {
	at := slices.IndexFunc(r.history, func(row releaseRecord) bool { return row.key() == key })
	if at < 0 || !r.canDeleteRecord(r.history[at]) {
		return false
	}
	var report *os.Root
	var name string
	if physical {
		row := r.history[at]
		if !r.canDeleteReport(row) {
			r.notice = "此报告不在发布中心报告目录内，或仍被其他记录使用，未删除。"
			return false
		}
		var err error
		report, name, err = openReleaseReport(row.Path)
		if err != nil {
			r.notice = "无法访问本地报告，未删除。"
			return false
		}
		defer report.Close()
	}
	next := slices.Delete(slices.Clone(r.history), at, at+1)
	if !r.writeHistory(next) {
		return false
	}
	if report != nil {
		if err := report.Remove(name); err != nil && !os.IsNotExist(err) {
			// Keep the record when the physical delete fails, if the disk still allows saving it.
			if r.writeHistory(r.history) {
				r.notice = "报告删除失败，已保留操作记录。"
			} else {
				r.history = next
				r.notice = "报告删除失败；报告文件仍在。"
			}
			return false
		}
	}
	r.history = next
	if r.historyDetails != nil && *r.historyDetails == key {
		r.historyDetails = nil
	}
	return true
}

func (r *releaseCenter) record(row releaseRecord) {
	r.history = append([]releaseRecord{row}, r.history...)
	r.save()
}
func (r *releaseCenter) finishBatches() {
	for i, row := range r.history {
		if row.Notified || row.Batch == r.batch || row.pending() {
			continue
		}
		count := 0
		var summary []string
		for _, other := range r.history {
			if other.Batch == row.Batch {
				if other.pending() {
					count = -1
					break
				}
				count++
				summary = append(summary, other.Task.Project+" "+releaseLabel(other.Task.Status))
			}
		}
		if count < 1 {
			continue
		}
		for j := range r.history {
			if r.history[j].Batch == r.history[i].Batch {
				r.history[j].Notified = true
			}
		}
		r.save()
		if len(r.m.wins) > 0 {
			h := r.m.wins[0]
			body := releaseLabel(row.Action) + " · " + row.Env + " · " + strings.Join(summary, " / ")
			h.notify(locales.PrefSectionRelease(), body, func() { r.form.page = 3; h.a.openRelease() })
			r.m.toast(body)
		}
	}
}
func releaseLabel(key string) string {
	names := map[string]string{"build": "项目构建", "publish": "项目发布", "sync": "多语言同步", "verify": "语言库校验", "QUEUED": "排队中", "RUNNING": "执行中", "UNKNOWN": "提交状态未知，请先核查", "REJECTED": "提交被拒绝", "CANCELLED": "已取消", "ABORTED": "已中止", "SUCCESS": "成功", "FAILURE": "失败", "UNSTABLE": "不稳定", "NOT_BUILT": "未构建"}
	if name := names[key]; name != "" {
		return name
	}
	return key
}
func (r *releaseCenter) poll() {
	if r.polling || r.tool.CLI == "" || len(r.hello.Items) == 0 {
		return
	}
	var pending []releaseRecord
	for _, row := range r.history {
		if row.pending() {
			pending = append(pending, row)
		}
	}
	if len(pending) == 0 {
		return
	}
	r.polling = true
	t := r.tool
	go func() {
		delay := 5 * time.Second
		for _, row := range pending {
			task := row.Task
			q := map[string]any{"method": "status", "site": task.Site, "job": task.Job, "queue": task.Queue}
			if task.Number != 0 {
				q["number"] = task.Number
			}
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			ev, err := t.Run(ctx, q, nil)
			cancel()
			mygo.RunOnMain(func() {
				for i := range r.history {
					rec := &r.history[i]
					if rec.Batch != row.Batch || rec.Task.Site != task.Site || rec.Task.Queue != task.Queue {
						continue
					}
					if err != nil {
						rec.Issue = "暂时无法查询 · " + err.Error()
						delay = 30 * time.Second
					} else {
						rec.Issue = ""
						rec.Task.Status = ev.Task.Status
						rec.Task.Link = ev.Task.Link
						if ev.Task.Number != 0 {
							rec.Task.Number = ev.Task.Number
						}
					}
					if *rec != row {
						r.save()
					}
					break
				}
				r.finishBatches()
				r.redraw()
			})
		}
		time.AfterFunc(delay, func() { mygo.RunOnMain(func() { r.polling = false; r.poll() }) })
	}()
}
func (r *releaseCenter) respond(ok bool) {
	if r.answer != nil {
		r.cancelled = !ok
		r.answer <- rc.Answer{Approved: ok, Value: r.input}
		r.answer = nil
	}
	r.input = ""
	r.prompt = rc.Event{}
	r.buildReviewDetails = ""
}
func (r *releaseCenter) start(method, env string, q map[string]any) {
	if r.busy || len(r.hello.Items) == 0 {
		return
	}
	r.busy = true
	r.notice = ""
	r.progress = "正在准备…"
	r.cancelled = false
	r.verification = nil
	if method == "verify" {
		r.progress = "正在校验语言包…"
	}
	batch := time.Now().UnixNano()
	r.batch = batch
	q["method"] = method
	q["env"] = env
	t := r.tool
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
		defer cancel()
		var verificationReport rc.Event
		result, err := t.Run(ctx, q, func(e rc.Event) rc.Answer {
			var wait chan rc.Answer
			mygo.RunOnMain(func() {
				switch e.Event {
				case "progress":
					r.progress = e.Text
				case "submitted", "report":
					if e.Event == "report" && method == "verify" {
						verificationReport = e
						if r.cancelled {
							break
						}
					}
					task := e.Task
					if e.Event == "report" {
						task = rc.Task{Status: e.Status, Project: "语言库", Message: e.Text}
					}
					r.record(releaseRecord{Batch: batch, Env: env, Action: method, Task: task, Path: e.Path})
				default:
					wait = make(chan rc.Answer, 1)
					r.answer = wait
					r.prompt = e
					r.buildReviewDetails = ""
					r.input = ""
					r.progress = ""
				}
				r.redraw()
			})
			if wait != nil {
				select {
				case a := <-wait:
					return a
				case <-time.After(5 * time.Minute):
				case <-ctx.Done():
				}
			}
			return rc.Answer{}
		})
		mygo.RunOnMain(func() {
			r.batch = 0
			r.busy = false
			r.progress = ""
			r.answer = nil
			r.prompt = rc.Event{}
			r.buildReviewDetails = ""
			r.input = ""
			switch {
			case releaseWasCancelled(r.cancelled, err):
				r.notice = ""
			case method == "verify":
				r.verification = newReleaseVerification(env, verificationReport, err)
				r.form.page = 0
			case err != nil:
				r.notice = err.Error()
			default:
				r.notice = result.Text
				switch method {
				case "apps":
					r.apps = result.Items
				case "configure":
					r.accounts = result.Items
					r.apps = nil
				case "build", "publish":
					r.form.page = 3
				}
			}
			r.finishBatches()
			r.poll()
			r.redraw()
		})
	}()
}
func (a *app) releaseActive() bool { return a.releaseOpen }

func (a *app) openRelease() {
	if a.releaseOpen {
		return
	}
	a.releaseOpen = true
	if h, ok := a.host.(*desktop); ok {
		for _, other := range h.m.wins {
			if other.a != a && other.a.releaseOpen {
				other.a.releaseOpen = false
				other.a.invalidate()
			}
		}
		h.m.releaseManager().refresh(true)
	}
	a.invalidate()
}
