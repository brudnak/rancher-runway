package runwaymcp

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
)

type promptDefinition struct {
	Name        string           `json:"name"`
	Title       string           `json:"title"`
	Description string           `json:"description"`
	Arguments   []promptArgument `json:"arguments,omitempty"`
	message     string
}

type promptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

const fixPrompt = "find-environment-for-fix"

var prompts = []promptDefinition{
	{
		Name: "triage-assigned-work", Title: "What should I test next?",
		Description: "Review my current assignments alongside Runway’s saved readiness evidence.",
		message:     `Call triage_my_work with {"live":true,"allMilestones":true} for my open assignments across this repository. Show me the issue links, what appears ready to test, and one concrete next step for each priority. State the repository and distinguish the GitHub assignment time from the saved readiness scan time. If GitHub is unavailable, call triage_my_work with {"live":false} and tell me the scope and date of that saved assignment list. Identify missing evidence as unknown. Keep this briefing read-only.`,
	},
	{
		Name: fixPrompt, Title: "Where can I test this fix?",
		Description: "Find a running Rancher with the verified fix, or identify an exact build to test.",
		Arguments:   []promptArgument{{Name: "issueUrl", Description: "Full GitHub issue URL, for example https://github.com/rancher/rancher/issues/123", Required: true}},
		message:     `Call find_environment_for_fix with {"issueUrl":"{issueUrl}"}. If a running management Rancher matches, give me its cluster and run IDs and explain how its live server digest was verified. Otherwise, show the verified server and agent pair, or tell me which evidence is missing. Include the issue link and any coverage limits. Stop after reporting what you found. I can ask you to prepare an environment if I need one.`,
	},
	{
		Name: "prepare-rancher-head", Title: "Prepare the latest Rancher head",
		Description: "Resolve unversioned head into an AWS HA plan I can review before launch.",
		message:     `Prepare one AWS HA Rancher from the latest unversioned head using my saved settings. Call prepare_environment with {"tag":"head"}, then get_plan with the returned reviewId until resolution finishes. If it fails, report the reason. Show me the resolved server and agent digests, target, region, server count and review ID. Wait for my explicit approval of that exact resolved plan before calling start_environment. After approval, use the same reviewId to start it and follow the returned run with list_runs.`,
	},
}

func getPrompt(params json.RawMessage) (object, error) {
	var request struct {
		Name      string
		Arguments map[string]string
	}
	if err := json.Unmarshal(params, &request); err != nil {
		return nil, errors.New("provide a prompt name and string arguments")
	}
	for _, prompt := range prompts {
		if prompt.Name != request.Name {
			continue
		}
		message := prompt.message
		if prompt.Name == fixPrompt {
			if len(request.Arguments) != 1 || request.Arguments["issueUrl"] == "" {
				return nil, errors.New("provide exactly one argument, issueUrl, containing the full GitHub issue URL")
			}
			issue, err := prbuild.ParseIssueURL(request.Arguments["issueUrl"])
			if err != nil {
				return nil, err
			}
			message = strings.Replace(message, "{issueUrl}", issue.URL(), 1)
		} else if len(request.Arguments) != 0 {
			return nil, errors.New("this prompt takes no arguments")
		}
		return object{"description": prompt.Description, "messages": []object{{"role": "user", "content": object{"type": "text", "text": message}}}}, nil
	}
	return nil, errors.New("unknown Runway prompt. Use prompts/list to see the available workflows")
}
