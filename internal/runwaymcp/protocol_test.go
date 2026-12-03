package runwaymcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
)

func TestCapabilityMapCoversEveryShippedWorkspace(t *testing.T) {
	rows := discover("").(object)["workspaces"].([]object)
	if len(rows) != len(guideFor) {
		t.Fatalf("got %d workspaces, expected %d", len(rows), len(guideFor))
	}
	used := map[string]bool{}
	for _, w := range rows {
		name := strings.TrimPrefix(w["guide"].(string), "runway://guide/")
		args, _ := json.Marshal(object{"guide": name, "section": w["guideSection"]})
		if _, err := Call(t.Context(), nil, "guide", args); err != nil {
			t.Fatalf("%s guide %s section %v: %v", w["label"], name, w["guideSection"], err)
		}
		for _, tool := range w["tools"].([]string) {
			if used[tool] || toolByName(tool) == nil {
				t.Fatalf("invalid tool %q", tool)
			}
			used[tool] = true
		}
	}
	if len(used) != len(tools) {
		t.Fatal("some tools are missing from discovery")
	}
}
func TestClientCanDiscoverAndCallWithoutWindow(t *testing.T) {
	in, send := io.Pipe()
	recv, out := io.Pipe()
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- Serve(context.Background(), in, out, func(ctx context.Context, name string, _ json.RawMessage) (any, error) {
			if name == "find_environment_for_fix" {
				prbuild.Notify(ctx, "Reading closing PR links…")
			}
			return object{"source": "fixture"}, nil
		})
	}()
	scan := bufio.NewScanner(recv)
	scan.Buffer(make([]byte, 8192), 2<<20)
	sendOne := func(msg string) {
		t.Helper()
		if _, err := fmt.Fprintln(send, msg); err != nil {
			t.Fatal(err)
		}
	}
	next := func() object {
		t.Helper()
		if !scan.Scan() {
			t.Fatal("missing response")
		}
		var reply object
		if err := json.Unmarshal(scan.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	request := func(msg string) object {
		t.Helper()
		sendOne(msg)
		return next()
	}
	q := request(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if q["result"].(object)["protocolVersion"] != "2025-11-25" {
		t.Fatal(q)
	}
	sendOne(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	q = request(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if len(q["result"].(object)["tools"].([]any)) != len(tools) {
		t.Fatal("tools missing")
	}
	q = request(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"my_work","arguments":{"live":true}}}`)
	if q["result"].(object)["isError"] != false || q["result"].(object)["structuredContent"].(object)["source"] != "fixture" {
		t.Fatal(q)
	}
	q = request(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"start_environment","arguments":{}}}`)
	if q["result"].(object)["isError"] != true || q["result"].(object)["structuredContent"] != nil {
		t.Fatal("invalid call allowed")
	}
	q = request(`{"jsonrpc":"2.0","id":5,"method":"resources/read","params":{"uri":"runway://overview"}}`)
	if q["error"] != nil {
		t.Fatal(q)
	}
	q = request(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"find_environment_for_fix","arguments":{"issueUrl":"https://github.com/rancher/rancher/issues/7"},"_meta":{"progressToken":"issue-7"}}}`)
	if q["method"] != "notifications/progress" || q["params"].(object)["progressToken"] != "issue-7" || q["params"].(object)["message"] != "Reading closing PR links…" {
		t.Fatalf("missing current phase: %v", q)
	}
	if q = next(); q["result"] == nil {
		t.Fatalf("expected result after progress: %v", q)
	}
	q = request(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"find_environment_for_fix","arguments":{"issueUrl":"https://github.com/rancher/rancher/issues/7"}}}`)
	if q["result"] == nil {
		t.Fatalf("unexpected progress without a token: %v", q)
	}
	q = request(`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"my_work","_meta":{"progressToken":[]}}}`)
	if q["error"].(object)["code"] != float64(-32602) {
		t.Fatalf("expected invalid progressToken error: %v", q)
	}
	send.Close()
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
	recv.Close()
	out.Close()
}

func TestStructuredResultsHonorNegotiatedVersion(t *testing.T) {
	for _, version := range []string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25"} {
		in := strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":%q}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"my_work"}}
`, version))
		var out bytes.Buffer
		err := Serve(t.Context(), in, &out, func(context.Context, string, json.RawMessage) (any, error) {
			return object{"source": "saved"}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		replies := json.NewDecoder(&out)
		var init, call struct{ Result object }
		if err := replies.Decode(&init); err != nil {
			t.Fatal(err)
		}
		if err := replies.Decode(&call); err != nil {
			t.Fatal(err)
		}
		block := call.Result["content"].([]any)[0].(object)
		_, structured := call.Result["structuredContent"]
		if block["text"] != `{"source":"saved"}` || structured != (version >= "2025-06-18") {
			t.Errorf("unexpected result for %s: %v", version, call.Result)
		}
	}
	if result := toolResult([]string{"row"}, nil, true); result["structuredContent"] != nil {
		t.Error("non-object result must use the original content block")
	}
}
