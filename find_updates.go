// Copyright 2025 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"encoding/json"
	"log"
	"log/slog"
	"os/exec"
	"time"
)

// Module is the output of `go list -m`
// taken directly from https://go.dev/ref/mod#go-list-m
type Module struct {
	Path       string       // module path
	Version    string       // module version
	Versions   []string     // available module versions
	Replace    *Module      // replaced by this module
	Time       *time.Time   // time version was created
	Update     *Module      // available update (with -u)
	Main       bool         // is this the main module?
	Indirect   bool         // module is only indirectly needed by main module
	Dir        string       // directory holding local copy of files, if any
	GoMod      string       // path to go.mod file describing module, if any
	GoVersion  string       // go version used in module
	Retracted  []string     // retraction information, if any (with -retracted or -u)
	Deprecated string       // deprecation message, if any (with -u)
	Error      *ModuleError // error loading module
}

type ModuleError struct {
	Err string // the error itself
}

func GetAvailableUpdates(modRoot string) ([]Module, error) {
	list := exec.Command("go", "list", "-m", "-u", "-json", "all")
	list.Dir = modRoot
	modpipe, _ := list.StdoutPipe()
	if err := list.Start(); err != nil {
		log.Fatal(err)
	}
	var updates = []Module{}
	decoder := json.NewDecoder(modpipe)
	for decoder.More() {
		var m Module
		err := decoder.Decode(&m)
		if err != nil {
			slog.Error("failed to decode", "error", err)
			continue
		}
		if m.Update != nil && !m.Indirect {
			// TODO: handle package name updates? e.g. github.com/bufbuild/protoyaml-go@v0.6.0
			updates = append(updates, m)
		}
	}
	return updates, nil
}

func DownloadModule(modvers string) (string, error) {
	// FIXME: obviously dangerous.
	dl := exec.Command("go", "mod", "download", modvers)
	output, err := dl.CombinedOutput()
	return string(output), err
}
