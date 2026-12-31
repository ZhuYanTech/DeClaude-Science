package models

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Let the signed local client manage its own ChatGPT credentials.
func clientCommand(ctx context.Context, dir string, args ...string) (*exec.Cmd, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	for _, parent := range []string{"/Applications", filepath.Join(home, "Applications")} {
		for _, app := range []string{"ChatGPT.app", "Codex.app"} {
			for _, rel := range []string{"codex-cli/CodexCLI.app/Contents/MacOS/codex", "codex"} {
				bin := filepath.Join(parent, app, "Contents/Resources", rel)
				if resolved, err := filepath.EvalSymlinks(bin); err != nil || resolved != bin {
					continue
				}
				if exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", "-R", `=anchor apple generic and identifier "codex" and certificate leaf[subject.OU] = "2DC432GLL2"`, bin).Run() != nil {
					continue
				}
				cmd := exec.CommandContext(ctx, bin, args...)
				cmd.Dir = dir
				cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "HOME=" + home, "CODEX_HOME=" + filepath.Join(home, ".codex"), "TMPDIR=" + dir, "LANG=en_US.UTF-8"}
				cmd.WaitDelay = 2 * time.Second
				return cmd, nil
			}
		}
	}
	return nil, errors.New("未找到经过签名验证的 ChatGPT 或 Codex 客户端")
}

func subscriptionCatalog(ctx context.Context) (Catalog, error) {
	var catalog Catalog
	dir, err := os.MkdirTemp("", "declaude-catalog-")
	if err != nil {
		return catalog, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd, err := clientCommand(ctx, dir, "app-server", "--stdio", "--log-dir", dir, "--forced-login-method", "chatgpt")
	if err != nil {
		return catalog, err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return catalog, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return catalog, err
	}
	if err := cmd.Start(); err != nil {
		return catalog, err
	}
	defer func() { in.Close(); cancel(); cmd.Wait() }()
	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 65536), 4<<20)
	enc := json.NewEncoder(in)
	sequence := 0
	call := func(method string, params object, result any) bool {
		sequence++
		if enc.Encode(object{"id": sequence, "method": method, "params": params}) != nil {
			return false
		}
		for scan.Scan() {
			var msg struct {
				ID     int
				Result json.RawMessage
			}
			if json.Unmarshal(scan.Bytes(), &msg) == nil && msg.ID == sequence {
				return json.Unmarshal(msg.Result, result) == nil
			}
		}
		return false
	}
	if !call("initialize", object{"clientInfo": object{"name": "declaude_science", "version": "1"}}, new(object)) || enc.Encode(object{"method": "initialized"}) != nil {
		return catalog, errors.New("无法初始化本机模型目录")
	}
	var account struct {
		Account struct{ Type, PlanType string }
	}
	if !call("account/read", object{"refreshToken": false}, &account) || account.Account.Type != "chatgpt" {
		return catalog, errors.New("请先在本机 Codex 登录 ChatGPT")
	}
	if ValidID(account.Account.PlanType) {
		catalog.Plan = account.Account.PlanType
	}
	params := object{"includeHidden": false, "modelProvider": "openai", "limit": 100}
	for i := 0; i < 10; i++ {
		var page struct {
			Data []struct {
				ID, DefaultReasoningEffort string
				IsDefault, Hidden          bool
				SupportedReasoningEfforts  []struct{ ReasoningEffort string }
			}
			NextCursor string
		}
		if !call("model/list", params, &page) {
			return catalog, errors.New("无法读取 ChatGPT 模型列表")
		}
		for _, entry := range page.Data {
			if entry.Hidden || !ValidID(entry.ID) {
				continue
			}
			m := Model{ID: entry.ID, Default: entry.IsDefault}
			for _, item := range entry.SupportedReasoningEfforts {
				if ValidID(item.ReasoningEffort) {
					m.Efforts = append(m.Efforts, item.ReasoningEffort)
				}
			}
			if slices.Contains(m.Efforts, entry.DefaultReasoningEffort) {
				m.DefaultEffort = entry.DefaultReasoningEffort
			}
			catalog.Models = append(catalog.Models, m)
		}
		if page.NextCursor == "" {
			break
		}
		params["cursor"] = page.NextCursor
	}
	type window struct {
		UsedPercent, WindowDurationMins int
		ResetsAt                        int64
	}
	var usage struct {
		RateLimits struct{ Primary, Secondary *window }
	}
	if call("account/rateLimits/read", object{}, &usage) {
		for _, period := range []*window{usage.RateLimits.Primary, usage.RateLimits.Secondary} {
			if period != nil && period.WindowDurationMins > 0 {
				catalog.Limits = append(catalog.Limits, usageLimit{period.WindowDurationMins, period.UsedPercent, period.ResetsAt})
			}
		}
	}
	return catalog, nil
}

// Ask for proposals only. The workbench owns tool execution and approvals.
func subscriptionReply(ctx context.Context, p Profile, history []object, tools []object) ([]object, error) {
	dir, err := os.MkdirTemp("", "declaude-inference-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	answer := filepath.Join(dir, "reply")
	args := []string{"exec", "--model", p.Model, "--sandbox", "read-only", "--skip-git-repo-check", "--ephemeral", "--no-subagents", "--ignore-user-config", "--no-read-memories", "--web-search", "disabled", "--output-last-message", answer, "-c", `forced_login_method="chatgpt"`, "-c", `model_provider="openai"`}
	for _, feature := range []string{"shell_tool", "unified_exec", "apps", "plugins", "hooks", "browser_use", "computer_use", "image_generation", "skill_mcp_dependency_install"} {
		args = append(args, "--disable", feature)
	}
	if p.Effort != "" {
		args = append(args, "--effort", p.Effort)
	}
	count := 0
	for _, msg := range history {
		parts, _ := msg["content"].([]object)
		for _, part := range parts {
			if part["type"] != "image_url" {
				continue
			}
			source, _ := part["image_url"].(object)
			media, data, ok := strings.Cut(str(source["url"]), ";base64,")
			ext := map[string]string{"data:image/png": "png", "data:image/jpeg": "jpg", "data:image/webp": "webp", "data:image/gif": "gif"}[media]
			image, err := base64.StdEncoding.DecodeString(data)
			if !ok || err != nil || ext == "" {
				return nil, errors.New("无法读取图片")
			}
			count++
			name := fmt.Sprintf("attachment-%d.%s", count, ext)
			if err := os.WriteFile(filepath.Join(dir, name), image, 0600); err != nil {
				return nil, err
			}
			args = append(args, "--image", name)
			delete(part, "image_url")
			part["type"], part["text"] = "text", name
		}
	}
	instruction := "Answer the latest request in the supplied conversation. Do not access resources or execute commands."
	if len(tools) > 0 {
		schema := filepath.Join(dir, "answer.json")
		const shape = `{"type":"object","additionalProperties":false,"required":["answer","requests"],"properties":{"answer":{"type":"string"},"requests":{"type":"array","items":{"type":"object","required":["tool","input"],"additionalProperties":false,"properties":{"tool":{"type":"string"},"input":{"type":"string"}}}}}}`
		if err := os.WriteFile(schema, []byte(shape), 0600); err != nil {
			return nil, err
		}
		args = append(args, "--output-schema", schema)
		instruction += " When a listed tool is needed, propose requests with the exact tool name and JSON-encoded input object."
	}
	cmd, err := clientCommand(ctx, dir, append(args, "-")...)
	if err != nil {
		return nil, err
	}
	input, _ := json.Marshal(object{"conversation": history, "tools": tools})
	cmd.Stdin = bytes.NewReader(append([]byte(instruction+"\n"), input...))
	if err := cmd.Run(); err != nil {
		return nil, errors.New("ChatGPT 请求失败，请检查登录状态或模型额度")
	}
	b, err := os.ReadFile(answer)
	if err != nil {
		return nil, errors.New("无法读取 ChatGPT 回复")
	}
	if len(tools) == 0 {
		return []object{{"type": "text", "text": string(b)}}, nil
	}
	var result struct {
		Answer   string
		Requests []struct{ Tool, Input string }
	}
	if json.Unmarshal(b, &result) != nil {
		return nil, errors.New("模型未按要求返回工具请求")
	}
	var blocks []object
	if result.Answer != "" {
		blocks = append(blocks, object{"type": "text", "text": result.Answer})
	}
	for _, request := range result.Requests {
		if !slices.ContainsFunc(tools, func(tool object) bool { return tool["name"] == request.Tool }) {
			return nil, errors.New("未知工具")
		}
		block, err := toolUse("", request.Tool, request.Input)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}
