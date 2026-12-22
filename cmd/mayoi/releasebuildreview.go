package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	rc "mayoi/internal/releasecenter"
)

type releaseBuildReview struct {
	env  string
	jobs []releaseBuildJob
}

type releaseBuildJob struct {
	project, job, ref string
	params            []releaseBuildParam
}

type releaseBuildParam struct{ key, value string }

// Bridge v1 provides only text for builds. Recognise the complete build plan
// unchanged, or keep the original confirmation visible if the format differs.
func parseReleaseBuildReview(e rc.Event) *releaseBuildReview {
	if e.Event != "confirmationRequired" {
		return nil
	}
	head, body, ok := strings.Cut(strings.ReplaceAll(e.Text, "\r\n", "\n"), "\n")
	if !ok {
		return nil
	}
	var env string
	switch head {
	case "缺失标签将从对应远端 release 创建并推送。":
		env = "lcic"
	case "预发布构建":
		env = "pre"
	case "确认提交以下生产构建？":
		env = "prod"
	default:
		return nil
	}
	p := &releaseBuildReview{env: env}
	projects := map[string]bool{}
	for _, block := range strings.Split(strings.TrimRight(body, "\n"), "\n\n") {
		lines := strings.Split(block, "\n")
		if len(lines) < 3 {
			return nil
		}
		project, job, ok := strings.Cut(lines[0], " · ")
		if !ok || project == "" || job == "" || projects[project] {
			return nil
		}
		projects[project] = true
		scope, ref, ok := strings.Cut(lines[1], " · ")
		if !ok || scope != env || ref == "" {
			return nil
		}
		t := releaseBuildJob{project: project, job: job, ref: ref}
		keys := map[string]bool{}
		for _, line := range lines[2:] {
			key, value, ok := strings.Cut(line, " = ")
			if !ok || key == "" || keys[key] {
				return nil
			}
			keys[key] = true
			t.params = append(t.params, releaseBuildParam{key, value})
		}
		if !keys["IS_DELETE_MODULES"] {
			return nil
		}
		p.jobs = append(p.jobs, t)
	}
	return p
}

func (t releaseBuildJob) highlights() []string {
	var labels []string
	for _, p := range t.params {
		switch {
		case p.key == "IS_DELETE_MODULES" && p.value == "true":
			labels = append(labels, "清理 node_modules")
		case p.key == "IS_DELETE_LOCK" && p.value == "true":
			labels = append(labels, "清理锁文件")
		case p.key == "环境选择" && p.value != "":
			labels = append(labels, "语言库 · "+p.value)
		case p.key == "GIT_ENVIRONMENT" && p.value == "bacheng":
			labels = append(labels, "巴城环境")
		case p.key == "NPM_BUILD_MODE" && strings.HasSuffix(p.value, "旧版"):
			labels = append(labels, "旧版构建模式")
		}
	}
	return labels
}

func (a *app) releaseBuildReviewView(c *ui.Context, r *releaseCenter, v *releaseBuildReview) {
	p := a.pal
	env := releaseEnvironment(v.env)
	color := p.accent
	if v.env == "lcic" {
		env = "LCIC"
	} else if v.env == "prod" {
		color = p.dangerFg
	}
	ui.Column(c.Key("build-review-intro")).Gap(7).FillWidth().Children(func() {
		ui.Text(c.Key("title"), "确认项目构建").FontSize(19).FontWeight(650).TextColor(p.text)
		ui.Row(c.Key("scope")).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			releaseTag(c, "environment", env, color)
			ui.Text(c.Key("count"), fmt.Sprintf("%d 个项目 · 确认后提交 Jenkins", len(v.jobs))).FontSize(12).TextColor(p.muted)
		})
	})
	if v.env == "lcic" || v.env == "prod" {
		title := "Git 标签"
		note := "已有标签会复用；缺失时先从对应仓库的远端 release 分支创建并推送，再提交构建。"
		if v.env == "prod" {
			title = "生产构建"
			note = "本次会提交生产环境的 Jenkins 构建。"
		}
		ui.Row(c.Key("build-review-notice")).FillWidth().Gap(8).AlignItems(ui.Start).
			Padding(9, 12).Radius(8).Background(color.Alpha(.09)).Children(func() {
			ui.Icon(c.Key("icon"), iconInfo).FontSize(14).TextColor(color).Shrink(0)
			ui.Column(c.Key("message")).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c.Key("title"), title).FontSize(12).FontWeight(600).TextColor(color)
				ui.Text(c.Key("body"), note).FontSize(12).TextColor(p.text)
			})
		})
	}

	width, _ := c.Size()
	compact := width < 620
	const refW, actionW float32 = 192, 100
	refTitle := "来源分支"
	if v.env == "lcic" {
		refTitle = "版本标签"
	}
	projects := map[string]string{}
	for _, item := range releaseBuildProjects(r.hello.Items) {
		projects[item.ID] = item.Name
	}
	// Include built-in repository names even if the tool's catalogue is unavailable.
	for _, t := range v.jobs {
		if projects[t.project] == "" {
			projects[t.project] = releaseBuildProjects([]rc.Item{{ID: t.project, Name: t.project}})[0].Name
		}
	}
	ui.Column(c.Key("build-review-table")).FillWidth().Border(1, p.border).Radius(9).Clip().Children(func() {
		if !compact {
			ui.Row(c.Key("head")).Gap(12).Padding(8, 12).Background(p.text.Alpha(.045)).Children(func() {
				ui.Text(c.Key("project"), "构建项目").Grow(1).MinWidth(0).FontSize(11).FontWeight(600).TextColor(p.muted)
				releaseHistoryColumn(c, "ref", refTitle, refW, p.muted)
				releaseHistoryColumn(c, "details", "构建参数", actionW, p.muted)
			})
		}
		for i, t := range v.jobs {
			open := r.buildReviewDetails == t.project
			ui.Column(c.Key(t.project)).FillWidth().Children(func() {
				if i > 0 || !compact {
					ui.Box(c.Key("divider")).FillWidth().Height(1).Background(p.border)
				}
				row := ui.Row(c.Key("row")).FillWidth().Gap(12).AlignItems(ui.Center).Padding(10, 12)
				if compact {
					row.Wrap()
				}
				row.Children(func() {
					name := projects[t.project]
					ui.Column(c.Key("project-info")).Grow(1).MinWidth(0).Gap(4).Children(func() {
						ui.Text(c.Key("project"), name).FontSize(13).FontWeight(600).TextColor(p.text).Selectable()
						if labels := t.highlights(); len(labels) > 0 {
							ui.Text(c.Key("options"), strings.Join(labels, " · ")).FontSize(11).TextColor(p.muted)
						}
						if compact {
							ui.Text(c.Key("ref"), refTitle+" · "+t.ref).FontSize(12).TextColor(p.text).Selectable()
						}
					})
					if !compact {
						ui.Text(c.Key("ref"), t.ref).Width(refW).Shrink(0).FontSize(12).TextColor(p.text).Selectable()
					}
					label := "查看参数"
					if open {
						label = "收起参数"
					}
					if ui.Button(c.Key("parameters"), label).Width(actionW).Shrink(0).FontSize(11).Tooltip(name + " · " + label).Clicked() {
						r.buildReviewDetails = t.project
						if open {
							r.buildReviewDetails = ""
						}
					}
				})
				if open {
					a.releaseBuildJobParams(c, t)
				}
			})
		}
	})
}

func (a *app) releaseBuildJobParams(c *ui.Context, t releaseBuildJob) {
	p := a.pal
	ui.Column(c.Key("parameters")).FillWidth().Gap(5).Padding(0, 12, 10, 12).Children(func() {
		ui.Column(c.Key("params-panel")).FillWidth().Gap(5).Padding(9, 10).
			Radius(7).Background(p.text.Alpha(.045)).Children(func() {
			a.releaseBuildParamRow(c, "job", "Jenkins 任务", t.job)
			for _, item := range t.params {
				a.releaseBuildParamRow(c, "param-"+item.key, item.key, item.value)
			}
		})
	})
}

func (a *app) releaseBuildParamRow(c *ui.Context, key, name, value string) {
	p := a.pal
	if value == "" {
		value = "（空）"
	}
	ui.Row(c.Key(key)).FillWidth().Gap(10).Children(func() {
		ui.Text(c.Key("key"), name).Width(144).Shrink(0).FontSize(11).TextColor(p.muted).Selectable()
		ui.Text(c.Key("value"), value).Grow(1).MinWidth(0).FontSize(11).TextColor(p.text).Selectable()
	})
}
