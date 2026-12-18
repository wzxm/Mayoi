package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"mayoi/locales"
)

const (
	releaseTimeW    float32 = 99
	releaseEnvW     float32 = 115
	releaseStateW   float32 = 83
	releaseActionsW float32 = 123
)

func releaseRecordTitle(row releaseRecord) string {
	title := releaseLabel(row.Action)
	if row.Task.Project != "" && row.Task.Project != "语言库" {
		title += " · " + row.Task.Project
	}
	return title
}

func releaseRecordEnv(value string) string {
	var names []string
	for _, env := range strings.Split(value, ",") {
		if env = strings.TrimSpace(env); env != "" {
			names = append(names, releaseEnvironment(env))
		}
	}
	if len(names) == 0 {
		return "—"
	}
	return strings.Join(names, " / ")
}

func (a *app) releaseHistory(c *ui.Context, r *releaseCenter) {
	if len(r.history) == 0 {
		a.toolEmpty(c, "release-empty", iconClock, "还没有操作记录。提交的构建、发布和同步任务会显示在这里。", "", nil)
		return
	}
	p := a.pal
	width, _ := c.Size()
	compact := width < 690
	ui.Column(c.Key("history-table")).FillWidth().Shrink(0).Border(1, p.border).Radius(9).Clip().Children(func() {
		if !compact {
			ui.Row(c.Key("history-head")).AlignItems(ui.Center).Gap(8).Padding(9, 12).
				Background(p.text.Alpha(.045)).Children(func() {
				ui.Text(c.Key("title"), "操作 / 项目").Grow(1).MinWidth(0).FontSize(11).FontWeight(600).TextColor(p.muted)
				releaseHistoryColumn(c, "time", "时间", releaseTimeW, p.muted)
				releaseHistoryColumn(c, "env", "环境", releaseEnvW, p.muted)
				releaseHistoryColumn(c, "status", "状态", releaseStateW, p.muted)
				releaseHistoryColumn(c, "actions", "操作", releaseActionsW, p.muted)
			})
		}
		for i, row := range r.history {
			a.releaseHistoryRow(c, r, row, i, compact, i > 0 || !compact)
		}
	})
}

func releaseHistoryColumn(c *ui.Context, key, text string, width float32, color ui.Color) {
	ui.Text(c.Key(key), text).Width(width).Shrink(0).SingleLine().ClipX().FontSize(11).TextColor(color).Tooltip(text)
}

func (a *app) releaseHistoryRow(c *ui.Context, r *releaseCenter, row releaseRecord, index int, compact, divider bool) {
	p := a.pal
	key := row.key()
	title, env := releaseRecordTitle(row), releaseRecordEnv(row.Env)
	stamp := time.Unix(0, row.Batch).Format("01-02 15:04")
	detail := strings.TrimSpace(row.Task.Message + "\n" + row.Issue)
	if row.Task.Number != 0 {
		detail = strings.TrimSpace(fmt.Sprintf("构建 #%d\n%s", row.Task.Number, detail))
	}
	status, statusColor := releaseLabel(row.Task.Status), p.muted
	switch row.Task.Status {
	case "QUEUED", "RUNNING":
		statusColor = p.accent
	case "SUCCESS":
		statusColor = p.addedFg
	case "FAILURE", "REJECTED":
		statusColor = p.dangerFg
	case "UNKNOWN", "UNSTABLE":
		statusColor = p.modifiedFg
		if row.Task.Status == "UNKNOWN" {
			status = "状态未知"
		}
	}
	rowBox := ui.Column(c.Key(fmt.Sprintf("history-row-%d", index))).FillWidth().Shrink(0)
	if divider {
		rowBox.BorderWidth(1, 0, 0, 0).BorderColor(p.border)
	}
	rowBox.Children(func() {
		titleView := func() {
			ui.Text(c.Key("title"), title).Grow(1).MinWidth(0).FontSize(13).FontWeight(600).TextColor(p.text).SingleLine().ClipX().Tooltip(title)
		}
		statusView := func() {
			ui.Box(c.Key("state")).Width(releaseStateW).Shrink(0).Children(func() {
				releaseTag(c, "status", status, statusColor)
			})
		}
		actions := func() {
			ui.Row(c.Key("actions")).Width(releaseActionsW).Shrink(0).Gap(4).Justify(ui.End).Children(func() {
				if detail != "" && a.iconButton(c, iconInfo, "查看记录详情", r.historyDetails != nil && *r.historyDetails == key).Clicked() {
					if r.historyDetails != nil && *r.historyDetails == key {
						r.historyDetails = nil
					} else {
						r.historyDetails = &key
					}
				}
				job := strings.HasPrefix(row.Task.Link, "https://jenkins.mogulinker.com/") || strings.HasPrefix(row.Task.Link, "https://front-end.mogulinker.com/")
				if job && a.iconButton(c, iconExternal, "查看 Jenkins", false).Clicked() {
					a.services.OpenURL(row.Task.Link)
				}
				if row.Path != "" && a.iconButton(c, iconFolderOpen, "显示本地报告", false).Clicked() {
					a.host.reveal(row.Path)
				}
				if r.canDeleteRecord(row) && a.iconButton(c, iconTrash, "删除记录", false).Clicked() {
					question := &confirm{
						title:   "删除这条操作记录？",
						message: title + " · " + stamp + "\n仅影响本机，不会取消远端任务。",
						ok:      locales.ButtonDelete(),
						danger:  true,
					}
					if r.canDeleteReport(row) {
						question.check = "同时永久删除本地报告（不可恢复）"
					}
					question.run = func() { r.deleteRecordWithReport(key, question.checked) }
					a.present(question)
				}
			})
		}
		if compact {
			ui.Column(c.Key("compact")).Padding(9, 10).Gap(5).Children(func() {
				ui.Row(c.Key("line")).Gap(6).AlignItems(ui.Center).Children(func() {
					titleView()
					statusView()
				})
				ui.Row(c.Key("metadata")).AlignItems(ui.Center).Gap(5).Wrap().Children(func() {
					ui.Text(c.Key("context"), stamp+" · "+env).FontSize(11).TextColor(p.muted).Grow(1).MinWidth(0)
					actions()
				})
			})
		} else {
			ui.Row(c.Key("line")).FillWidth().Padding(9, 12).Gap(8).AlignItems(ui.Center).Children(func() {
				titleView()
				releaseHistoryColumn(c, "time", stamp, releaseTimeW, p.muted)
				releaseHistoryColumn(c, "env", env, releaseEnvW, p.muted)
				statusView()
				actions()
			})
		}
		if detail != "" && r.historyDetails != nil && *r.historyDetails == key {
			a.releaseHistoryDetails(c, detail, row.Action == "verify" || row.Action == "sync", compact)
		}
	})
}
