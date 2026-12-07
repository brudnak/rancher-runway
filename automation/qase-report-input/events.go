package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

type rawEvent struct {
	Time    string          `json:"Time"`
	Action  string          `json:"Action"`
	Package string          `json:"Package"`
	Test    string          `json:"Test"`
	Elapsed json.RawMessage `json:"Elapsed"`
}

type resultEvent struct {
	Time    string      `json:"Time"`
	Action  string      `json:"Action"`
	Package string      `json:"Package"`
	Test    string      `json:"Test"`
	Elapsed json.Number `json:"Elapsed,omitempty"`
}

func readAndSanitizeEvents(path string) ([]resultEvent, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var events []resultEvent
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), maxJSONLineSize)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			return nil, fmt.Errorf("line %d is empty", lineNumber)
		}
		if err := rejectDuplicateJSONKeys(line); err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNumber, err)
		}
		var raw rawEvent
		if err := json.Unmarshal(line, &raw); err != nil {
			return nil, fmt.Errorf("line %d: decode event: %w", lineNumber, err)
		}
		switch raw.Action {
		case "build-fail":
			return nil, fmt.Errorf("line %d contains a failed build event", lineNumber)
		case "fail":
			return nil, fmt.Errorf("line %d contains a failed test event", lineNumber)
		case "run", "pass", "skip":
			if !strings.Contains(raw.Test, "/") {
				continue
			}
			event, err := sanitizeRawEvent(raw)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNumber, err)
			}
			events = append(events, event)
		case "start", "output", "pause", "cont", "bench", "build-output":
			// Go interleaves build diagnostics with test events. Only test results go to Qase.
		default:
			return nil, fmt.Errorf("line %d has unknown test action %q", lineNumber, raw.Action)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan events: %w", err)
	}
	return events, nil
}

func sanitizeRawEvent(raw rawEvent) (resultEvent, error) {
	event := resultEvent{
		Time:    raw.Time,
		Action:  raw.Action,
		Package: raw.Package,
		Test:    raw.Test,
	}
	if err := validateResultIdentity(event); err != nil {
		return resultEvent{}, err
	}
	if event.Time == "" {
		return resultEvent{}, errors.New("event Time is empty")
	}
	if _, err := time.Parse(time.RFC3339Nano, event.Time); err != nil {
		return resultEvent{}, fmt.Errorf("invalid event Time: %w", err)
	}
	if len(raw.Elapsed) != 0 && !bytes.Equal(bytes.TrimSpace(raw.Elapsed), []byte("null")) {
		if event.Action == "run" {
			return resultEvent{}, errors.New("run event contains Elapsed")
		}
		elapsed, err := parseElapsed(raw.Elapsed)
		if err != nil {
			return resultEvent{}, err
		}
		event.Elapsed = elapsed
	} else if event.Action != "run" {
		return resultEvent{}, errors.New("terminal event has no Elapsed value")
	}
	return event, nil
}

func parseElapsed(raw json.RawMessage) (json.Number, error) {
	text := string(bytes.TrimSpace(raw))
	if text == "" || strings.HasPrefix(text, `"`) {
		return "", errors.New("Elapsed must be a JSON number")
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return "", fmt.Errorf("invalid Elapsed value %q", text)
	}
	return json.Number(text), nil
}

func marshalEvents(events []resultEvent) ([]byte, error) {
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	for _, event := range events {
		if err := encoder.Encode(event); err != nil {
			return nil, fmt.Errorf("marshal result event: %w", err)
		}
	}
	return output.Bytes(), nil
}

func decodeSanitizedEvents(data []byte) ([]resultEvent, error) {
	var events []resultEvent
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 64<<10), maxJSONLineSize)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			return nil, fmt.Errorf("results line %d is empty", lineNumber)
		}
		var event resultEvent
		if err := strictUnmarshalObject(line, &event); err != nil {
			return nil, fmt.Errorf("results line %d: %w", lineNumber, err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(line, &fields); err != nil {
			return nil, fmt.Errorf("results line %d: decode fields: %w", lineNumber, err)
		}
		if event.Action != "run" && event.Action != "pass" && event.Action != "skip" {
			return nil, fmt.Errorf("results line %d has forbidden action %q", lineNumber, event.Action)
		}
		if err := validateResultIdentity(event); err != nil {
			return nil, fmt.Errorf("results line %d: %w", lineNumber, err)
		}
		if event.Time == "" {
			return nil, fmt.Errorf("results line %d has empty Time", lineNumber)
		}
		if _, err := time.Parse(time.RFC3339Nano, event.Time); err != nil {
			return nil, fmt.Errorf("results line %d has invalid Time: %w", lineNumber, err)
		}
		if event.Action == "run" {
			if _, present := fields["Elapsed"]; present {
				return nil, fmt.Errorf("results line %d run event contains Elapsed", lineNumber)
			}
		} else {
			rawElapsed, present := fields["Elapsed"]
			if !present {
				return nil, fmt.Errorf("results line %d terminal event has no Elapsed", lineNumber)
			}
			if _, err := parseElapsed(rawElapsed); err != nil {
				return nil, fmt.Errorf("results line %d: %w", lineNumber, err)
			}
		}
		events = append(events, event)
		if len(events) > maxResultEvents {
			return nil, fmt.Errorf("more than %d result events", maxResultEvents)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan results: %w", err)
	}
	return events, nil
}
