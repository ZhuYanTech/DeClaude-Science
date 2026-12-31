package models

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type object = map[string]any

func str(x any) string { s, _ := x.(string); return s }
func objects(v any) []object {
	if s, ok := v.(string); ok {
		return []object{{"type": "text", "text": s}}
	}
	var out []object
	items, _ := v.([]any)
	for _, item := range items {
		if m, ok := item.(object); ok {
			out = append(out, m)
		}
	}
	return out
}
func textBlocks(v any) string {
	var messages []string
	for _, b := range objects(v) {
		if text := str(b["text"]); text != "" {
			messages = append(messages, text)
		}
	}
	return strings.Join(messages, "\n")
}
func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }

func forward(w http.ResponseWriter, r *http.Request, p Profile, key APIKey, protocol string) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	var input object
	if err != nil || json.Unmarshal(body, &input) != nil || input["model"] != p.Model {
		return errors.New("The request does not match the selected model.")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if protocol == Anthropic {
		res, err := key.call(ctx, protocol, p.Base+strings.TrimPrefix(r.URL.Path, "/v1"), body)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(res.StatusCode)
		buf := make([]byte, 32768)
		for {
			n, err := res.Body.Read(buf)
			if n > 0 {
				if _, writeErr := w.Write(buf[:n]); writeErr != nil {
					return nil
				}
				http.NewResponseController(w).Flush()
			}
			if err != nil {
				return nil
			}
		}
	}
	if strings.HasSuffix(r.URL.Path, "/count_tokens") {
		// Chat Completions, Responses and local subscriptions have no matching
		// Anthropic token counter. Estimate locally without invoking inference.
		reply(w, 200, object{"input_tokens": (len(body) + 2) / 3})
		return nil
	}
	history, err := conversation(input, protocol == Responses)
	if err != nil {
		return err
	}
	payload, tools, err := providerInput(input, history, protocol == Responses)
	if err != nil {
		return err
	}
	var blocks []object
	usage := object{"input_tokens": 0, "output_tokens": 0}
	stop := "end_turn"
	if protocol == ChatGPT {
		blocks, err = subscriptionReply(ctx, p, history, tools)
	} else {
		endpoint := "/chat/completions"
		if protocol == Responses {
			endpoint = "/responses"
		}
		data, _ := json.Marshal(payload)
		resp, callErr := key.call(ctx, protocol, p.Base+endpoint, data)
		if callErr != nil {
			return callErr
		}
		defer resp.Body.Close()
		var output object
		if json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&output) != nil {
			return errors.New("The model returned an invalid response.")
		}
		blocks, stop, err = convertReply(output, usage)
	}
	if err != nil {
		return err
	}
	if len(blocks) == 0 {
		return errors.New("The model returned an empty response.")
	}
	for _, b := range blocks {
		if b["type"] == "tool_use" {
			stop = "tool_use"
		}
	}
	stream, _ := input["stream"].(bool)
	emit(w, p.Model, blocks, stop, usage, stream)
	return nil
}

func conversation(input object, responses bool) ([]object, error) {
	var history []object
	if text := textBlocks(input["system"]); text != "" {
		history = append(history, object{"role": "system", "content": text})
	}
	for _, msg := range objects(input["messages"]) {
		role := str(msg["role"])
		if role != "assistant" && role != "user" {
			return nil, errors.New("Unsupported message role.")
		}
		var parts, calls []object
		flush := func() {
			if len(parts) == 0 && len(calls) == 0 {
				return
			}
			row := object{"role": role}
			if len(parts) == 1 && parts[0]["text"] != nil {
				row["content"] = parts[0]["text"]
			} else if len(parts) > 0 {
				row["content"] = parts
			}
			if len(calls) > 0 {
				row["tool_calls"] = calls
			}
			history = append(history, row)
			parts, calls = nil, nil
		}
		for _, b := range objects(msg["content"]) {
			switch b["type"] {
			case "text":
				kind := "text"
				if responses {
					kind = "input_text"
					if role == "assistant" {
						kind = "output_text"
					}
				}
				parts = append(parts, object{"type": kind, "text": str(b["text"])})
			case "image", "document":
				source, _ := b["source"].(object)
				if source["type"] != "base64" {
					return nil, errors.New("Only embedded attachments are supported.")
				}
				uri := "data:" + str(source["media_type"]) + ";base64," + str(source["data"])
				if b["type"] == "document" {
					if source["media_type"] != "application/pdf" {
						return nil, errors.New("Unsupported document type.")
					}
					doc := object{"filename": "document.pdf", "file_data": uri}
					if responses {
						doc["type"] = "input_file"
						parts = append(parts, doc)
					} else {
						parts = append(parts, object{"type": "file", "file": doc})
					}
				} else if responses {
					parts = append(parts, object{"type": "input_image", "image_url": uri})
				} else {
					parts = append(parts, object{"type": "image_url", "image_url": object{"url": uri}})
				}
			case "tool_use":
				fn := object{"name": b["name"], "arguments": jsonText(b["input"])}
				if responses {
					flush()
					fn["type"] = "function_call"
					fn["call_id"] = b["id"]
					history = append(history, fn)
				} else {
					calls = append(calls, object{"id": b["id"], "type": "function", "function": fn})
				}
			case "tool_result":
				flush()
				value := textBlocks(b["content"])
				if value == "" {
					value = jsonText(b["content"])
				}
				if responses {
					history = append(history, object{"type": "function_call_output", "call_id": b["tool_use_id"], "output": value})
				} else {
					history = append(history, object{"role": "tool", "tool_call_id": b["tool_use_id"], "content": value})
				}
			}
		}
		flush()
	}
	if len(history) == 0 {
		return nil, errors.New("The request has no conversation history.")
	}
	return history, nil
}

func providerInput(input object, history []object, responses bool) (object, []object, error) {
	out := object{"model": input["model"], "stream": false}
	if responses {
		out["input"] = history
		out["store"] = false
	} else {
		out["messages"] = history
	}
	if tokens := input["max_tokens"]; tokens != nil {
		if responses {
			out["max_output_tokens"] = tokens
		} else {
			out["max_completion_tokens"] = tokens
		}
	}
	if temp := input["temperature"]; temp != nil {
		out["temperature"] = temp
	}
	var tools, encoded []object
	choice, _ := input["tool_choice"].(object)
	found := false
	for _, tool := range objects(input["tools"]) {
		if typ := str(tool["type"]); typ != "" && typ != "custom" {
			continue
		}
		name := str(tool["name"])
		if !ValidID(name) || tool["input_schema"] == nil {
			return nil, nil, errors.New("Invalid tool definition.")
		}
		fn := object{"name": name, "parameters": tool["input_schema"]}
		if d := str(tool["description"]); d != "" {
			fn["description"] = d
		}
		tools = append(tools, fn)
		found = found || name == choice["name"]
		if responses {
			fn["type"] = "function"
			encoded = append(encoded, fn)
		} else {
			encoded = append(encoded, object{"type": "function", "function": fn})
		}
	}
	if choice["type"] == "tool" && !found || choice["type"] == "any" && len(tools) == 0 {
		return nil, nil, errors.New("This model cannot call the selected tool.")
	}
	if len(tools) > 0 {
		out["tools"] = encoded
		switch choice["type"] {
		case "any":
			out["tool_choice"] = "required"
		case "none":
			out["tool_choice"] = "none"
		case "tool":
			fn := object{"type": "function"}
			if responses {
				fn["name"] = choice["name"]
			} else {
				fn["function"] = object{"name": choice["name"]}
			}
			out["tool_choice"] = fn
		}
	}
	return out, tools, nil
}

func toolUse(id, name, args string) (object, error) {
	if id == "" {
		id = "toolu_" + rand.Text()
	}
	var values object
	if !ValidID(name) || json.Unmarshal([]byte(args), &values) != nil || values == nil {
		return nil, errors.New("The model returned an invalid tool request.")
	}
	return object{"type": "tool_use", "id": id, "name": name, "input": values}, nil
}

func convertReply(out, usage object) ([]object, string, error) {
	stop := "end_turn"
	var blocks []object
	add := func(text string) {
		if text != "" {
			blocks = append(blocks, object{"type": "text", "text": text})
		}
	}
	if stats, ok := out["usage"].(object); ok {
		for _, pair := range [][2]string{{"prompt_tokens", "input_tokens"}, {"completion_tokens", "output_tokens"}, {"input_tokens", "input_tokens"}, {"output_tokens", "output_tokens"}} {
			if v, ok := stats[pair[0]].(float64); ok {
				usage[pair[1]] = v
			}
		}
	}
	if choices := objects(out["choices"]); len(choices) > 0 {
		row := choices[0]
		if row["finish_reason"] == "length" {
			stop = "max_tokens"
		}
		msg, _ := row["message"].(object)
		add(textBlocks(msg["content"]))
		for _, call := range objects(msg["tool_calls"]) {
			fn, _ := call["function"].(object)
			block, err := toolUse(str(call["id"]), str(fn["name"]), str(fn["arguments"]))
			if err != nil {
				return nil, "", err
			}
			blocks = append(blocks, block)
		}
	} else {
		if out["status"] == "incomplete" {
			stop = "max_tokens"
		}
		for _, item := range objects(out["output"]) {
			switch item["type"] {
			case "message":
				add(textBlocks(item["content"]))
			case "function_call":
				block, err := toolUse(str(item["call_id"]), str(item["name"]), str(item["arguments"]))
				if err != nil {
					return nil, "", err
				}
				blocks = append(blocks, block)
			}
		}
	}
	return blocks, stop, nil
}

func emit(w http.ResponseWriter, model string, blocks []object, stop string, usage object, stream bool) {
	msg := object{"type": "message", "id": "msg_" + rand.Text(), "model": model, "role": "assistant", "content": blocks, "stop_reason": stop, "stop_sequence": nil, "usage": usage}
	if !stream {
		reply(w, 200, msg)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	event := func(kind string, data object) {
		data["type"] = kind
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, jsonText(data))
		http.NewResponseController(w).Flush()
	}
	msg["content"], msg["stop_reason"] = []object{}, nil
	event("message_start", object{"message": msg})
	for i, b := range blocks {
		start, delta := object{"type": "text", "text": ""}, object{"type": "text_delta", "text": b["text"]}
		if b["type"] == "tool_use" {
			start = object{"type": "tool_use", "id": b["id"], "name": b["name"], "input": object{}}
			delta = object{"type": "input_json_delta", "partial_json": jsonText(b["input"])}
		}
		event("content_block_start", object{"index": i, "content_block": start})
		event("content_block_delta", object{"index": i, "delta": delta})
		event("content_block_stop", object{"index": i})
	}
	event("message_delta", object{"delta": object{"stop_reason": stop, "stop_sequence": nil}, "usage": usage})
	event("message_stop", object{})
}
