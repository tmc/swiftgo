package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swiftinterface"
)

type censusInput struct {
	Name          string `json:"name"`
	Module        string `json:"module"`
	Interface     string `json:"interface"`
	Library       string `json:"library"`
	ExpectedTotal int    `json:"expected_total,omitempty"`
	// MinimumMacOS is the target the census counts against. Empty means
	// the interface's own minimum, which is the only target every
	// declaration in it is guaranteed to have been written for; the value
	// used is published in the report either way.
	MinimumMacOS string `json:"minimum_macos,omitempty"`
}

type censusConfig struct {
	Inputs []censusInput `json:"inputs"`
}

type censusToolchain struct {
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Swift   string `json:"swift"`
	MacOS   string `json:"macos"`
	SDKPath string `json:"sdk_path"`
}

// censusHeader is what the interface says about itself, published so that a
// count is read against the file that produced it. Generation is the reason
// the header would refuse generation, or empty when it would not: an interface
// swiftgo cannot bind is still an interface swiftgo can count.
type censusHeader struct {
	Compiler         string `json:"compiler"`
	Target           string `json:"target"`
	Module           string `json:"module"`
	LibraryEvolution bool   `json:"library_evolution"`
	MinimumMacOS     string `json:"minimum_macos"`
	Generation       string `json:"generation_refusal,omitempty"`
}

type censusResult struct {
	Name          string         `json:"name"`
	Module        string         `json:"module"`
	Interface     string         `json:"interface"`
	Library       string         `json:"library"`
	Header        censusHeader   `json:"header"`
	Total         int            `json:"total"`
	Accepted      []string       `json:"accepted"`
	Refused       int            `json:"refused"`
	RefusalReason map[string]int `json:"refusal_reasons"`
}

type censusReport struct {
	Toolchain censusToolchain `json:"toolchain"`
	Inputs    []censusResult  `json:"inputs"`
}

func census(args []string) error {
	if len(args) != 4 || args[0] != "-config" || args[2] != "-o" {
		return fmt.Errorf("usage: swiftgo census -config path -o report.json")
	}
	configPath, reportPath := args[1], args[3]
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("read census config: %w", err)
	}
	var config censusConfig
	if err := decodeJSON(data, &config); err != nil {
		return fmt.Errorf("decode census config: %w", err)
	}
	if len(config.Inputs) == 0 {
		return fmt.Errorf("census config has no inputs")
	}
	seen := make(map[string]bool, len(config.Inputs))
	report := censusReport{Toolchain: currentToolchain()}
	for _, input := range config.Inputs {
		if input.Name == "" || input.Module == "" || input.Interface == "" || input.Library == "" {
			return fmt.Errorf("census input has an empty name, module, interface, or library")
		}
		if seen[input.Name] {
			return fmt.Errorf("duplicate census input %q", input.Name)
		}
		seen[input.Name] = true
		result, err := runCensus(input)
		if err != nil {
			return err
		}
		report.Inputs = append(report.Inputs, result)
	}
	sort.Slice(report.Inputs, func(i, j int) bool { return report.Inputs[i].Name < report.Inputs[j].Name })
	out, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal census report: %w", err)
	}
	if err := os.WriteFile(reportPath, append(out, '\n'), 0o644); err != nil {
		return fmt.Errorf("write census report: %w", err)
	}
	return nil
}

func runCensus(input censusInput) (censusResult, error) {
	f, err := classify(input.Interface, input.Module, nil)
	if err != nil {
		return censusResult{}, err
	}
	// A census counts what an interface declares. Whether swiftgo could
	// generate against it is recorded rather than enforced, so that a
	// framework built for a target swiftgo does not implement still
	// publishes its denominator instead of a single error.
	header := censusHeader{
		Compiler: f.Header.CompilerVersion, Target: f.Header.Target,
		Module: f.Header.Module, LibraryEvolution: f.Header.LibraryEvolution,
	}
	if err := f.Header.Validate(swiftgen.Requirements(input.Module)); err != nil {
		header.Generation = err.Error()
	}
	target := input.MinimumMacOS
	if target == "" {
		target = f.Header.MinimumOS
	}
	if target == "" {
		return censusResult{}, fmt.Errorf("%s: no minimum macOS target and the interface header names none", input.Name)
	}
	header.MinimumMacOS = target
	counting := swiftinterface.Requirements{Module: input.Module}
	probe, err := swiftgen.ProbeImage(input.Library)
	if err != nil {
		return censusResult{}, err
	}
	g := swiftgen.Generator{
		Module: input.Module, Library: input.Library,
		Header: f.Header, Require: &counting, MinimumMacOS: target,
		Decls: f.Decls, Probe: probe,
	}
	res, err := g.Generate()
	if err != nil {
		return censusResult{}, fmt.Errorf("generate %s census: %w", input.Name, err)
	}
	result := censusResult{
		Name: input.Name, Module: input.Module, Interface: input.Interface,
		Library: input.Library, Header: header, Total: len(f.Decls), Accepted: make([]string, 0), Refused: len(res.Refused),
		RefusalReason: make(map[string]int),
	}
	for _, accepted := range res.Accepted {
		result.Accepted = append(result.Accepted, accepted.Identity)
	}
	for _, refusal := range res.Refused {
		if strings.TrimSpace(refusal.Reason) == "" {
			return censusResult{}, fmt.Errorf("%s census has unnamed refusal at index %d", input.Name, refusal.Index)
		}
		result.RefusalReason[refusal.Reason]++
	}
	if len(result.Accepted)+result.Refused != result.Total {
		return censusResult{}, fmt.Errorf("%s census accounting: %d accepted + %d refused != %d total", input.Name, len(result.Accepted), result.Refused, result.Total)
	}
	if err := validateCensusTotal(input, result.Total); err != nil {
		return censusResult{}, err
	}
	sort.Strings(result.Accepted)
	return result, nil
}

func validateCensusTotal(input censusInput, total int) error {
	if input.ExpectedTotal > 0 && total != input.ExpectedTotal {
		return fmt.Errorf("%s census total: got %d, want %d", input.Name, total, input.ExpectedTotal)
	}
	return nil
}

func currentToolchain() censusToolchain {
	return censusToolchain{
		Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		Swift:   commandVersion("xcrun", "swiftc", "--version"),
		MacOS:   commandVersion("sw_vers", "-productVersion"),
		SDKPath: commandVersion("xcrun", "--sdk", "macosx", "--show-sdk-path"),
	}
}

func commandVersion(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return "unavailable: " + err.Error()
	}
	return strings.TrimSpace(string(out))
}

func decodeJSON(data []byte, dst any) error {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return fmt.Errorf("trailing data: %w", err)
	}
	return nil
}
