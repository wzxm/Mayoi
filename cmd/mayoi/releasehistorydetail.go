package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
)

var historyMetricLabels = [...]string{"新增", "修改", "草稿", "冲突", "阻断", "已发布", "已校验"}
var historySummaryLine = regexp.MustCompile(`^(test|pre|prod)\s+新增 (\d+) · 修改 (\d+) · 草稿 (\d+) · 冲突 (\d+) · 阻断 (\d+) · 已发布 (\d+) · 已校验 (\d+) · 跳过 (.+)$`)

type releaseHistorySummary struct {
	environment string
	metrics     [len(historyMetricLabels)]string
	skipped     string
}

// The CLI stores these lines in existing history; keep any unrecognised
// content intact rather than inventing counts or requiring a new report.
func splitReleaseHistorySummary(detail string) ([]releaseHistorySummary, string) {
	var rows []releaseHistorySummary
	var extra []string
	for _, line := range strings.Split(detail, "\n") {
		match := historySummaryLine.FindStringSubmatch(strings.TrimSpace(line))
		if len(match) != 10 {
			extra = append(extra, line)
			continue
		}
		row := releaseHistorySummary{environment: match[1], skipped: match[9]}
		copy(row.metrics[:], match[2:9])
		rows = append(rows, row)
	}
	return rows, strings.TrimSpace(strings.Join(extra, "\n"))
}

func (a *app) releaseHistoryDetails(c *ui.Context, detail string, language, compact bool) {
	p := a.pal
	var rows []releaseHistorySummary
	extra := detail
	if language {
		rows, extra = splitReleaseHistorySummary(detail)
	}
	ui.Column(c.Key("record-details")).FillWidth().Shrink(0).Margin(0, 12, 10).Padding(9, 10).Gap(6).
		Radius(6).Background(p.text.Alpha(.035)).Children(func() {
		if extra != "" {
			// Translate only the known stage marker; preserve other comments and errors.
			if len(rows) > 0 {
				for _, env := range []string{"test", "pre", "prod"} {
					if extra == env+" 预检" {
						extra = releaseEnvironment(env) + " · 预检"
					}
				}
			}
			ui.Text(c.Key("detail"), extra).Selectable().FontSize(12).TextColor(p.muted)
		}
		if len(rows) == 0 {
			return
		}
		if !compact {
			ui.Row(c.Key("metrics-header")).FillWidth().Padding(5, 6).Gap(6).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.border).Children(func() {
				a.releaseHistoryMetrics(c, nil)
			})
		}
		for i, row := range rows {
			if compact {
				ui.Column(c.Key(fmt.Sprintf("metrics-compact-%d", i))).FillWidth().Padding(6, 4).Gap(5).
					BorderWidth(1, 0, 0, 0).BorderColor(p.border).Children(func() {
					ui.Text(c.Key("env"), releaseEnvironment(row.environment)).FontSize(12).FontWeight(600).TextColor(p.text)
					ui.Row(c.Key("chips")).FillWidth().Gap(5).Wrap().Children(func() {
						for i, label := range historyMetricLabels {
							releaseTag(c, label, label+" "+row.metrics[i], a.releaseHistoryMetricColor(i, row.metrics[i]))
						}
					})
					if row.skipped != "无" {
						ui.Text(c.Key("skip"), "跳过语种 · "+row.skipped).FontSize(11).TextColor(p.modifiedFg)
					}
				})
				continue
			}
			ui.Row(c.Key(fmt.Sprintf("metrics-row-%d", i))).FillWidth().Padding(5, 6).Gap(6).AlignItems(ui.Center).Children(func() {
				a.releaseHistoryMetrics(c, &row)
			})
		}
	})
}

func (a *app) releaseHistoryMetricColor(index int, value string) ui.Color {
	if value == "0" {
		return a.pal.muted
	}
	switch index {
	case 3, 4:
		return a.pal.dangerFg
	case 6:
		return a.pal.addedFg
	default:
		return a.pal.text
	}
}

func (a *app) releaseHistoryMetrics(c *ui.Context, row *releaseHistorySummary) {
	p := a.pal
	if row == nil {
		releaseHistoryColumn(c, "environment", "环境", 105, p.muted)
	} else {
		releaseHistoryColumn(c, "environment", releaseEnvironment(row.environment), 105, p.text)
	}
	for i, label := range historyMetricLabels {
		value, color := label, p.muted
		if row != nil {
			value, color = row.metrics[i], a.releaseHistoryMetricColor(i, row.metrics[i])
		}
		ui.Text(c.Key(label), value).Width(0).Grow(1).MinWidth(0).SingleLine().ClipX().
			TextAlign(ui.Center).FontSize(11).TextColor(color)
	}
	skipped, color := "跳过语种", p.muted
	if row != nil {
		skipped = row.skipped
		if skipped == "无" {
			skipped = "—"
		} else {
			color = p.modifiedFg
		}
	}
	releaseHistoryColumn(c, "skipped", skipped, 98, color)
}
