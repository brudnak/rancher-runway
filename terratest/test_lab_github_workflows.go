package test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type testLabWorkflow struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	State string `json:"state"`
}

type testLabWorkflowInput struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
}

type testLabWorkflowReview struct {
	Branch string                 `json:"branch"`
	Manual bool                   `json:"manual"`
	Inputs []testLabWorkflowInput `json:"inputs"`
	State  string                 `json:"state"`
}

func (s *testLabService) reviewGitHubWorkflow(ctx context.Context, repo testLabRepo, id string) (testLabWorkflowReview, error) {
	result := testLabWorkflowReview{Branch: repo.DefaultBranch}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n < 1 {
		return result, errors.New("choose a workflow from this repository")
	}
	var workflow testLabWorkflow
	if err := s.githubAPI(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/actions/workflows/%d", repo.FullName, n), nil, &workflow); err != nil {
		return result, workflowReadError(err, "Actions")
	}
	if workflow.ID != n {
		return result, errors.New("GitHub returned a different workflow; refresh the list")
	}
	result.State = workflow.State
	if workflow.State != "active" {
		return result, nil
	}
	extension := strings.ToLower(path.Ext(workflow.Path))
	if path.Dir(workflow.Path) != ".github/workflows" || (extension != ".yml" && extension != ".yaml") {
		return result, errors.New("open this GitHub-managed workflow on GitHub to inspect its triggers")
	}
	if repo.DefaultBranch == "" {
		return result, errors.New("the repository has no default branch yet")
	}
	var contents struct {
		Type     string `json:"type"`
		Path     string `json:"path"`
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	endpoint := "/repos/" + repo.FullName + "/contents/.github/workflows/" + url.PathEscape(path.Base(workflow.Path)) + "?ref=" + url.QueryEscape(repo.DefaultBranch)
	if err := s.githubAPI(ctx, http.MethodGet, endpoint, nil, &contents); err != nil {
		return result, workflowReadError(err, "Contents")
	}
	if contents.Type != "file" || contents.Path != workflow.Path || contents.Encoding != "base64" {
		return result, errors.New("workflow source unavailable; open it on GitHub")
	}
	source, err := base64.StdEncoding.DecodeString(contents.Content)
	if err != nil || len(source) > 1<<20 {
		return result, errors.New("workflow source could not be read; open it on GitHub")
	}
	var plan struct {
		On yaml.Node `yaml:"on"`
	}
	if err := yaml.Unmarshal(source, &plan); err != nil {
		return result, errors.New("workflow YAML could not be read; inspect it on GitHub")
	}
	on := workflowNode(&plan.On)
	switch on.Kind {
	case yaml.ScalarNode:
		result.Manual = on.Value == "workflow_dispatch"
	case yaml.SequenceNode:
		for _, trigger := range on.Content {
			if workflowNode(trigger).Value == "workflow_dispatch" {
				result.Manual = true
				break
			}
		}
	case yaml.MappingNode:
		for i := 0; i < len(on.Content); i += 2 {
			if workflowNode(on.Content[i]).Value != "workflow_dispatch" {
				continue
			}
			result.Manual = true
			var options struct {
				Inputs map[string]struct {
					Required bool `yaml:"required"`
				} `yaml:"inputs"`
			}
			if err := on.Content[i+1].Decode(&options); err != nil {
				return result, errors.New("workflow inputs could not be read; inspect them on GitHub")
			}
			for input, spec := range options.Inputs {
				result.Inputs = append(result.Inputs, testLabWorkflowInput{Name: input, Required: spec.Required})
			}
			sort.Slice(result.Inputs, func(i, j int) bool { return result.Inputs[i].Name < result.Inputs[j].Name })
			break
		}
	}
	return result, nil
}

func workflowNode(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		return node.Alias
	}
	return node
}

func workflowReadError(err error, permission string) error {
	var response *testLabGitHubError
	if errors.As(err, &response) && (response.Code == http.StatusForbidden || response.Code == http.StatusNotFound) {
		return fmt.Errorf("%w If the repository is accessible, have the App maintainer request %s read permission and the installation owner approve it. Then retry", err, permission)
	}
	return err
}
