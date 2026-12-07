package runwaymcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
)

type Caller func(context.Context, string, json.RawMessage) (any, error)
type request struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

const instructions = "For a workspace overview, use connection_status. Summarize its local lifecycle activity, saved AWS estimates, AWS and Linode cleanup, and QA workflows. Only use list_runs for recorded run history. For current assignments and next steps, start with triage_my_work with live=true. For a specific issue, use find_environment_for_fix to check proven builds and running environments. For the latest unversioned Rancher head, prepare_environment accepts tag=head. Show the resolved get_plan result and wait for explicit user approval before start_environment. Use discover to find other tools by goal, and guide to read a workflow. Issue URLs and run IDs can be reused across conversations."

func Serve(parent context.Context, in io.Reader, out io.Writer, call Caller) error {
	ctx, stop := context.WithCancel(parent)
	var jobs sync.WaitGroup
	defer func() { stop(); jobs.Wait() }()
	var writes, mu sync.Mutex
	running := map[string]context.CancelFunc{}
	initialized := false
	ready := false
	var protocolVersion string
	send := func(msg object) {
		writes.Lock()
		defer writes.Unlock()
		_ = json.NewEncoder(out).Encode(msg)
	}
	reply := func(id json.RawMessage, result any, code int, message string) {
		if id == nil {
			id = json.RawMessage("null")
		}
		msg := object{"jsonrpc": "2.0", "id": id}
		if code != 0 {
			msg["error"] = object{"code": code, "message": message}
		} else {
			msg["result"] = result
		}
		send(msg)
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		var q request
		if !json.Valid(scanner.Bytes()) {
			reply(nil, nil, -32700, "Parse error")
			continue
		}
		if json.Unmarshal(scanner.Bytes(), &q) != nil || q.Version != "2.0" || q.Method == "" {
			reply(nil, nil, -32600, "Invalid request")
			continue
		}
		if q.ID == nil {
			switch q.Method {
			case "notifications/initialized":
				ready = initialized
			case "notifications/cancelled":
				var p struct {
					RequestID json.RawMessage `json:"requestId"`
				}
				_ = json.Unmarshal(q.Params, &p)
				mu.Lock()
				if cancel := running[string(p.RequestID)]; cancel != nil {
					cancel()
				}
				mu.Unlock()
			}
			continue
		}
		if q.Method == "ping" {
			reply(q.ID, object{}, 0, "")
			continue
		}
		if q.Method == "initialize" {
			var p struct{ ProtocolVersion string }
			if initialized || json.Unmarshal(q.Params, &p) != nil || p.ProtocolVersion == "" {
				reply(q.ID, nil, -32602, "Invalid initialization")
				continue
			}
			v := p.ProtocolVersion
			switch v {
			case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
			default:
				v = "2025-11-25"
			}
			initialized = true
			protocolVersion = v
			reply(q.ID, object{"protocolVersion": v, "serverInfo": object{"name": "rancher-runway", "version": buildinfo.Current().Version}, "capabilities": object{"tools": object{}, "resources": object{}, "prompts": object{}}, "instructions": instructions}, 0, "")
			continue
		}
		if !ready {
			reply(q.ID, nil, -32002, "Initialize Runway first")
			continue
		}
		switch q.Method {
		case "prompts/list":
			var p struct{ Cursor string }
			if len(q.Params) > 0 && (json.Unmarshal(q.Params, &p) != nil || p.Cursor != "") {
				reply(q.ID, nil, -32602, "Invalid prompt cursor")
				continue
			}
			reply(q.ID, object{"prompts": prompts}, 0, "")
		case "prompts/get":
			prompt, err := getPrompt(q.Params)
			if err != nil {
				reply(q.ID, nil, -32602, err.Error())
				continue
			}
			reply(q.ID, prompt, 0, "")
		case "tools/list":
			list, _ := ToolSchemas("")
			reply(q.ID, object{"tools": list}, 0, "")
		case "resources/templates/list":
			reply(q.ID, object{"resourceTemplates": []object{}}, 0, "")
		case "resources/list":
			reply(q.ID, object{"resources": resources()}, 0, "")
		case "resources/read":
			var p struct{ URI string }
			_ = json.Unmarshal(q.Params, &p)
			r, e := readResource(p.URI)
			if e != nil {
				reply(q.ID, nil, -32002, e.Error())
			} else {
				reply(q.ID, object{"contents": []object{r}}, 0, "")
			}
		case "tools/call":
			var p struct {
				Name      string
				Arguments json.RawMessage
				Meta      struct {
					ProgressToken json.RawMessage `json:"progressToken"`
				} `json:"_meta"`
			}
			if json.Unmarshal(q.Params, &p) != nil || toolByName(p.Name) == nil {
				reply(q.ID, nil, -32602, "Unknown Runway tool")
				continue
			}
			if !validProgressToken(p.Meta.ProgressToken) {
				reply(q.ID, nil, -32602, "progressToken must be a string or integer")
				continue
			}
			mu.Lock()
			key := string(q.ID)
			if running[key] != nil || len(running) >= 12 {
				mu.Unlock()
				reply(q.ID, nil, -32000, "Duplicate or too many active requests")
				continue
			}
			job, cancel := context.WithCancel(ctx)
			running[key] = cancel
			mu.Unlock()
			jobs.Add(1)
			go func() {
				defer jobs.Done()
				defer func() { mu.Lock(); delete(running, key); mu.Unlock(); cancel() }()
				progressCtx, finish := withToolProgress(job, p.Meta.ProgressToken, protocolVersion, send)
				v, e := Call(progressCtx, call, p.Name, p.Arguments)
				finish()
				reply(q.ID, toolResult(v, e, protocolVersion >= "2025-06-18"), 0, "")
			}()
		default:
			reply(q.ID, nil, -32601, "Method not found")
		}
	}
	return scanner.Err()
}

func toolResult(value any, err error, structured bool) object {
	if err == nil {
		data, encodeErr := json.Marshal(value)
		if encodeErr == nil {
			result := object{"content": []object{{"type": "text", "text": string(data)}}, "isError": false}
			if structured && data[0] == '{' {
				result["structuredContent"] = json.RawMessage(data)
			}
			return result
		}
		err = errors.New("Could not encode Runway result")
	}
	return object{"content": []object{{"type": "text", "text": err.Error()}}, "isError": true}
}

func Call(ctx context.Context, backend Caller, name string, raw json.RawMessage) (any, error) {
	t := toolByName(name)
	if t == nil {
		return nil, fmt.Errorf("unknown tool %q", name)
	}
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	var args map[string]json.RawMessage
	if json.Unmarshal(raw, &args) != nil || args == nil {
		return nil, errors.New("arguments must be an object")
	}
	for k, v := range args {
		kind, ok := t.Fields[k]
		if !ok {
			return nil, fmt.Errorf("unknown argument %q", k)
		}
		var dst any
		switch kind {
		case "integer":
			dst = new(int)
		case "boolean":
			dst = new(bool)
		default:
			dst = new(string)
		}
		if bytes.Equal(v, []byte("null")) || json.Unmarshal(v, dst) != nil {
			return nil, fmt.Errorf("invalid %s", k)
		}
	}
	for _, k := range t.Required {
		if len(args[k]) == 0 || string(args[k]) == `""` {
			return nil, fmt.Errorf("%s is required", k)
		}
	}
	switch name {
	case "connection_status":
		result, err := backend(ctx, name, raw)
		if row, ok := result.(object); err == nil && ok {
			row["starterWorkflows"] = discover("").(object)["workflows"]
		}
		return result, err
	case "discover":
		var p struct{ Query string }
		_ = json.Unmarshal(raw, &p)
		return discover(p.Query), nil
	case "guide":
		var p struct{ Guide, Section string }
		_ = json.Unmarshal(raw, &p)
		r, e := readResource("runway://guide/" + p.Guide)
		if e != nil {
			return nil, e
		}
		text := r["text"].(string)
		lines := strings.Split(text, "\n")
		var headings, body []string
		level := 0
		fence := ""
		for _, line := range lines {
			title := strings.TrimLeft(line, "#")
			n := len(line) - len(title)
			trim := strings.TrimSpace(line)
			marker := ""
			if strings.HasPrefix(trim, "```") {
				marker = "```"
			} else if strings.HasPrefix(trim, "~~~") {
				marker = "~~~"
			}
			if marker != "" {
				if fence == marker {
					fence = ""
				} else if fence == "" {
					fence = marker
				}
			}
			heading := fence == "" && n > 0 && n <= 6 && strings.HasPrefix(title, " ")
			if heading {
				headings = append(headings, strings.TrimSpace(title))
				if level > 0 && n <= level {
					break
				}
				if level == 0 && strings.EqualFold(strings.TrimSpace(title), p.Section) {
					level = n
				}
			}
			if level > 0 {
				body = append(body, line)
			}
		}
		if p.Section != "" && level == 0 {
			return nil, errors.New("unknown section; omit section to list headings")
		}
		if level > 0 {
			return object{"section": p.Section, "text": strings.Join(body, "\n")}, nil
		}
		return object{"guide": p.Guide, "sections": headings}, nil
	default:
		return backend(ctx, name, raw)
	}
}
