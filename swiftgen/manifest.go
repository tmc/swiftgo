package swiftgen

// Generated output is a directory somebody else's build depends on, and until
// now the generator wrote it the way a script does: mkdir, then one WriteFile
// per emitted file, straight into the output directory. Three things follow
// from that shape and none of them are acceptable in output a repository
// commits. Nothing records what the output was produced against, so a package
// generated from one interface against one library is indistinguishable from
// one generated against another. Nothing records which files the generator
// owns, so a file the generator stopped emitting stays behind forever and a
// file a person put in the directory is indistinguishable from one the
// generator wrote. And a failure partway through the writes leaves the
// directory holding half of the new output and half of the old.
//
// This file is the transaction and the manifests. One JSON document beside the
// output records three things:
//
//   - compatibility: what the output was produced against — the interface and
//     its content hash, the library, the target the header names, the compiler
//     that wrote the interface, and the declaration accounting;
//   - owned output: the files the generator wrote and their content hashes,
//     which is what makes "stale" and "unowned" different words;
//   - routes: for each capability the generated package uses, the runtime
//     package the capability goes through and the Swift symbols it resolves.
//
// The document is written as part of the same transaction as the output, so
// there is no window in which the two disagree.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// ManifestName is the file the manifest is written to, beside the
	// output it describes.
	ManifestName = "swiftgen.json"

	// manifestSchema is the manifest format version. A reader that does
	// not know a version refuses the document rather than reading the
	// fields it recognizes and ignoring the ones it does not.
	//
	// Schema 2 means every generator input that changes the output is
	// recorded. That is the whole content of the version: at schema 2 a
	// field that is absent is absent because there was nothing to record,
	// so "imports": [] and no "imports" key say the same thing and both
	// are answers. At schema 1 they are not, because schema 1 grew fields
	// after it was published -- valuechains arrived in ed0c03e with no
	// bump, so cryptokit's schema 1 has the key and coreaidelegates's
	// schema 1 does not, and nothing in either document says which of
	// those is a value and which is a gap. That ambiguity is what let a
	// missing -imports be read as an SDK capability difference.
	//
	// This bit belongs to the version rather than to each field. The
	// alternative is a pointer per list, which would put "was this
	// recorded" on every field this format ever gains and rely on each one
	// remembering. Stating it once means a reader that accepts schema 2
	// has already established it.
	//
	// The guarantee is a claim about the WRITER, and no reader can check
	// it: a schema 2 manifest that should have recorded an import and did
	// not is indistinguishable from one that had none. It holds only
	// because [Generator.Write] is the sole producer of schema 2 and
	// populates every input from the generation it describes. The tooth
	// for that is on the writer; a reader tooth cannot reach it.
	manifestSchema = 2

	// stagingDir holds a generation's files until every one of them is
	// written. It lives inside the output directory so that the moves that
	// commit it are renames within one filesystem.
	stagingDir = ".swiftgen-staging"

	// journalName exists only between the first and last rename of a
	// commit. Finding one at the start of a generation means a previous
	// generation was interrupted while committing, which is the one window
	// this design cannot make atomic; the next run refuses rather than
	// writing more files into a directory nobody can describe.
	journalName = ".swiftgen-commit.json"
)

// A Manifest is the record written beside generated output.
//
// The first group of fields is what a regeneration needs: they are the
// arguments to the generator, spelled the way the command takes them.
// Compatibility is what the output was produced against, Files is the output
// the generator owns, and Routes is how each generated capability reaches
// Swift.
type Manifest struct {
	Schema       int    `json:"schema"`
	Module       string `json:"module"`
	Package      string `json:"package,omitempty"`
	MinimumMacOS string `json:"minimum_macos"`
	SDK          *SDK   `json:"sdk,omitempty"`
	Interface    string `json:"interface"`
	Library      string `json:"library"`
	// LibraryIdentity names the host-owned inputs consulted by Probe when
	// Library is a system image. A path into /System/Library is not an
	// identity: its bytes live in the dyld shared cache and may change under
	// the same path after an OS update.
	LibraryIdentity         *LibraryIdentity `json:"library_identity,omitempty"`
	SwiftFlags              []string         `json:"swiftflags,omitempty"`
	SwiftEnv                []string         `json:"swiftenv,omitempty"`
	AsyncFuncs              []string         `json:"asyncfuncs,omitempty"`
	NonFinalThrowingMethods []string         `json:"nonfinalthrows,omitempty"`
	VoidFuncs               []string         `json:"voidfuncs,omitempty"`
	IteratorTypes           []string         `json:"iterators,omitempty"`
	FailableInitializers    []string         `json:"failableinits,omitempty"`

	// Imports is the -imports list: the interfaces read for their public
	// nominal kinds, so that an extension of a type from another module
	// binds. Recorded because a regeneration without them refuses those
	// members and emits a smaller package, which reads as the interface
	// having changed.
	//
	// Each entry carries a digest and not just a path. A -imports value is
	// spelled Module=path, so recording the list "verbatim" would record a
	// location, and a location is not an identity: the same path can name
	// different bytes on two hosts, which is exactly how this package's
	// 2012-byte difference was first misread as an SDK difference.
	Imports []Import `json:"imports,omitempty"`

	// SwiftImports is [Generator.SwiftImports], the -swiftimports list.
	// These are module names rather than paths, so the values are the
	// input and there is nothing further to digest.
	SwiftImports           []string          `json:"swiftimports,omitempty"`
	SwiftReceiverFactories map[string]string `json:"swift_receiver_factories,omitempty"`

	// Selection, Substitutions and VerifySamples are file inputs. They are
	// recorded by content as well as by location because each changes the
	// generated output.
	Selection     *FileRef `json:"select,omitempty"`
	Substitutions *FileRef `json:"substitutions,omitempty"`
	VerifySamples *FileRef `json:"verify_samples,omitempty"`

	Compatibility Compatibility `json:"compatibility"`
	Files         []OwnedFile   `json:"files"`
	Routes        []Route       `json:"routes"`
}

// An SDK names the SDK a manifest's interface is resolved against. Interface
// is relative to Path when an SDK is named, so a manifest for a system
// framework survives a different Xcode location only by naming a different
// SDK, which is the honest outcome.
type SDK struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

// LibraryIdentity identifies the live system library used by generation.
// MacOSProductBuild identifies the dyld shared cache containing Library.
// SDKProductBuild identifies the SDK containing Interface.
type LibraryIdentity struct {
	MacOSProductBuild string `json:"macos_product_build"`
	SDKProductBuild   string `json:"sdk_product_build"`
}

// A FileRef names an input file by location and by content.
//
// Path is where the generation read it; SHA256 is what it read. Both are
// needed and for different failures: a missing Path means this tree is not the
// tree the manifest describes, and a Path that is present with a different
// digest means the file changed under the freeze. Recording only the path
// makes those two the same report.
type FileRef struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// An Import is one -imports entry: the module the interface belongs to, and
// the interface file itself named by location and content.
type Import struct {
	Module string `json:"module"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// A Compatibility is what one generation was produced against. Every field is
// read off the inputs, never off the host: two hosts with the same interface
// and the same library produce the same Compatibility.
type Compatibility struct {
	// Generator identifies the producer and the shape of its output.
	Generator string `json:"generator"`
	// Target is the whole triple the interface's header names.
	Target string `json:"target"`
	// FormatVersion and CompilerVersion are what the interface says
	// about the compiler that wrote it.
	FormatVersion   string `json:"format_version"`
	CompilerVersion string `json:"compiler_version"`
	// LibraryEvolution records that the module was built resiliently,
	// which is what makes its layout something a binding may depend on.
	LibraryEvolution bool `json:"library_evolution"`
	// InterfaceSHA256 is the hash of the interface file's bytes.
	InterfaceSHA256 string `json:"interface_sha256,omitempty"`
	// Declarations, Accepted and Refused are the accounting: how many
	// declarations were considered, how many were bound, how many were
	// declined. A generation that saw a different interface almost always
	// differs here even when the hash is not available to compare.
	Declarations int `json:"declarations"`
	Accepted     int `json:"accepted"`
	Refused      int `json:"refused"`
}

// An OwnedFile is one file the generator wrote.
type OwnedFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// ErrUnsafeOwnedName reports a manifest that names an owned file the generator
// would have to reach outside its output directory to touch. Ownership is what
// authorizes removal, so a name is a path the reader acts on destructively and
// is checked before it is used rather than after.
var ErrUnsafeOwnedName = errors.New("owned file name is not a plain name inside the output directory")

// checkOwnedName reports whether name is something the generator may own: a
// plain base name, with no directory separator, no parent reference and no
// absolute path.
func checkOwnedName(name string) error {
	switch {
	case name == "",
		name == "." || name == "..",
		filepath.IsAbs(name),
		strings.ContainsRune(name, '/'),
		strings.ContainsRune(name, filepath.Separator),
		filepath.Clean(name) != name,
		filepath.Base(name) != name:
		return fmt.Errorf("%s: owned file %q: %w", ManifestName, name, ErrUnsafeOwnedName)
	}
	return nil
}

// ownedPath is where an owned file lives. It repeats the containment check on
// the joined path, because the name check and the join must agree about what
// "inside dir" means and only the join can say so.
func ownedPath(dir, name string) (string, error) {
	if err := checkOwnedName(name); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if filepath.Dir(path) != filepath.Clean(dir) {
		return "", fmt.Errorf("%s: owned file %q resolves to %s, outside %s: %w", ManifestName, name, path, dir, ErrUnsafeOwnedName)
	}
	return path, nil
}

// A Route is how one generated capability reaches Swift: the runtime package
// the capability's code goes through, and the Swift symbols it resolves. A
// generated package that uses Arrays and no Dictionaries has an array route
// and no hashed route, so the routes are a description of this package rather
// than a list of everything swiftgo can do.
type Route struct {
	Capability string   `json:"capability"`
	Runtime    string   `json:"runtime"`
	Symbols    []string `json:"symbols,omitempty"`
}

// runtime import paths the routes name.
const (
	runtimeCall    = "github.com/tmc/swiftgo/swiftcall"
	runtimeRuntime = "github.com/tmc/swiftgo/swiftruntime"
	runtimeClosure = "github.com/tmc/swiftgo/swiftclosure"
	runtimeArray   = "github.com/tmc/swiftgo/swiftarray"
	runtimeHashed  = "github.com/tmc/swiftgo/swifthashed"
	runtimeString  = "github.com/tmc/swiftgo/swiftstring"
	runtimeObjC    = "github.com/tmc/swiftgo/swiftobjc"
)

// resultRoutes is the route manifest for one generation, sorted by capability
// so that regenerating an unchanged module produces an unchanged document.
func resultRoutes(res *Result) []Route {
	var calls, receivers []string
	for _, bind := range res.Bound {
		calls = append(calls, bind.Symbol)
	}
	for _, r := range res.Receivers {
		receivers = append(receivers, r.Metadata, r.Initializer)
		for _, m := range r.Methods {
			receivers = append(receivers, m.Symbol)
		}
		for _, p := range r.Properties {
			receivers = append(receivers, p.Getter)
			if p.HasSetter {
				receivers = append(receivers, p.Setter)
			}
		}
	}
	// An owned value's metadata accessor is a symbol the package resolves
	// and calls at run time, so it belongs in the route record beside the
	// receivers'. It is filed under the receiver capability because it goes
	// through the same runtime: the accessor answers metadata, the metadata
	// answers a value witness table, and the table sizes and destroys the
	// storage.
	for _, v := range res.OwnedValues {
		receivers = append(receivers, v.Metadata)
		for _, m := range v.Methods {
			receivers = append(receivers, m.Symbol)
		}
	}
	routes := []Route{{Capability: "call", Runtime: runtimeCall, Symbols: sortedUnique(calls)}}
	if len(res.Receivers) > 0 || len(res.OwnedValues) > 0 {
		routes = append(routes, Route{Capability: "receiver", Runtime: runtimeRuntime, Symbols: sortedUnique(receivers)})
	}
	if packageUsesClosure(res) {
		routes = append(routes, Route{Capability: "closure", Runtime: runtimeClosure})
	}
	if packageUsesArray(res) {
		routes = append(routes, Route{Capability: "array", Runtime: runtimeArray})
	}
	if packageUsesHashed(res) {
		routes = append(routes, Route{Capability: "hashed", Runtime: runtimeHashed})
	}
	if packageUsesString(res) {
		routes = append(routes, Route{Capability: "string", Runtime: runtimeString})
	}
	// The Objective-C adjunct, both halves. A generated package that sends a
	// message or fabricates a block links swiftobjc, and a manifest that
	// records what a regeneration needs has to say so. D2b-1 added the
	// selector route without adding this; D2b-2 records both, because the
	// import is the same one and splitting it would suggest two runtimes.
	if packageUsesObjC(res) || packageUsesBlock(res) || packageUsesDelegate(res) {
		routes = append(routes, Route{Capability: "objc", Runtime: runtimeObjC})
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].Capability < routes[j].Capability })
	return routes
}

func sortedUnique(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// Manifest describes what res is and what it was produced from. The interface
// hash is read from [Generator.Interface], which must name one: a manifest
// records what a regeneration needs, and one that cannot say what it was
// produced against is a document [ReadManifest] refuses, so [Write] refuses to
// produce it.
func (g *Generator) Manifest(res *Result) (Manifest, error) {
	if res == nil {
		return Manifest{}, errors.New("manifest: no result")
	}
	pkg := g.Package
	if pkg == "" {
		pkg = strings.ToLower(g.Module)
	}
	man := Manifest{
		Schema:                  manifestSchema,
		Module:                  g.Module,
		Package:                 pkg,
		MinimumMacOS:            g.MinimumMacOS,
		Interface:               g.Interface,
		Library:                 g.Library,
		SwiftFlags:              g.SwiftFlags,
		SwiftEnv:                g.SwiftEnv,
		AsyncFuncs:              g.AsyncFuncs,
		NonFinalThrowingMethods: g.NonFinalThrowingMethods,
		VoidFuncs:               g.VoidFuncs,
		IteratorTypes:           g.IteratorTypes,
		FailableInitializers:    g.FailableInitializers,
		SwiftImports:            g.SwiftImports,
		SwiftReceiverFactories:  g.SwiftReceiverFactories,
		Compatibility: Compatibility{
			Generator:        "swiftgen",
			Target:           g.Header.Target,
			FormatVersion:    g.Header.FormatVersion,
			CompilerVersion:  g.Header.CompilerVersion,
			LibraryEvolution: g.Header.LibraryEvolution,
			Declarations:     len(g.Decls),
			Accepted:         len(res.Accepted),
			Refused:          len(res.Refused),
		},
		Routes: resultRoutes(res),
	}
	if systemLibrary(g.Library) {
		identity, err := deriveLibraryIdentity(g.Interface)
		if err != nil {
			return Manifest{}, fmt.Errorf("manifest: identify system library: %w", err)
		}
		man.LibraryIdentity = &identity
	}
	if g.Interface != "" {
		sum, err := fileSHA256(g.Interface)
		if err != nil {
			return Manifest{}, fmt.Errorf("manifest: hash interface: %w", err)
		}
		man.Compatibility.InterfaceSHA256 = sum
	}
	// Every input that is a file is hashed here rather than by the caller,
	// so that there is one place where "recorded" means "read".
	for _, imp := range g.Imports {
		sum, err := fileSHA256(imp.Path)
		if err != nil {
			return Manifest{}, fmt.Errorf("manifest: hash import %s: %w", imp.Module, err)
		}
		man.Imports = append(man.Imports, Import{Module: imp.Module, Path: imp.Path, SHA256: sum})
	}
	for _, in := range []struct {
		path string
		what string
		dst  **FileRef
	}{
		{g.SelectionFile, "selection", &man.Selection},
		{g.SubstitutionsFile, "substitutions", &man.Substitutions},
		{g.VerifySamplesFile, "verify samples", &man.VerifySamples},
	} {
		if in.path == "" {
			continue
		}
		sum, err := fileSHA256(in.path)
		if err != nil {
			return Manifest{}, fmt.Errorf("manifest: hash %s: %w", in.what, err)
		}
		*in.dst = &FileRef{Path: in.path, SHA256: sum}
	}
	names := make([]string, 0, len(res.Files))
	for name := range res.Files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		man.Files = append(man.Files, OwnedFile{Name: name, SHA256: sumOf(res.Files[name])})
	}
	return man, nil
}

func sumOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return sumOf(data), nil
}

// writeStagedFile is the hook the atomicity gate interrupts a generation with.
// It is nil in every ordinary run; a test sets it to fail on a named file and
// reads what the output directory holds afterwards.
var writeStagedFile func(name string) error

// Write writes res into dir as one transaction, together with the manifest
// describing it.
//
// Every file is written into a staging directory first and moved into place
// only once all of them are on disk, so a generation that fails partway
// through — because an emitted file cannot be written, or because the process
// dies — leaves the previous output exactly as it was. Files the previous
// manifest owned and this generation did not emit are removed; files in dir
// that no manifest owns are left alone, because the generator did not put them
// there and cannot know what they are for.
//
// Write never emits a manifest [ReadManifest] would refuse, and never treats
// one it finds and cannot read as fatal: a directory can always be regenerated
// out of a bad state.
func (g *Generator) Write(dir string, res *Result) error {
	man, err := g.Manifest(res)
	if err != nil {
		return err
	}
	return writeManifested(dir, man, res.Files)
}

// warn is where a generation reports a previous manifest it could not read and
// therefore ignored. It is a variable so that a test reads the warning instead
// of the terminal.
var warn io.Writer = os.Stderr

func writeManifested(dir string, man Manifest, files map[string][]byte) error {
	// Nothing is written that this package's own reader would refuse.
	// Emitting such a document leaves a directory whose manifest cannot be
	// read, and every later generation would have to decide what to do
	// about it; refusing here is that decision, taken while the caller can
	// still fix its inputs.
	if err := man.validate(); err != nil {
		return fmt.Errorf("refusing to write a %s that cannot be read back: %w", ManifestName, err)
	}
	if _, err := os.Stat(filepath.Join(dir, journalName)); err == nil {
		return fmt.Errorf("%s holds %s: a previous generation was interrupted while moving its output into place, "+
			"so this directory may hold a mix of two generations; inspect it, remove %s and %s, and regenerate",
			dir, journalName, journalName, stagingDir)
	} else if !os.IsNotExist(err) {
		return err
	}

	previous, err := ReadManifest(dir)
	switch {
	case err == nil:
	case os.IsNotExist(err):
		previous = Manifest{}
	default:
		// A manifest this reader cannot understand — an older schema, a
		// hand-edited document, output from a newer generator — is
		// treated as no manifest rather than as a fatal error. It
		// describes nothing this generation can act on, so nothing is
		// claimed as owned and nothing is removed; what it must not do
		// is make the directory impossible to regenerate out of.
		fmt.Fprintf(warn, "swiftgen: ignoring unreadable %s: %v\n", filepath.Join(dir, ManifestName), err)
		previous = Manifest{}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	staging := filepath.Join(dir, stagingDir)
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	if err := os.Mkdir(staging, 0o755); err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	document, err := marshalManifest(man)
	if err != nil {
		return err
	}

	staged := make([]string, 0, len(man.Files)+1)
	for _, f := range man.Files {
		content, ok := files[f.Name]
		if !ok {
			return fmt.Errorf("manifest lists %s, which the generation did not produce", f.Name)
		}
		if err := stageFile(staging, f.Name, content); err != nil {
			return err
		}
		staged = append(staged, f.Name)
	}
	if err := stageFile(staging, ManifestName, document); err != nil {
		return err
	}
	staged = append(staged, ManifestName)

	// Everything is on disk. From here the transaction is renames within
	// one directory, and the journal names what they are so that an
	// interruption in the middle of them is found rather than inherited.
	stale := staleOwned(previous, man)
	journal, err := json.MarshalIndent(struct {
		Files []string `json:"files"`
		Stale []string `json:"stale,omitempty"`
	}{staged, stale}, "", "\t")
	if err != nil {
		return err
	}
	journalPath := filepath.Join(dir, journalName)
	if err := os.WriteFile(journalPath, append(journal, '\n'), 0o644); err != nil {
		return err
	}
	for _, name := range staged {
		if err := os.Rename(filepath.Join(staging, name), filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("commit %s: %w", name, err)
		}
	}
	for _, name := range stale {
		path, err := ownedPath(dir, name)
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove stale %s: %w", name, err)
		}
	}
	return os.Remove(journalPath)
}

// marshalManifest is the manifest's on-disk form: indented JSON with a
// trailing newline, so that a person reads it and a diff of two generations is
// a diff of what changed.
func marshalManifest(man Manifest) ([]byte, error) {
	data, err := json.MarshalIndent(man, "", "\t")
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", ManifestName, err)
	}
	return append(data, '\n'), nil
}

// stageFile writes one file into the staging directory, giving the atomicity
// gate its interruption point.
func stageFile(staging, name string, content []byte) error {
	if writeStagedFile != nil {
		if err := writeStagedFile(name); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	if err := os.WriteFile(filepath.Join(staging, name), content, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// staleOwned names the files the previous generation owned and this one does
// not. A file no manifest ever owned is not in either list and is therefore
// never removed.
func staleOwned(previous, current Manifest) []string {
	if len(previous.Files) == 0 {
		return nil
	}
	keep := make(map[string]bool, len(current.Files)+1)
	for _, f := range current.Files {
		keep[f.Name] = true
	}
	keep[ManifestName] = true
	var stale []string
	for _, f := range previous.Files {
		if !keep[f.Name] {
			stale = append(stale, f.Name)
		}
	}
	sort.Strings(stale)
	return stale
}

// ReadManifest reads the manifest beside generated output in dir. A missing
// manifest is reported with an error satisfying os.IsNotExist, so a caller can
// tell "never generated" from "generated and unreadable".
func ReadManifest(dir string) (Manifest, error) {
	var man Manifest
	data, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return man, err
	}
	if err := json.Unmarshal(data, &man); err != nil {
		return man, fmt.Errorf("decode %s: %w", ManifestName, err)
	}
	return man, man.validate()
}

func systemLibrary(path string) bool {
	path = filepath.ToSlash(filepath.Clean(path))
	return strings.HasPrefix(path, "/System/Library/")
}

func deriveLibraryIdentity(interfacePath string) (LibraryIdentity, error) {
	const sdkMarker = ".sdk/"
	path := filepath.ToSlash(filepath.Clean(interfacePath))
	i := strings.Index(path, sdkMarker)
	if i < 0 {
		return LibraryIdentity{}, fmt.Errorf("interface %s is not inside an SDK", interfacePath)
	}
	sdkRoot := filepath.FromSlash(path[:i+len(".sdk")])
	data, err := os.ReadFile(filepath.Join(sdkRoot, "System", "Library", "CoreServices", "SystemVersion.plist"))
	if err != nil {
		return LibraryIdentity{}, fmt.Errorf("read SDK SystemVersion.plist: %w", err)
	}
	sdkBuild, err := plistString(data, "ProductBuildVersion")
	if err != nil {
		return LibraryIdentity{}, fmt.Errorf("SDK product build: %w", err)
	}
	out, err := exec.Command("sw_vers", "-buildVersion").Output()
	if err != nil {
		return LibraryIdentity{}, fmt.Errorf("sw_vers -buildVersion: %w", err)
	}
	macOSBuild := strings.TrimSpace(string(out))
	if macOSBuild == "" {
		return LibraryIdentity{}, errors.New("sw_vers -buildVersion returned an empty build")
	}
	return LibraryIdentity{MacOSProductBuild: macOSBuild, SDKProductBuild: sdkBuild}, nil
}

func plistString(data []byte, key string) (string, error) {
	text := string(data)
	marker := "<key>" + key + "</key>"
	i := strings.Index(text, marker)
	if i < 0 {
		return "", fmt.Errorf("no %s key", key)
	}
	rest := text[i+len(marker):]
	start := strings.Index(rest, "<string>")
	end := strings.Index(rest, "</string>")
	if start < 0 || end < 0 || end < start+len("<string>") {
		return "", fmt.Errorf("%s has no string value", key)
	}
	value := strings.TrimSpace(rest[start+len("<string>") : end])
	if value == "" {
		return "", fmt.Errorf("%s string is empty", key)
	}
	return value, nil
}

func verifyLibraryIdentity(recorded, current LibraryIdentity) error {
	if recorded.MacOSProductBuild != current.MacOSProductBuild {
		return fmt.Errorf("system library macOS product build is %s, recorded %s: this host has a different dyld-cache library identity", current.MacOSProductBuild, recorded.MacOSProductBuild)
	}
	if recorded.SDKProductBuild != current.SDKProductBuild {
		return fmt.Errorf("system library SDK product build is %s, recorded %s: this interface belongs to a different SDK identity", current.SDKProductBuild, recorded.SDKProductBuild)
	}
	return nil
}

func (m Manifest) validate() error {
	switch {
	case m.Schema != manifestSchema:
		// The instruction is to regenerate, and it is spelled out
		// because the cheap repair is the harmful one. Editing the
		// number by hand promotes a document to a version whose whole
		// meaning is "every input is recorded" without recording any,
		// and for a package generated with -imports that asserts an
		// empty list where the real list is what reproduces the
		// committed bytes. A wrong answer under a version that claims
		// to be trustworthy is worse than the refusal it replaced.
		return fmt.Errorf("%s: schema %d, want %d. schema %d records every generator input "+
			"(imports, swiftimports, select, substitutions); regenerate this package to "+
			"write one -- do not edit the schema number, which would assert those inputs are empty",
			ManifestName, m.Schema, manifestSchema, manifestSchema)
	case m.Module == "":
		return fmt.Errorf("%s: no module", ManifestName)
	case m.Interface == "":
		return fmt.Errorf("%s: no interface", ManifestName)
	case m.Library == "":
		return fmt.Errorf("%s: no library", ManifestName)
	case systemLibrary(m.Library) && m.LibraryIdentity == nil:
		return fmt.Errorf("%s: system library %s has no library_identity: instrument broken, not a pass", ManifestName, m.Library)
	case m.LibraryIdentity != nil && (m.LibraryIdentity.MacOSProductBuild == "" || m.LibraryIdentity.SDKProductBuild == ""):
		return fmt.Errorf("%s: library_identity is incomplete: instrument broken, not a pass", ManifestName)
	case m.MinimumMacOS == "":
		return fmt.Errorf("%s: no minimum_macos", ManifestName)
	case len(m.Files) == 0:
		return fmt.Errorf("%s: no files", ManifestName)
	case len(m.Routes) == 0:
		return fmt.Errorf("%s: no routes; a generated package reaches Swift somehow, and a manifest that names no route describes nothing", ManifestName)
	}
	for _, f := range m.Files {
		if err := checkOwnedName(f.Name); err != nil {
			return err
		}
	}
	return nil
}

// FileNames are the owned files, in manifest order.
func (m Manifest) FileNames() []string {
	out := make([]string, 0, len(m.Files))
	for _, f := range m.Files {
		out = append(out, f.Name)
	}
	return out
}

// Verify reads dir back and reports every way it disagrees with the manifest.
//
// It is deliberately not a regeneration: regenerating needs the interface, the
// library and a matching toolchain, and this is the check a consumer can run
// with none of them. It answers three questions. Is every owned file present
// with the bytes the manifest recorded? Does every route the manifest declares
// still have its runtime dependency and its symbols in the output? And is the
// interface the output was produced against still the interface on disk?
//
// A missing interface file is not a failure: the manifest records the hash of
// an input this host may legitimately not have. A present one that hashes
// differently is, because then the output describes a module that changed.
func (m Manifest) Verify(dir string) error {
	if err := m.validate(); err != nil {
		return err
	}
	var problems []string
	if m.LibraryIdentity != nil {
		if _, err := os.Stat(m.InterfacePath(dir)); err == nil {
			current, err := deriveLibraryIdentity(m.InterfacePath(dir))
			if err != nil {
				problems = append(problems, fmt.Sprintf("cannot derive live library identity: %v", err))
			} else if err := verifyLibraryIdentity(*m.LibraryIdentity, current); err != nil {
				problems = append(problems, err.Error())
			}
		}
	}

	sources := make(map[string]string, len(m.Files))
	for _, f := range m.Files {
		path := filepath.Join(dir, f.Name)
		data, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s is owned output and cannot be read: %v", path, err))
			continue
		}
		if got := sumOf(data); got != f.SHA256 {
			problems = append(problems, fmt.Sprintf(
				"%s does not hash to what %s recorded (recorded %s, on disk %s): the file was edited after it was generated, or the manifest was",
				path, ManifestName, short(f.SHA256), short(got)))
		}
		sources[f.Name] = string(data)
	}

	for _, r := range m.Routes {
		if r.Runtime == "" {
			problems = append(problems, fmt.Sprintf("route %q names no runtime package, so nothing about it can be checked", r.Capability))
			continue
		}
		if !inAnySource(sources, `"`+r.Runtime+`"`) {
			problems = append(problems, fmt.Sprintf(
				"the %s route says the output goes through %s, and no owned file imports it: the route was removed from the code, or was never there",
				r.Capability, r.Runtime))
		}
		for _, sym := range r.Symbols {
			if !inAnySource(sources, sym) {
				problems = append(problems, fmt.Sprintf(
					"the %s route lists symbol %s, which no owned file resolves",
					r.Capability, sym))
			}
		}
	}

	if sum := m.Compatibility.InterfaceSHA256; sum != "" {
		iface := m.InterfacePath(dir)
		got, err := fileSHA256(iface)
		switch {
		case os.IsNotExist(err):
			// The input is not on this host. Absence is not drift.
		case err != nil:
			problems = append(problems, fmt.Sprintf("%s: %v", iface, err))
		case got != sum:
			problems = append(problems, fmt.Sprintf(
				"%s is not the interface this output was produced against (recorded %s, on disk %s): regenerate, or the bindings describe a module that has moved",
				iface, short(sum), short(got)))
		}
	}

	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, "\n"))
}

// InterfacePath resolves the manifest's interface against the SDK it names, or
// against dir when it names none and the path is relative.
func (m Manifest) InterfacePath(dir string) string {
	switch {
	case m.SDK != nil:
		return filepath.Join(m.SDK.Path, m.Interface)
	case filepath.IsAbs(m.Interface):
		return m.Interface
	default:
		return filepath.Join(dir, m.Interface)
	}
}

func inAnySource(sources map[string]string, needle string) bool {
	for _, src := range sources {
		if strings.Contains(src, needle) {
			return true
		}
	}
	return false
}

func short(sum string) string {
	if len(sum) > 12 {
		return sum[:12]
	}
	return sum
}
