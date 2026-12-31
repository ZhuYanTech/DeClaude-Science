package models

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
		for _, app := range []string{"Codex.app", "ChatGPT.app"} {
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
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, errors.New("Could not find a verified local Codex or ChatGPT app.")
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
	cmd, err := clientCommand(ctx, dir, "app-server", "--stdio", "--log-dir", dir, "--forced-login-method", "chatgpt", "-c", `model_provider="openai"`)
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
	kill := cmd.Cancel
	cmd.Cancel = func() error {
		// A child of Codex can keep a pipe open past the lookup deadline.
		out.Close()
		in.Close()
		return kill()
	}
	if err := cmd.Start(); err != nil {
		return catalog, errors.New("Could not start Codex. Update the local app and retry.")
	}
	defer func() { in.Close(); cancel(); cmd.Wait() }()
	catalog, err = readSubscription(out, in, func() bool {
		// Confirm a null RPC account with the same signed binary and profile.
		// A failed or ambiguous status command is never a reason to sign out.
		checkCtx, stop := context.WithTimeout(ctx, 3*time.Second)
		defer stop()
		check := exec.CommandContext(checkCtx, cmd.Path, "login", "status")
		check.Env, check.Dir, check.WaitDelay = cmd.Env, cmd.Dir, cmd.WaitDelay
		output, err := check.CombinedOutput()
		var exit *exec.ExitError
		return errors.As(err, &exit) && exit.ExitCode() == 1 && slices.Contains(strings.Split(string(output), "\n"), "Not logged in")
	})
	if ctx.Err() != nil && len(catalog.Models) == 0 {
		return Catalog{}, errors.New("Codex did not respond in time. Please refresh.")
	}
	return catalog, err
}

var accountUnavailable = errors.New("Codex could not check your ChatGPT session. Please refresh in a moment.")
var modelsUnavailable = errors.New("ChatGPT models are temporarily unavailable. Please refresh in a moment.")

// A null account needs confirmation before suggesting sign-in. RPC
// failures, a missing field and unknown account types are inconclusive.
func readSubscription(out io.Reader, in io.Writer, signedOut func() bool) (Catalog, error) {
	var catalog Catalog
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
				Error  json.RawMessage
			}
			if json.Unmarshal(scan.Bytes(), &msg) == nil && msg.ID == sequence {
				return len(msg.Error) == 0 && !bytes.Equal(msg.Result, []byte("null")) && json.Unmarshal(msg.Result, result) == nil
			}
		}
		return false
	}
	if !call("initialize", object{"clientInfo": object{"name": "declaude_science", "version": "1"}}, new(object)) || enc.Encode(object{"method": "initialized"}) != nil {
		return catalog, errors.New("Codex is temporarily unavailable. Please refresh in a moment.")
	}
	var status struct {
		Account            json.RawMessage
		RequiresOpenAIAuth *bool
	}
	if !call("account/read", object{"refreshToken": false}, &status) {
		return catalog, accountUnavailable
	}
	if string(status.Account) == "null" {
		if status.RequiresOpenAIAuth == nil || !*status.RequiresOpenAIAuth || !signedOut() {
			return catalog, accountUnavailable
		}
		return catalog, errors.New("No ChatGPT session found. Sign in to ChatGPT in Codex, then refresh.")
	}
	var account struct{ Type, PlanType string }
	if json.Unmarshal(status.Account, &account) != nil {
		return catalog, accountUnavailable
	}
	switch account.Type {
	case "chatgpt":
		if ValidID(account.PlanType) {
			catalog.Plan = account.PlanType
		}
	case "apiKey":
		return catalog, errors.New("Codex is using an API key. Choose a ChatGPT account to use this subscription.")
	default:
		return catalog, accountUnavailable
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
		if !call("model/list", params, &page) || page.Data == nil {
			return Catalog{}, modelsUnavailable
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
	if len(catalog.Models) == 0 {
		return catalog, modelsUnavailable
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
				return nil, errors.New("Could not read the image attachment.")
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
		return nil, errors.New("The ChatGPT request failed. Check your connection and usage limits, then retry.")
	}
	b, err := os.ReadFile(answer)
	if err != nil {
		return nil, errors.New("Could not read the ChatGPT reply.")
	}
	if len(tools) == 0 {
		return []object{{"type": "text", "text": string(b)}}, nil
	}
	var result struct {
		Answer   string
		Requests []struct{ Tool, Input string }
	}
	if json.Unmarshal(b, &result) != nil {
		return nil, errors.New("The model returned an invalid tool response.")
	}
	var blocks []object
	if result.Answer != "" {
		blocks = append(blocks, object{"type": "text", "text": result.Answer})
	}
	for _, request := range result.Requests {
		if !slices.ContainsFunc(tools, func(tool object) bool { return tool["name"] == request.Tool }) {
			return nil, errors.New("Unknown tool.")
		}
		block, err := toolUse("", request.Tool, request.Input)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}
