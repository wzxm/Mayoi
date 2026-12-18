// Package releasecenter manages the local mogu-build installation and JSON protocol.
package releasecenter

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

type Item struct{ ID, Name, Status, Source string }
type Task struct {
	Site                           string `json:"site"`
	Job                            string `json:"job"`
	Queue                          string `json:"queue"`
	Number                         int    `json:"number,omitempty"`
	Project, Status, Link, Message string
}
type ChangeCounts struct {
	Added, Modified, Pending, Conflicts, Blockers, Deleted int
}

type PreviewProject struct {
	Code string
	ChangeCounts
}

type PreviewEnvironment struct {
	Env string
	ChangeCounts
	Skipped  []string
	Projects []PreviewProject
}

type SyncPreview struct {
	Kind, Note   string
	Projects     []string
	Environments []PreviewEnvironment
}

type VerificationItem struct {
	Env, Code, Issue string
	Version          int
	Verified         *bool
	Skipped          []string
}

type Event struct {
	V                                                       int
	Event, RequestID, PromptID, Text, Path, Status, Version string
	Items                                                   []Item
	Publish, Legacy, Capabilities                           []string
	Task                                                    Task
	Preview                                                 *SyncPreview
	Verification                                            []VerificationItem
}
type Answer struct {
	Approved bool
	Value    string
}
type Tool struct{ Node, CLI, Version string }
type Handler func(Event) Answer

// Run binds every reply to the current subprocess and one prompt. No request
// payloads pass through argv or stderr (including the CLI's conflict details).
func (t Tool) Run(ctx context.Context, params map[string]any, handle Handler) (Event, error) {
	var result Event
	if t.CLI == "" {
		return result, errors.New("请先安装 mogu-build")
	}
	args := []string{t.CLI, "bridge", "--protocol", "1"}
	if params["method"] == "config" {
		args = []string{t.CLI, "config", "--json"}
	}
	cmd := exec.CommandContext(ctx, t.Node, args...)
	cmd.Dir = toolDir(t.CLI)
	cmd.Env = toolEnv(t.Node, cmd.Dir, false)
	if params["method"] == "config" {
		data, err := cmd.Output()
		if err != nil || json.Unmarshal(data, &result.Items) != nil {
			return result, errors.New("凭证状态读取失败")
		}
		return result, nil
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return result, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return result, err
	}
	if err = cmd.Start(); err != nil {
		return result, err
	}
	defer func() {
		stdin.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	id := fmt.Sprint(time.Now().UnixNano())
	params["v"] = 1
	params["requestId"] = id
	enc := json.NewEncoder(stdin)
	if err = enc.Encode(params); err != nil {
		return result, err
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(nil, 16<<20)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.V != 1 || e.RequestID != id {
			return result, errors.New("工具协议不匹配")
		}
		switch e.Event {
		case "error":
			return result, errors.New(e.Text)
		case "result":
			result = e
		case "progress", "report", "submitted":
			if handle != nil {
				handle(e)
			}
		case "confirmationRequired", "conflict", "credentialRequired":
			if handle == nil || e.PromptID == "" {
				return result, errors.New("缺少交互确认")
			}
			a := handle(e)
			if err = enc.Encode(map[string]any{"v": 1, "requestId": id, "promptId": e.PromptID, "approved": a.Approved, "value": a.Value}); err != nil {
				return result, err
			}
		default:
			return result, errors.New("无法识别的工具事件")
		}
	}
	if err = sc.Err(); err != nil {
		return result, err
	}
	if err = cmd.Wait(); err != nil || result.Event == "" {
		return result, errors.New("工具连接中断，请核对操作记录，勿重复提交")
	}
	return result, nil
}
