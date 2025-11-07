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
	"errors"
	"flag"
	"fmt"
	"go/types"
	"log"
	"log/slog"
	"os"
	"path"
	"strings"

	"github.com/muncus/go-depdiffs/risk"
	"golang.org/x/exp/apidiff"
	modlib "golang.org/x/mod/module"
	"golang.org/x/tools/go/packages"
)

var ErrNotInModCache = errors.New("module not found in modcache")

func FindGoModCache() (string, error) {
	if cache, ok := os.LookupEnv("GOMODCACHE"); ok {
		return cache, nil
	}
	if gopath, ok := os.LookupEnv("GOPATH"); ok {
		return path.Join(gopath, "pkg", "mod"), nil
	}
	homedir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return path.Join(homedir, "go", "pkg", "mod"), nil
}

// LoadModule loads the requested module version from the modcache
func LoadModule(module string, version string) (*apidiff.Module, error) {

	cacheBase, err := FindGoModCache()
	if err != nil {
		return nil, fmt.Errorf("failed to find module cache: %w", err)
	}

	escapedmodname, err := modlib.EscapePath(module)
	if err != nil {
		return nil, fmt.Errorf("failed to escape module path %s - %w", module, err)
	}
	modulePath := path.Join(cacheBase, fmt.Sprintf("%s@%s", escapedmodname, version))
	// Several Google libraries ship with a go.work file at the top of the repo,
	// but since most users only use a subset of client libraries, these fail to
	// load. So we disable GOWORK for this loading.
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedSyntax | packages.NeedDeps,
		Dir:  modulePath,
		Env:  append(os.Environ(), "GOWORK=off"),
	}
	pkgs, err := packages.Load(cfg, module)
	// Note that the more nuanced error parsing of errors.Is() does not work on
	// these, since they come from the packages Driver.
	// "listed in go.work file" indicates part of a module is present, but not all of it.
	if err != nil && strings.Contains(err.Error(), "no such file or directory") &&
		!strings.Contains(err.Error(), "listed in go.work file") {
		slog.Warn("stringparsing", "error", err.Error())
		// Not in modcache.
		return nil, ErrNotInModCache

	}
	if err != nil {
		return nil, fmt.Errorf("failed to load packages from %s: %w", modulePath, err)
	}
	// TODO: handle errors present in loaded packages.
	var typesPkgs []*types.Package
	for _, p := range pkgs {
		if strings.Contains(p.PkgPath, "/internal/") {
			slog.Debug("skipping internal package", "pkg", p.PkgPath)
			continue
		}
		// if len(p.Errors) > 0 {
		// 	log.Printf("Errors in %s: %v", p.PkgPath, p.Errors)
		// }
		typesPkgs = append(typesPkgs, p.Types)
	}
	diffmod := &apidiff.Module{
		Path:     modulePath,
		Packages: typesPkgs,
	}
	return diffmod, nil
}

var verbose = flag.Bool("v", false, "verbose output")
var riskSelector = flag.String("risk", "", "only output updates with this risk level")
var outputJson = flag.Bool("json", false, "print output in json format")

func main() {
	flag.Parse()

	if *verbose {
		slog.SetLogLoggerLevel(slog.LevelDebug)
	}

	r, err := GetAvailableUpdates(".")
	if err != nil {
		log.Fatal(err)
	}
	var updateRisks []risk.UpdateRisk
	for _, p := range r {
		r := risk.UpdateRisk{
			Path:           p.Path,
			CurrentVersion: p.Version,
			UpdateVersion:  p.Update.Version,
		}
		slog.Info("update found", "pkg", p.Path, "v", p.Version, "vnew", fmt.Sprintf("%s@%s", p.Update.Path, p.Update.Version))
		newmod, err := LoadModule(p.Path, p.Update.Version)
		if errors.Is(err, ErrNotInModCache) {
			mv := fmt.Sprintf("%s@%s", p.Path, p.Update.Version)
			slog.Warn("not in modcache. downloading", "pkg", mv)
			output, dlerr := DownloadModule(mv)
			if dlerr != nil {
				slog.Error("error downloading module", "error", err, "output", output)
				continue
			}
			newmod, err = LoadModule(p.Path, p.Update.Version)
		}
		if err != nil {
			slog.Warn("failed to load new module from cache", "error", err)
			r.Error = err
			updateRisks = append(updateRisks, r)
			continue
		}
		oldmod, err := LoadModule(p.Path, p.Version)
		if err != nil {
			slog.Error("failed to load module", "module", p.Path, "version", p.Version)
			r.Error = err
			updateRisks = append(updateRisks, r)
			continue
		}
		slog.Debug("diffing... ")
		report := apidiff.ModuleChanges(oldmod, newmod)
		for _, c := range report.Changes {
			if c.Compatible {
				continue
			}
			r.IncompatibleChanges = append(r.IncompatibleChanges, c)
		}
		// TODO: use a less naive scoring metric.
		r.Risk = risk.NaiveRisk(r)
		updateRisks = append(updateRisks, r)
	}

	for _, pu := range updateRisks {
		if *riskSelector != "" && pu.Risk != *riskSelector {
			continue
		}
		if *outputJson {
			jout, _ := json.Marshal(pu)
			fmt.Println(string(jout))
			continue
		}
		if pu.Error != nil {
			fmt.Printf("    🙈 inconclusive. error loading module: %s\n", pu.Error.Error())
			if *verbose {
				fmt.Printf(" %s\n", pu.Error)
			}
			continue
		}
		if len(pu.IncompatibleChanges) > 0 {
			fmt.Printf("🚩️ Incompatible Update to %s@%s: \n", pu.Path, pu.UpdateVersion)
			if *verbose {
				for _, c := range pu.IncompatibleChanges {
					fmt.Printf(" %s\n", c.Message)
				}
			}
		} else {
			fmt.Printf("✅ Low Risk Update: go get %s@%s\n", pu.Path, pu.UpdateVersion)
		}
	}
	os.Exit(0)
}
