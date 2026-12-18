package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	rc "mayoi/internal/releasecenter"
)

type releaseVerification struct {
	env, path string
	items     []rc.VerificationItem
	details   []string
	expanded  map[string]bool
	ok        bool
}

var verifyLine = regexp.MustCompile(`^(test|pre|prod) ([a-zA-Z0-9._-]+) v(\d+) (.+)$`)
var verifyDifference = regexp.MustCompile(`^([\w-]+) 译文差异 (\d+) 个(?:，示例 (.+))?$`)

func releaseWasCancelled(cancelled bool, err error) bool {
	if err == nil {
		return false
	}
	return err.Error() == "未确认，已停止" ||
		(cancelled && err.Error() == "已取消或确认超时")
}

func newReleaseVerification(env string, report rc.Event, err error) *releaseVerification {
	v := &releaseVerification{env: env, path: report.Path, items: report.Verification, expanded: map[string]bool{}, ok: err == nil && report.Status != "FAILURE"}
	if err != nil {
		for _, line := range strings.Split(err.Error(), "\n") {
			if line = strings.TrimSpace(line); line == "" {
				continue
			}
			// The newer report already associates this error with its project.
			found := false
			for _, item := range v.items {
				if item.Issue != "" && item.Issue == line {
					found = true
					break
				}
			}
			if found {
				continue
			}
			// v1.1.0 supplies failing projects as text; don't infer which
			// unlisted projects passed from its aggregate counters.
			if m := verifyLine.FindStringSubmatch(line); len(m) == 5 && len(report.Verification) == 0 {
				number, _ := strconv.Atoi(m[3])
				failed := false
				v.items = append(v.items, rc.VerificationItem{Env: m[1], Code: m[2], Version: number, Verified: &failed, Issue: line})
				continue
			}
			v.details = append(v.details, line)
		}
	}
	return v
}

func (a *app) releaseVerificationView(c *ui.Context, v *releaseVerification, back func()) {
	p := a.pal
	ui.Scroll(c.Key("verification-scroll")).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c.Key("verification")).FillWidth().Padding(18, 22).Gap(14).Children(func() {
			ui.Text(c.Key("title"), "语言包校验结果").FontSize(19).FontWeight(650).TextColor(p.text)
			result, color := "校验通过", p.addedFg
			if !v.ok {
				result, color = "校验未全部通过", p.modifiedFg
			}
			ui.Row(c.Key("summary")).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				releaseTag(c, "result", result, color)
				for _, env := range strings.Split(v.env, ",") {
					releaseTag(c, env, releaseEnvironment(env), p.muted)
				}
				ui.Text(c.Key("read-only"), "仅校验，未同步或发布").FontSize(12).TextColor(p.muted)
			})
			for _, env := range []string{"test", "pre", "prod"} {
				var items []rc.VerificationItem
				for _, record := range v.items {
					if record.Env == env {
						items = append(items, record)
					}
				}
				if len(items) == 0 {
					continue
				}
				releaseCard(c, p, "verify-"+env, releaseEnvironment(env), func() {
					for i, item := range items {
						a.releaseVerifyProject(c, v, item, fmt.Sprint(env, "-", i))
					}
				})
			}
			if len(v.details) > 0 {
				releaseCard(c, p, "verify-details", "其他校验信息", func() {
					if ui.Button(c.Key("toggle"), releaseDetailLabel(v.expanded["other"])).Clicked() {
						v.expanded["other"] = !v.expanded["other"]
					}
					if v.expanded["other"] {
						ui.Text(c.Key("text"), strings.Join(v.details, "\n")).Selectable().FontSize(12).TextColor(p.muted)
					}
				})
			}
		})
	})
	ui.Row(c.Key("verification-footer")).Shrink(0).FillWidth().Gap(8).Wrap().Justify(ui.End).
		Padding(10, 22).BorderWidth(1, 0, 0, 0).BorderColor(p.border).Children(func() {
		if v.path != "" && ui.Button(c.Key("report"), "显示本地报告").Clicked() {
			a.host.reveal(v.path)
		}
		if ui.PrimaryButton(c.Key("back"), "返回同步").Clicked() {
			back()
		}
	})
}

func releaseDetailLabel(shown bool) string {
	if shown {
		return "收起详情"
	}
	return "查看详情"
}

func (a *app) releaseVerifyProject(c *ui.Context, v *releaseVerification, item rc.VerificationItem, key string) {
	p := a.pal
	ui.Column(c.Key(key)).Gap(6).FillWidth().Padding(9, 10).Radius(7).Background(p.editor).Border(1, p.border).Children(func() {
		ui.Row(c.Key("name")).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Text(c.Key("project"), item.Code).FontWeight(600).FontSize(12).TextColor(p.text).Grow(1).MinWidth(0)
			if item.Version > 0 {
				releaseTag(c, "version", fmt.Sprintf("v%d", item.Version), p.muted)
			}
			status, color := "未校验", p.muted
			if item.Verified != nil {
				status, color = "通过", p.addedFg
				if !*item.Verified {
					status, color = "未通过", p.modifiedFg
				}
			}
			releaseTag(c, "status", status, color)
		})
		if len(item.Skipped) > 0 {
			ui.Text(c.Key("skipped"), "跳过语种 · "+strings.Join(item.Skipped, "、")).FontSize(11).TextColor(p.muted)
		}
		if item.Issue == "" {
			return
		}
		detail := item.Issue
		if m := verifyLine.FindStringSubmatch(detail); len(m) == 5 {
			detail = m[4]
		}
		if m := verifyDifference.FindStringSubmatch(detail); len(m) == 4 {
			ui.Text(c.Key("difference"), fmt.Sprintf("%s · %s 条译文有差异", m[1], m[2])).FontSize(12).TextColor(p.text)
			detail = m[3]
			if detail != "" {
				detail = "示例 Key：" + detail
			}
		}
		if detail != "" {
			ui.Row(c.Key("detail-button")).Children(func() {
				if ui.Button(c.Key("toggle"), releaseDetailLabel(v.expanded[key])).FontSize(11).Clicked() {
					v.expanded[key] = !v.expanded[key]
				}
			})
			if v.expanded[key] {
				ui.Text(c.Key("detail"), detail).Selectable().FontSize(11).TextColor(p.muted)
			}
		}
	})
}
