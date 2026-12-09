//go:build darwin && cgo

package main

/*
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>

typedef void (*PickerCompletion)(uintptr_t, const char *);
typedef void (*PickWorkspace)(const char *, uintptr_t, PickerCompletion);

static inline PickWorkspace loadPicker(const char *path) {
	void *library = dlopen(path, RTLD_NOW | RTLD_LOCAL);
	if (!library) return NULL;
	PickWorkspace pick = (PickWorkspace)dlsym(library, "runway_pick_workspace");
	if (!pick) dlclose(library);
	// The function and AppKit classes stay loaded for the life of the process.
	return pick;
}

extern void runwayWorkspacePicked(uintptr_t token, char *selection);
static inline void finishPicker(uintptr_t token, const char *selection) {
	runwayWorkspacePicked(token, (char *)selection);
}

static inline void showPicker(PickWorkspace pick, const char *payload, uintptr_t token) {
	pick(payload, token, finishPicker);
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime/cgo"
	"unsafe"
)

// WorkspacePicker is the only Go binding exposed to the panel.
type WorkspacePicker struct {
	pick C.PickWorkspace
}

type WorkspacePickerRequest struct {
	Current    string               `json:"current"`
	Workspaces []WorkspacePickerRow `json:"workspaces"`
}

type WorkspacePickerRow struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Group       string `json:"group"`
	Icon        string `json:"icon"`
	Keywords    string `json:"keywords"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
}

func desktopPickerBindings() []interface{} {
	executable, err := os.Executable()
	if err != nil {
		return nil
	}
	bin := filepath.Dir(executable)
	contents := filepath.Dir(bin)
	if filepath.Base(bin) != "MacOS" || filepath.Base(contents) != "Contents" {
		return nil
	}
	path := C.CString(filepath.Join(contents, "Frameworks", "libRunwayDesktop.dylib"))
	defer C.free(unsafe.Pointer(path))
	pick := C.loadPicker(path)
	if pick == nil {
		return nil
	}
	return []interface{}{&WorkspacePicker{pick: pick}}
}

func (p *WorkspacePicker) Choose(request WorkspacePickerRequest) (string, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	payload := C.CString(string(data))
	defer C.free(unsafe.Pointer(payload))

	done := make(chan pickerResult, 1)
	token := cgo.NewHandle(done)
	defer token.Delete()
	C.showPicker(p.pick, payload, C.uintptr_t(token))
	result := <-done
	return result.id, result.err
}

type pickerResult struct {
	id  string
	err error
}

//export runwayWorkspacePicked
func runwayWorkspacePicked(token C.uintptr_t, selection *C.char) {
	var result pickerResult
	if selection == nil {
		result.err = errors.New("the native workspace picker could not be presented")
	} else {
		result.id = C.GoString(selection)
	}
	cgo.Handle(token).Value().(chan pickerResult) <- result
}
