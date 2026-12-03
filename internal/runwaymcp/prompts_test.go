package runwaymcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestPromptClientCanDiscoverAndOpenEachWorkflow(t *testing.T) {
	// Send a complete stdio conversation without configuring a workspace backend.
	const issue = "https://github.com/rancher/rancher/issues/777"
	var in, out bytes.Buffer
	in.WriteString(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}` + "\n")
	in.WriteString(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")
	in.WriteString(`{"jsonrpc":"2.0","id":2,"method":"prompts/list","params":{"_meta":{"progressToken":"ready"}}}` + "\n")
	cases := []struct {
		name string
		args string
		want []string
	}{
		{"triage-assigned-work", `{}`, []string{"triage_my_work", `"live":true,"allMilestones":true`, "saved"}},
		{fixPrompt, `{"issueUrl":"` + issue + `/"}`, []string{"find_environment_for_fix", `"issueUrl":"` + issue + `"`, "live server digest"}},
		{"prepare-rancher-head", `{}`, []string{`{"tag":"head"}`, "get_plan", "explicit approval", "start_environment", "list_runs"}},
	}
	for i, tc := range cases {
		fmt.Fprintf(&in, `{"jsonrpc":"2.0","id":%d,"method":"prompts/get","params":{"name":%q,"arguments":%s}}`+"\n", i+3, tc.name, tc.args)
	}
	if err := Serve(t.Context(), &in, &out, nil); err != nil {
		t.Fatal(err)
	}
	replies := json.NewDecoder(&out)
	read := func() object {
		t.Helper()
		var reply struct{ Result object }
		if err := replies.Decode(&reply); err != nil || reply.Result == nil {
			t.Fatalf("missing result: %+v %v", reply, err)
		}
		return reply.Result
	}
	if _, ok := read()["capabilities"].(object)["prompts"]; !ok {
		t.Fatal("missing prompts capability")
	}
	list := read()
	if len(list["prompts"].([]any)) != len(cases) || list["nextCursor"] != nil {
		t.Fatalf("prompt list: %v", list)
	}
	for i, tc := range cases {
		def := list["prompts"].([]any)[i].(object)
		if def["name"] != tc.name || def["title"] == "" || def["description"] == "" || def["message"] != nil {
			t.Fatalf("prompt metadata: %v", def)
		}
		if tc.name == fixPrompt {
			arg := def["arguments"].([]any)[0].(object)
			if arg["name"] != "issueUrl" || arg["required"] != true {
				t.Fatalf("issue argument: %v", arg)
			}
		}
		message := read()["messages"].([]any)[0].(object)
		content := message["content"].(object)
		if message["role"] != "user" || content["type"] != "text" {
			t.Fatalf("prompt message: %v", message)
		}
		for _, phrase := range tc.want {
			if !strings.Contains(content["text"].(string), phrase) {
				t.Errorf("%s missing %q", tc.name, phrase)
			}
		}
	}
}

func TestInvalidPromptRequests(t *testing.T) {
	for _, line := range []string{
		`"method":"prompts/list","params":{"cursor":"unknown"}`,
		`"method":"prompts/get","params":{"name":"missing"}`,
		`"method":"prompts/get","params":{"name":"prepare-rancher-head","arguments":{"tag":"2.16-head"}}`,
		`"method":"prompts/get","params":{"name":"find-environment-for-fix"}`,
		`"method":"prompts/get","params":{"name":"find-environment-for-fix","arguments":{"issueUrl":42}}`,
		`"method":"prompts/get","params":{"name":"find-environment-for-fix","arguments":{"issueUrl":"https://github.com/rancher/rancher/pull/7"}}`,
		`"method":"prompts/get","params":{"name":"find-environment-for-fix","arguments":{"issueUrl":"https://github.com/rancher/rancher/issues/7?comment=1"}}`,
		`"method":"prompts/get","params":{"name":"find-environment-for-fix","arguments":{"issueUrl":"https://github.com/rancher/rancher/issues/7","tag":"head"}}`,
	} {
		in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,` + line + "}\n")
		var out bytes.Buffer
		if err := Serve(t.Context(), in, &out, nil); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), `"code":-32602`) {
			t.Errorf("expected invalid params for %s, got %s", line, out.String())
		}
	}
}
