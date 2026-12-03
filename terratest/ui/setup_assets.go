package ui

import (
	"embed"
	"strings"
)

//go:embed static/setup/*.js static/interactive_setup.js
var setupScripts embed.FS

// InteractiveSetupJS keeps the standalone and embedded editors on the same
// authenticated script URL. Feature files declare behavior in one private scope.
// The entry point initializes the form state and binds the DOM once.
var InteractiveSetupJS = assembleSetupScript()

func assembleSetupScript() string {
	features, err := setupScripts.ReadDir("static/setup")
	if err != nil {
		panic(err)
	}
	var script strings.Builder
	script.WriteString("(() => {\n")
	appendSource := func(path string) {
		source, err := setupScripts.ReadFile(path)
		if err != nil {
			panic(err)
		}
		script.Write(source)
		script.WriteByte('\n')
	}
	for _, feature := range features {
		appendSource("static/setup/" + feature.Name())
	}
	appendSource("static/interactive_setup.js")
	script.WriteString("})()\n")
	return script.String()
}
