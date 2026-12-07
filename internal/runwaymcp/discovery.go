package runwaymcp

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
	"github.com/brudnak/ha-rancher-rke2/terratest/ui"
)

// Discovery describes a potential next call. It never runs a tool or guesses an
// identifier that the user still needs to supply.
func discover(query string) any {
	var catalog capabilityCatalog
	_ = json.Unmarshal([]byte(ui.RunwayCapabilitiesJSON), &catalog)
	query = strings.TrimSpace(query)
	terms := searchWords(query)
	if _, err := prbuild.ParseIssueURL(query); err == nil {
		terms = searchWords("check issue readiness")
	} else if _, err := prbuild.ParsePullRequestURL(query); err == nil {
		terms = searchWords("verify PR pull request")
	} else if imagelookup.ReadinessHeadPattern.MatchString(query) {
		terms = searchWords("search recent Rancher builds by tag")
	}
	if generalOverview(terms) {
		query = ""
		terms = nil
	}
	var workflows, areas []searchHit
	areaScores := map[string]int{}
	for _, a := range catalog.Actions {
		if a.Surface != "mcp" || toolByName(a.FirstCall.Tool) == nil {
			continue
		}
		if query == "" && !a.Starter {
			continue
		}
		score := wordScore(terms, a.Keywords+" "+a.Prompt)
		if query != "" && score == 0 {
			continue
		}
		if a.FirstCall.Tool == "prepare_environment" && query != "" && !headGoal(terms) {
			continue
		}
		if strings.EqualFold(query, a.FirstCall.Tool) || strings.EqualFold(query, a.ID) {
			score += 100
		}
		row := object{"workflow": a.ID, "prompt": a.Prompt, "outcome": a.Outcome, "tools": a.Tools, "firstCall": suggestedCall(a, query)}
		workflows = append(workflows, searchHit{score, row})
		for _, id := range a.Workspaces {
			areaScores[id] = max(areaScores[id], score)
		}
	}
	for _, w := range append([]workspace{catalog.Home}, catalog.Workspaces...) {
		names := []string{}
		score := wordScore(terms, w.Label+" "+w.ID+" "+w.Keywords)
		// Prefer the workspace with a callable workflow over a workspace
		// that only mentions the same topic in its overview.
		score = max(score, 2*areaScores[w.ID], wordScore(terms, w.Description))
		for _, t := range tools {
			if t.Workspace != w.ID {
				continue
			}
			names = append(names, t.Name)
			score = max(score, wordScore(terms, t.Name))
			if strings.EqualFold(query, t.Name) {
				score += 100
			}
		}
		if query != "" && score == 0 {
			continue
		}
		row := object{"workspace": w.ID, "label": w.Label, "purpose": w.Description, "guideSection": sectionFor[w.ID], "tools": names, "guide": "runway://guide/" + guideFor[w.ID]}
		areas = append(areas, searchHit{score, row})
	}
	maxAreas, maxWorkflows := 4, 3
	if query == "" {
		maxAreas, maxWorkflows = len(areas), len(workflows)
	}
	out := object{
		"workspaces": topHits(areas, maxAreas), "workflows": topHits(workflows, maxWorkflows),
		"usage": "Use firstCall when it fits the user's goal. Ask for any missingInputs. Each workspace lists the tools available here and a guide to its desktop features.",
	}
	if t := toolByName(query); t != nil {
		out["tool"] = t.schema()
	}
	if len(areas) == 0 && len(workflows) == 0 {
		out["usage"] = "No matching Runway workflow. Omit query for the full map, or search for a workspace such as My Work, Image Lookup or Test Lab."
	}
	return out
}

func generalOverview(terms map[string]bool) bool {
	for term := range terms {
		switch term {
		case "show", "give", "here", "available", "help", "overview", "summary", "capability", "tool", "use", "workspace", "your":
		default:
			return false
		}
	}
	return true
}

type searchHit struct {
	score int
	row   object
}

func topHits(hits []searchHit, limit int) []object {
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	rows := []object{}
	for _, hit := range hits[:min(limit, len(hits))] {
		if hits[0].score >= 2 && hit.score*2 <= hits[0].score {
			break
		}
		rows = append(rows, hit.row)
	}
	return rows
}

func searchWords(s string) map[string]bool {
	out := map[string]bool{}
	s = strings.ReplaceAll(strings.ToLower(s), "clean up", "cleanup")
	for _, word := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		switch word {
		case "a", "all", "am", "an", "and", "are", "be", "can", "could", "did", "do", "does", "else", "for", "from", "how", "i", "in", "is", "it", "me", "my", "of", "on", "or", "runway", "s", "should", "that", "the", "these", "this", "to", "up", "was", "what", "when", "where", "which", "with", "would", "you":
			continue
		case "fixes", "fixed":
			word = "fix"
		case "capabilities":
			word = "capability"
		case "assignment", "assignments":
			word = "assigned"
		case "connected", "connection":
			word = "connect"
		default:
			if len(word) > 3 && !strings.HasSuffix(word, "ss") && !strings.HasSuffix(word, "us") {
				word = strings.TrimSuffix(word, "s")
			}
		}
		out[word] = true
	}
	return out
}

func wordScore(query map[string]bool, candidate string) int {
	words := searchWords(candidate)
	score := 0
	for term := range query {
		if words[term] {
			score++
		}
	}
	return score
}

func headGoal(words map[string]bool) bool {
	return !words["linode"] && !words["docker"] && !words["downstream"] && !words["hosted"] &&
		(words["spin"] || words["prepare"] || words["deploy"] || words["provision"] || words["launch"] || words["install"])
}

var versionInQuery = regexp.MustCompile(`\b[vV]?[0-9]+\.[0-9]+`)

func suggestedCall(a catalogAction, query string) object {
	t := toolByName(a.FirstCall.Tool)
	args := object{}
	for k, v := range a.FirstCall.Arguments {
		args[k] = v
	}
	if t.Name == "triage_my_work" {
		terms := searchWords(query)
		if terms["offline"] || terms["saved"] || terms["cached"] {
			args["live"] = false
		} else if strings.Contains(strings.ToLower(query), "all milestones") {
			args["allMilestones"] = true
		}
	}
	// A qualified head must never silently turn into the unversioned head.
	if t.Name == "prepare_environment" && query != "" {
		delete(args, "tag")
	}
	var issueURLs, pullURLs, headTags = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, field := range strings.Fields(query) {
		token := strings.Trim(field, ".,;:!?()[]<>\"'`")
		if _, hasIssue := t.Fields["issueUrl"]; hasIssue && strings.HasPrefix(token, "https://github.com/") {
			if issue, err := prbuild.ParseIssueURL(token); err == nil {
				issueURLs[issue.URL()] = true
			}
		}
		if t.Name == "verify_pr_build" && strings.HasPrefix(token, "https://github.com/") {
			if pr, err := prbuild.ParsePullRequestURL(token); err == nil {
				pullURLs[pr.URL()] = true
			}
		}
		if (t.Name == "prepare_environment" || t.Name == "verify_pr_build" || t.Name == "find_builds") && imagelookup.ReadinessHeadPattern.MatchString(token) {
			headTags[strings.ToLower(token)] = true
		}
	}
	if len(issueURLs) == 1 {
		for url := range issueURLs {
			args["issueUrl"] = url
		}
	}
	if len(pullURLs) == 1 {
		for url := range pullURLs {
			args["pullRequest"] = url
		}
	}
	if len(headTags) == 1 {
		for tag := range headTags {
			if tag != "head" || !versionInQuery.MatchString(query) {
				switch t.Name {
				case "find_builds":
					args["query"] = tag
				case "verify_pr_build":
					if strings.Count(tag, ".") < 2 {
						args["tag"] = tag
					}
				default:
					args["tag"] = tag
				}
			}
		}
	}
	missing := map[string]string{}
	for field, desc := range a.Input {
		if _, ok := args[field]; !ok {
			missing[field] = desc
		}
	}
	for _, field := range t.Required {
		if _, ok := args[field]; !ok && missing[field] == "" {
			missing[field] = t.Fields[field]
		}
	}
	if t.Name == "prepare_environment" && args["tag"] == nil {
		missing["tag"] = "Which Rancher head tag should Runway resolve?"
	}
	call := object{"tool": t.Name}
	if len(missing) > 0 {
		call["missingInputs"] = missing
		if len(args) != 0 {
			call["knownArguments"] = args
		}
	} else {
		call["arguments"] = args
	}
	return call
}
