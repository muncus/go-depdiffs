package main

import (
	"errors"
	"flag"
	"fmt"
	"go/types"
	"log"
	"log/slog"
	"os"
	"path"
	"strings"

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
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedSyntax | packages.NeedDeps,
		Dir:  modulePath,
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

var modFlag = flag.String("m", "", "module import path")
var oldVers = flag.String("old", "", "the current version of the module")
var newVers = flag.String("new", "", "the current version of the module")
var verbose = flag.Bool("v", false, "verbose output")
var automode = flag.Bool("auto", false, "automatically look for available updates")

const RiskLow = "low"
const RiskMedium = "medium"
const RiskHigh = "high"

type UpdateRisk struct {
	Path                string
	CurrentVersion      string
	UpdateVersion       string
	IncompatibleChanges []apidiff.Change
	Risk                string
	Error               error
}

func main() {
	flag.Parse()
	if *verbose {
		slog.SetLogLoggerLevel(slog.LevelDebug)
	}

	if *automode {
		r, err := GetAvailableUpdates(".")
		if err != nil {
			log.Fatal(err)
		}
		var updateRisks []UpdateRisk
		for _, p := range r {
			risk := UpdateRisk{
				Path:           p.Path,
				CurrentVersion: p.Version,
				UpdateVersion:  p.Update.Version,
			}
			slog.Info("update found", "pkg", p.Path, "v", p.Version, "vnew", fmt.Sprintf("%s@%s", p.Update.Path, p.Update.Version))
			// TODO: use 'go mod download'(?) to add these to the mod cache.
			newmod, err := LoadModule(p.Path, p.Update.Version)
			if errors.Is(err, ErrNotInModCache) {
				mv := fmt.Sprintf("%s@%s", p.Path, p.Update.Version)
				slog.Warn("not in modcache. downloading", "pkg", mv)
				output, err := DownloadModule(mv)
				if err != nil {
					slog.Error("error downloading module", "error", err, "output", output)
				}
				newmod, err = LoadModule(p.Path, p.Update.Version)
				_ = err
			}
			if err != nil {
				slog.Warn("failed to load new module from cache", "error", err)
				risk.Error = err
				updateRisks = append(updateRisks, risk)
				continue
			}
			oldmod, err := LoadModule(p.Path, p.Version)
			if err != nil {
				slog.Error("failed to load modle", "module", p.Path, "version", p.Version)
				risk.Error = err
				updateRisks = append(updateRisks, risk)
				continue
			}
			slog.Debug("diffing... ")
			report := apidiff.ModuleChanges(oldmod, newmod)
			for _, c := range report.Changes {
				if c.Compatible {
					continue
				}
				risk.IncompatibleChanges = append(risk.IncompatibleChanges, c)
			}

			updateRisks = append(updateRisks, risk)
		}
		for _, pu := range updateRisks {
			fmt.Printf("\n🗃️ ---- Update to %s@%s: \n", pu.Path, pu.UpdateVersion)
			if pu.Error != nil {
				fmt.Printf("    🙈 inconclusive. error loading module: %s\n", pu.Error.Error())
				// slog.Error("Failed to load", "pkg", pu.Path, "error", pu.Error)
				continue
			}
			if len(pu.IncompatibleChanges) > 0 {
				fmt.Printf("   🚩 Incompatible changes: \n")
				if *verbose {
					for _, c := range pu.IncompatibleChanges {
						fmt.Println(c.Message)
					}
				}
			} else {
				fmt.Printf("   ✅ Changes Compatible! \n")
			}
		}
		os.Exit(0)
	}

	// slog.Debug("loading old library")
	// oldModule, err := LoadModule(*modFlag, *oldVers)
	// if err != nil {
	// 	slog.Warn("error loading module from cache", "error", err)
	// }
	// slog.Debug("loading new library")
	// newModule, err := LoadModule(*modFlag, *newVers)
	// if err != nil {
	// 	log.Fatalf("error loading module from cache: %v", err)
	// }
	// slog.Debug("diffing... ")
	// report := apidiff.ModuleChanges(oldModule, newModule)

	// // TODO: jsonify these so we can do multiple modules in a single run.
	// report.TextIncompatible(os.Stdout, true)
}
