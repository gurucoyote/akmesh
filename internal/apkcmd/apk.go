// Package apkcmd is the apk subcommand: it installs packages from signed
// repositories into a tree, without C apk-tools and without the apko library
// (see internal/apkcore for the measurement that ruled the library out).
//
// The wording follows apk-tools, because an agent reads these lines:
// "(1/1) Installing name (ver)" and "OK: 43 B in 1 packages".
package apkcmd

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gurucoyote/akmesh/internal/apkcore"
	"github.com/gurucoyote/akmesh/internal/apkscript"
)

type options struct {
	root      string
	repos     []string
	allowUntr bool
	noScripts bool
	noCache   bool
	arch      string
	quiet     bool
	verbose   bool
	// all is apk's/winget's "everything" switch: "apk upgrade --all" also
	// upgrades what winget installed, "apk list --all" also lists it.
	all bool
	// keepWorld: an upgrade changes versions, not what was asked for.
	keepWorld bool
}

// Run answers "apk <subcommand>".
func Run(cmd string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintf(stderr, "%s: no subcommand; try update, add, del, info, list, search or upgrade\n", cmd)
		return 1
	}
	// Options may stand before or after the subcommand ("apk --root X add y"
	// and "apk add --root X y" are both typed), so the parser collects the
	// operands and the first one names the subcommand.
	o, operands, err := parseOptions(args)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	if len(operands) == 0 {
		fmt.Fprintf(stderr, "%s: no subcommand; try update, add, del, info, list, search or upgrade\n", cmd)
		return 1
	}
	sub := operands[0]
	operands = operands[1:]
	c, code := newClient(cmd, o, stderr)
	if code != 0 {
		return code
	}
	switch sub {
	case "update":
		return update(cmd, c, o, operands, stdout, stderr)
	case "add":
		return add(cmd, c, o, operands, stdout, stderr)
	case "del", "remove":
		return del(cmd, c, o, operands, stdout, stderr)
	case "upgrade":
		return upgrade(cmd, c, o, operands, stdout, stderr)
	case "info":
		return info(cmd, o, operands, stdout, stderr)
	case "list":
		return list(cmd, c, o, operands, stdout, stderr)
	case "search":
		return search(cmd, c, o, operands, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "%s: unknown subcommand %q\n", cmd, sub)
		return 1
	}
}

func parseOptions(args []string) (options, []string, error) {
	o := options{root: os.Getenv("AKMESH_ROOT"), arch: arch()}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("option %s needs a value", a)
			}
			i++
			return args[i], nil
		}
		switch {
		case a == "-p" || a == "--root":
			v, err := next()
			if err != nil {
				return o, nil, err
			}
			o.root = v
		case strings.HasPrefix(a, "--root="):
			o.root = strings.TrimPrefix(a, "--root=")
		case a == "-X" || a == "--repository":
			v, err := next()
			if err != nil {
				return o, nil, err
			}
			o.repos = append(o.repos, v)
		case strings.HasPrefix(a, "--repository="):
			o.repos = append(o.repos, strings.TrimPrefix(a, "--repository="))
		case a == "-a" || a == "--arch":
			v, err := next()
			if err != nil {
				return o, nil, err
			}
			o.arch = v
		case a == "--allow-untrusted":
			o.allowUntr = true
		case a == "--no-scripts":
			o.noScripts = true
		case a == "--all":
			o.all = true
		case a == "--no-cache":
			o.noCache = true
		case a == "-q" || a == "--quiet":
			o.quiet = true
		case a == "-v" || a == "--verbose":
			o.verbose = true
		case a == "--no-network":
			// Nothing is fetched from a cache yet; accepted so scripts keep working.
		case a == "--":
			rest = append(rest, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(a, "-") && a != "-":
			return o, nil, fmt.Errorf("unrecognized option '%s'", a)
		default:
			rest = append(rest, a)
		}
	}
	return o, rest, nil
}

func arch() string {
	switch {
	case os.Getenv("AKMESH_APK_ARCH") != "":
		return os.Getenv("AKMESH_APK_ARCH")
	case runtime.GOARCH == "arm64":
		return "aarch64"
	default:
		return "x86_64"
	}
}

// newClient collects keys and repositories from the target root.
func newClient(cmd string, o options, stderr io.Writer) (*apkcore.Client, int) {
	keys, err := loadKeys(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return nil, 1
	}
	var repos []Repo
	for _, u := range o.repos {
		repos = append(repos, Repo{URL: u})
	}
	if len(repos) == 0 {
		repos, err = readRepos(o.root)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
			return nil, 1
		}
	}
	cache := ""
	if !o.noCache {
		cache = apkcore.CacheDir(o.root)
	}
	c := apkcore.NewClient(o.arch, keys, cache)
	for _, r := range repos {
		c.Repos = append(c.Repos, r.URL)
	}
	return c, 0
}

func loadKeys(root string) ([]*apkcore.Key, error) {
	var keys []*apkcore.Key
	for _, dir := range []string{apkcore.KeysDir(root), "/etc/apk/keys"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			k, err := apkcore.LoadKey(e.Name(), data)
			if err != nil {
				continue
			}
			keys = append(keys, k)
		}
	}
	return keys, nil
}

// readRepos reads /etc/apk/repositories inside the root.
// Repo is one line of /etc/apk/repositories: a URL and an optional channel tag.
type Repo struct {
	Tag string
	URL string
}

func readRepos(root string) ([]Repo, error) {
	data, err := os.ReadFile(apkcore.RepoFilePath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Repo
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// apk's syntax: "@tag url" or "url"; an "@tag" may also follow the url.
		var r Repo
		for field := range strings.FieldsSeq(line) {
			if after, ok := strings.CutPrefix(field, "@"); ok {
				r.Tag = after
				continue
			}
			if r.URL == "" {
				r.URL = field
			}
		}
		if r.URL == "" {
			continue
		}
		if _, ok := parseWingetLine(r.URL); ok && r.Tag != "" {
			return nil, fmt.Errorf("%s: %s: a channel (@%s) cannot be set on winget", apkcore.RepoFilePath(root), r.URL, r.Tag)
		}
		out = append(out, r)
	}
	return out, nil
}

// loadIndexes fetches every repository index and refuses unsigned ones unless
// the caller said --allow-untrusted.
// requireRepos complains only for the subcommands that really need a
// repository; info and del work on an installed tree alone.
// requireRepos returns the repositories with their channel tags: -X wins, then
// /etc/apk/repositories (which is where "@stable https://..." lives).
func requireRepos(cmd string, o options, stderr io.Writer, c *apkcore.Client) []Repo {
	repos := apkReposOnly(configuredRepos(o))
	if len(repos) == 0 && len(configuredWinget(o)) == 0 {
		fmt.Fprintf(stderr, "%s: no repositories configured (use -X or %s)\n", cmd, apkcore.RepoFilePath(o.root))
	}
	return repos
}

// configuredRepos is the raw list: -X lines if given, else the file. It keeps the
// winget lines, which requireRepos drops for fetching but the commands need to
// know about.
func configuredRepos(o options) []Repo {
	var repos []Repo
	for _, u := range o.repos {
		repos = append(repos, Repo{URL: u})
	}
	if len(repos) == 0 {
		if fromFile, err := readRepos(o.root); err == nil {
			repos = fromFile
		}
	}
	return repos
}

// configuredWinget is the winget sources from the same list, in the order they
// were written.
func configuredWinget(o options) []wingetSource {
	return wingetSourcesOf(configuredRepos(o))
}

func loadIndexes(cmd string, c *apkcore.Client, o options, repos []Repo, stderr io.Writer) ([]*apkcore.Index, int) {
	var out []*apkcore.Index
	for _, repo := range repos {
		idx, err := c.Index(repo.URL)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
			return nil, 1
		}
		if (idx.Unsigned || idx.Untrusted) && !o.allowUntr {
			fmt.Fprintf(stderr, "%s: %s: UNTRUSTED signature\n", cmd, repo.URL)
			return nil, 1
		}
		if o.verbose {
			fmt.Fprintf(stderr, "%s: %s: %d packages%s\n", cmd, repo.URL, len(idx.Packages), sigNote(idx))
		}
		idx.Tag = repo.Tag
		out = append(out, idx)
	}
	return out, 0
}

func sigNote(idx *apkcore.Index) string {
	if len(idx.Keys) > 0 {
		return " (signed by " + strings.Join(idx.Keys, ", ") + ")"
	}
	return " (unsigned)"
}

// best finds a package by name (or provides) across the indexes.
// depSpec is one dependency as it appears in an index: "libcrypto3>=3.1.0",
// "openssh-keygen=10.3_p1-r2", "!openssh-client-krb5", "so:libz.so.1" or with a
// channel tag "pkg@testing". apk accepts all of these, so we must too.
type depSpec struct {
	name     string
	op       string
	ver      string
	tag      string
	conflict bool
	by       string // who asked for it, for the error message
}

func (d depSpec) wantedBy() string {
	if d.by == "" {
		return ""
	}
	return " for " + d.by
}

// parseDep splits a dependency string. An operator is any mix of "<", ">", "="
// and "~", as apk reads it.
func parseDep(spec string) depSpec {
	d := depSpec{}
	spec, d.conflict = strings.CutPrefix(strings.TrimSpace(spec), "!")
	d.name = spec
	if i := strings.IndexAny(spec, "<>=~"); i > 0 {
		d.name = spec[:i]
		d.ver = strings.TrimLeft(spec[i:], "<>=~")
		d.op = spec[i : len(spec)-len(d.ver)]
	}
	// apk writes pkg@tag=1.0; pkg=1.0@tag is our own older reading of it.
	d.ver, d.tag, _ = strings.Cut(d.ver, "@")
	if name, tag, ok := strings.Cut(d.name, "@"); ok && name != "" {
		d.name, d.tag = name, tag
	}
	return d
}

// world is the entry as apk accepts it in /etc/apk/world.
func (d depSpec) world() string {
	if d.tag != "" {
		return d.name + "@" + d.tag + d.op + d.ver
	}
	return d.name + d.op + d.ver
}

// satisfies reports whether ver meets the constraint. An empty operator accepts
// anything, which is the common case; "><" pins a checksum, not a version.
func satisfies(ver, op, want string) bool {
	if op == "" || op == "><" || want == "" {
		return true
	}
	c := apkcore.CompareVersions(ver, want)
	return strings.Contains(op, "=") && c == 0 ||
		strings.Contains(op, ">") && c > 0 ||
		strings.Contains(op, "<") && c < 0 ||
		strings.Contains(op, "~") && apkcore.FuzzyMatch(ver, want)
}

// provides reports whether p meets d, by its own name or through a provides
// entry ("so:libcrypto.so.3=3").
func provides(p *apkcore.Package, d depSpec) bool {
	if p.Name == d.name && satisfies(p.Version, d.op, d.ver) {
		return true
	}
	for _, prov := range p.Provides {
		name, ver, _ := strings.Cut(prov, "=")
		if name != d.name {
			continue
		}
		// A provider without its own version offers the package version.
		if ver == "" {
			ver = p.Version
		}
		if satisfies(ver, d.op, d.ver) {
			return true
		}
	}
	return false
}

// pick finds the package for d. As in apk, a tagged repository serves only those
// who name its tag; everybody else sees the untagged ones. Dependencies inherit
// the tag, so a package from @testing finds its libraries there.
func pick(indexes []*apkcore.Index, d depSpec) *apkcore.Package {
	if d.tag != "" {
		if p := bestIn(indexes, d, d.tag); p != nil {
			return p
		}
	}
	return bestIn(indexes, d, "")
}

// bestIn picks the newest package that meets the constraint, first by name and
// then through provides, where the provider priority goes before the version.
func bestIn(indexes []*apkcore.Index, d depSpec, tag string) *apkcore.Package {
	var found *apkcore.Package
	better := func(p *apkcore.Package) bool {
		if found == nil {
			return true
		}
		if byName := p.Name == d.name; byName != (found.Name == d.name) {
			return byName
		}
		if p.Name != d.name && p.ProviderPrio != found.ProviderPrio {
			return p.ProviderPrio > found.ProviderPrio
		}
		return apkcore.CompareVersions(p.Version, found.Version) > 0
	}
	for _, idx := range indexes {
		if idx.Tag != tag {
			continue
		}
		for _, p := range idx.Packages {
			if provides(p, d) && better(p) {
				found = p
			}
		}
	}
	return found
}

// problems lists what does not fit in a set of packages: dependencies nobody
// provides and conflicts with a package that is there.
func problems(pkgs []*apkcore.Package) map[string]bool {
	byName := map[string][]*apkcore.Package{}
	for _, p := range pkgs {
		byName[p.Name] = append(byName[p.Name], p)
		for _, prov := range p.Provides {
			name := apkcore.EntryName(prov)
			byName[name] = append(byName[name], p)
		}
	}
	out := map[string]bool{}
	for _, p := range pkgs {
		for _, dep := range p.Depends {
			d := parseDep(dep)
			met := slices.ContainsFunc(byName[d.name], func(q *apkcore.Package) bool {
				return provides(q, d) && !(d.conflict && q.Name == p.Name)
			})
			switch {
			case d.conflict && met:
				out[fmt.Sprintf("%s must not be installed (%s conflicts with it)", dep[1:], p.Name)] = true
			case !d.conflict && !met:
				out[fmt.Sprintf("%s would be left without %s", p.Name, dep)] = true
			}
		}
	}
	return out
}

// replaceWorld puts spec in place of the existing entry for base (channel
// switch: "pkg@stable" becomes "pkg@testing").
func replaceWorld(world []string, base, spec string) []string {
	out := make([]string, 0, len(world))
	replaced := false
	for _, w := range world {
		if apkcore.EntryName(w) == base {
			if !replaced {
				out = append(out, spec)
				replaced = true
			}
			continue
		}
		out = append(out, w)
	}
	if !replaced {
		out = append(out, spec)
	}
	return out
}

// checkArch refuses a package built for another target. apk does the same; without
// it a Linux package installs into a Windows tree and the failure shows up much
// later (found 24.11.2026: arch = aarch64 was accepted on x86_64). "noarch" is
// the usual exception.
func checkArch(p *apkcore.Package, want string) error {
	if p.Arch == "" || p.Arch == "noarch" || want == "" || p.Arch == want {
		return nil
	}
	return fmt.Errorf("%s: package is for %s, this target is %s", p.FullName(), p.Arch, want)
}

// runStoredScript runs a deinstall script saved at install time, in our shell
// and with the same path rules as an install script.
func runStoredScript(root string, p *apkcore.Installed, kind string, stdout, stderr io.Writer) error {
	path := filepath.Join(apkcore.ScriptsDir(root), p.FullName()+kind)
	body, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	fmt.Fprintf(stdout, "  Executing %s%s\n", p.FullName(), kind)
	return apkscript.Run(apkscript.Script{Kind: kind, Body: body, Package: p.Name, Version: p.Version}, root, stdout, stderr)
}

// saveDeinstallScripts keeps .pre-deinstall/.post-deinstall for later, in
// /lib/apk/db/scripts of the target (see apkcore.ScriptsDir).
func saveDeinstallScripts(root string, p *apkcore.Package, scripts map[string][]byte) error {
	for _, kind := range []string{".pre-deinstall", ".post-deinstall"} {
		body, ok := scripts[kind]
		if !ok {
			continue
		}
		dir := apkcore.ScriptsDir(root)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		path := filepath.Join(dir, p.FullName()+kind)
		if err := os.WriteFile(path, body, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// worldSpec is the world entry of a package ("pkg@testing", "pkg=1.0-r0"), or its
// bare name when it is only there as a dependency.
func worldSpec(world []string, name string) string {
	for _, w := range world {
		if apkcore.EntryName(w) == name {
			return w
		}
	}
	return name
}

func update(cmd string, c *apkcore.Client, o options, args []string, stdout, stderr io.Writer) int {
	// apk update takes no packages; apk 3.0.9 ignores a path here and still
	// succeeds. We say what the path is instead of ignoring it silently, and
	// keep the exit code, so a script does not turn red for nothing.
	for _, a := range args {
		if strings.HasSuffix(a, ".apk") {
			fmt.Fprintf(stderr, "%s: %s is a local package, update does not need it (install it with apk add)\n", cmd, a)
		}
	}
	if len(o.repos) == 0 {
		if fromFile, err := readRepos(o.root); err == nil && len(fromFile) == 0 {
			// apk warns here, it does not fail; a path argument changes nothing.
			fmt.Fprintf(stderr, "%s: WARNING: no repositories configured\n", cmd)
			return 0
		}
	}
	repos := requireRepos(cmd, o, stderr, c)
	c.Fresh = true
	indexes, code := loadIndexes(cmd, c, o, repos, stderr)
	if code != 0 {
		return code
	}
	seen := map[string]bool{}
	total := 0
	for _, idx := range indexes {
		for _, p := range idx.Packages {
			total++
			seen[p.Name] = true
		}
	}
	if !o.quiet {
		for _, repo := range repos {
			fmt.Fprintf(stdout, "%s/%s/APKINDEX.tar.gz\n", strings.TrimSuffix(repo.URL, "/"), o.arch)
		}
		fmt.Fprintf(stdout, "OK: %d distinct packages available\n", len(seen))
	}
	for _, src := range configuredWinget(o) {
		if code := wingetUpdate(src, stdout, stderr); code != 0 {
			return code
		}
	}
	return 0
}

func add(cmd string, c *apkcore.Client, o options, names []string, stdout, stderr io.Writer) int {
	if len(names) == 0 {
		fmt.Fprintf(stderr, "%s: add: no packages given\n", cmd)
		return 1
	}
	// The apk repositories are asked first. Whatever they do not know is handed
	// to winget at the end, and only then does it touch the Windows machine.
	wingetRepos := configuredWinget(o)
	var handedOver []string
	var sink *[]string
	if len(wingetRepos) > 0 {
		sink = &handedOver
	}
	if code := addPackages(cmd, c, o, names, sink, stdout, stderr); code != 0 {
		return code
	}
	if len(handedOver) > 0 {
		return wingetInstall(cmd, wingetRepos, handedOver, stdout, stderr)
	}
	return 0
}

// looksLikePath reports whether a word can only be a file, never a package name:
// a separator, a leading dot or a colon (a drive letter, a stream).
func looksLikePath(s string) bool {
	return strings.ContainsAny(s, "/\\") || strings.HasPrefix(s, ".") || strings.Contains(s, ":")
}

// addPackages is apk's own side of "add": local files, indexes, dependencies,
// scripts, the database. Names that no apk repository knows are put into
// wingetFallback when it is not nil, instead of ending the command.
func addPackages(cmd string, c *apkcore.Client, o options, names []string, wingetFallback *[]string, stdout, stderr io.Writer) int {

	// "apk add ./pkg.apk": a package that lies on disk needs no repository.
	localData := map[string][]byte{}
	var local []*apkcore.Package
	var wanted, localNames []string
	for _, spec := range names {
		if strings.HasSuffix(spec, ".apk") {
			if st, err := os.Stat(spec); err == nil && !st.IsDir() {
				data, err := os.ReadFile(spec)
				if err != nil {
					fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
					return 1
				}
				keys, err := loadKeys(o.root)
				if err != nil {
					fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
					return 1
				}
				p, trusted, err := apkcore.ParsePackageFile(data, spec, keys)
				if err != nil {
					fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
					return 1
				}
				if !trusted && !o.allowUntr {
					fmt.Fprintf(stderr, "%s: %s: UNTRUSTED signature (use --allow-untrusted)\n", cmd, spec)
					return 1
				}
				if err := checkArch(p, o.arch); err != nil {
					fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
					return 1
				}
				local = append(local, p)
				localData[p.Name] = data
				continue
			}
		}
		wanted = append(wanted, spec)
	}
	repos := requireRepos(cmd, o, stderr, c)
	// A repository list may hold nothing but winget lines; then there is no index
	// to fetch, and every name goes on to winget below.
	var indexes []*apkcore.Index
	code := 0
	if len(repos) > 0 {
		indexes, code = loadIndexes(cmd, c, o, repos, stderr)
	}
	if code != 0 && len(local) == 0 {
		return code
	}
	if code != 0 {
		// A local package without repositories: only its own files, no deps from
		// a repo. The dependency check below reports what is missing.
		indexes = nil
	}
	installed, err := apkcore.ReadInstalled(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	have := map[string]bool{}
	installedVers := map[string]string{}
	var before []*apkcore.Package
	for _, p := range installed {
		have[p.Name] = true
		installedVers[p.Name] = p.Version
		before = append(before, &p.Package)
	}

	// Resolve: requested names plus their depends, dependencies first. chosen is
	// what this run installs, known before order has it, which ends cycles.
	var order, chosen []*apkcore.Package
	anyProvides := func(pkgs []*apkcore.Package, d depSpec) bool {
		return slices.ContainsFunc(pkgs, func(p *apkcore.Package) bool { return provides(p, d) })
	}
	var resolve func(d depSpec, top bool) int
	dependsOf := func(p *apkcore.Package, tag string) int {
		for _, dep := range p.Depends {
			sub := parseDep(dep)
			sub.by = p.Name
			if sub.tag == "" {
				sub.tag = tag
			}
			if code := resolve(sub, false); code != 0 {
				return code
			}
		}
		order = append(order, p)
		return 0
	}
	resolve = func(d depSpec, top bool) int {
		if d.conflict {
			return 0 // judged on the finished set below
		}
		if anyProvides(chosen, d) {
			return 0
		}
		p := pick(indexes, d)
		// An installed package is left alone unless the constraint asks for another
		// version or it was named and the repository has a newer one (that is what
		// upgrade relies on).
		if anyProvides(before, d) &&
			(!top || p == nil || !have[p.Name] || apkcore.CompareVersions(p.Version, installedVers[p.Name]) <= 0) {
			return 0
		}
		if p != nil {
			if err := checkArch(p, o.arch); err != nil {
				fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
				return 1
			}
		}
		if p == nil {
			for _, idx := range indexes {
				if idx.Tag != "" && bestIn(indexes, d, idx.Tag) != nil {
					fmt.Fprintf(stderr, "%s: %s is only in the tagged repository @%s (ask for %s@%s)\n", cmd, d.name, idx.Tag, d.name, idx.Tag)
					return 1
				}
			}
			switch {
			case d.op == "=":
				fmt.Fprintf(stderr, "%s: %s=%s (no such version)\n", cmd, d.name, d.ver)
			case d.op != "":
				fmt.Fprintf(stderr, "%s: %s (no package satisfies %s%s)%s\n", cmd, d.name, d.op, d.ver, d.wantedBy())
			case strings.HasPrefix(d.name, "so:") || strings.HasPrefix(d.name, "cmd:"):
				fmt.Fprintf(stderr, "%s: %s requires %s, which no repository provides\n", cmd, d.by, d.name)
			default:
				// Only a name can be a winget package. A path is a file that is
				// not there, and handing "./tool.apk" to winget installed nothing
				// but a German "no matching package" (measured 26.11.2026).
				if wingetFallback != nil && top && !looksLikePath(d.name) {
					*wingetFallback = append(*wingetFallback, d.name)
					return 0
				}
				fmt.Fprintf(stderr, "%s: %s (no such package)\n", cmd, d.name)
			}
			return 1
		}
		chosen = append(chosen, p)
		return dependsOf(p, d.tag)
	}
	local = slices.DeleteFunc(local, func(lp *apkcore.Package) bool {
		same := have[lp.Name] && installedVers[lp.Name] == lp.Version
		if same {
			localNames = append(localNames, lp.Name)
		}
		return same
	})
	chosen = append(chosen, local...)
	for _, lp := range local {
		localNames = append(localNames, lp.Name)
		if code := dependsOf(lp, ""); code != 0 {
			return code
		}
	}
	for _, spec := range wanted {
		d := parseDep(spec)
		d.by = "the command line"
		if code := resolve(d, true); code != 0 {
			return code
		}
	}
	// The set as a whole has to fit, with the packages that were there before. What
	// did not fit already is not this run's doing.
	after := slices.Clone(order)
	for _, p := range before {
		if !slices.ContainsFunc(order, func(q *apkcore.Package) bool { return q.Name == p.Name }) {
			after = append(after, p)
		}
	}
	known := problems(before)
	misfit := false
	for _, problem := range slices.Sorted(maps.Keys(problems(after))) {
		if !known[problem] {
			fmt.Fprintf(stderr, "%s: %s\n", cmd, problem)
			misfit = true
		}
	}
	if misfit {
		return 1
	}

	world, err := apkcore.ReadWorld(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	if !o.keepWorld {
		// A local file is recorded by package name, not by its path.
		for _, name := range localNames {
			if !slices.ContainsFunc(world, func(w string) bool { return apkcore.EntryName(w) == name }) {
				world = append(world, name)
			}
		}
		for _, spec := range wanted {
			if wingetFallback != nil && slices.Contains(*wingetFallback, parseDep(spec).name) {
				continue
			}
			// A channel switch replaces the world line, it does not add one.
			world = replaceWorld(world, apkcore.EntryName(spec), parseDep(spec).world())
		}
	}
	if len(order) == 0 {
		// Asked for by name now, even if it came as a dependency before.
		if err := apkcore.WriteWorld(o.root, world); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
			return 1
		}
		if !o.quiet && (wingetFallback == nil || len(*wingetFallback) == 0) {
			fmt.Fprintf(stdout, "OK: nothing to do\n")
		}
		return 0
	}

	var added int64
	// Triggers run at the end and only for the packages whose paths were
	// touched (acmesh-8h9j); the list of written files is what they are judged by.
	var newFiles []apkcore.InstalledFile
	failed := 0
	for i, p := range order {
		if !o.quiet {
			// apk's wording: Installing, Upgrading, Downgrading - agents read it.
			switch {
			case have[p.Name] && apkcore.CompareVersions(p.Version, installedVers[p.Name]) < 0:
				fmt.Fprintf(stdout, "(%d/%d) Downgrading %s (%s -> %s)\n", i+1, len(order), p.Name, installedVers[p.Name], p.Version)
			case have[p.Name] && apkcore.CompareVersions(p.Version, installedVers[p.Name]) > 0:
				fmt.Fprintf(stdout, "(%d/%d) Upgrading %s (%s -> %s)\n", i+1, len(order), p.Name, installedVers[p.Name], p.Version)
			default:
				fmt.Fprintf(stdout, "(%d/%d) Installing %s (%s)\n", i+1, len(order), p.Name, p.Version)
			}
		}
		data, ok := localData[p.Name]
		if !ok {
			var err error
			data, err = c.PackageData(p)
			if err != nil {
				fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
				return 1
			}
		}
		// Install scripts run through akmesh's own shell with every path mapped
		// into the target root (apkscript); --no-scripts keeps files only.
		scripts, err := apkcore.ScriptBodies(data, p)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
			return 1
		}
		// Removal happens without the package file, so its deinstall scripts are
		// stored in the tree now; apk re-downloads instead, which a tree without
		// network cannot.
		if err := saveDeinstallScripts(o.root, p, scripts); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
			return 1
		}
		// A fresh install runs the install scripts, a replacement the upgrade ones.
		installKind, doneKind := ".pre-install", ".post-install"
		if have[p.Name] {
			installKind, doneKind = ".pre-upgrade", ".post-upgrade"
		}
		if !o.noScripts {
			for _, kind := range []string{installKind} {
				if body, ok := scripts[kind]; ok {
					if err := apkscript.Run(apkscript.Script{Kind: kind, Body: body, Package: p.Name, Version: p.Version}, o.root, stdout, stderr); err != nil {
						fmt.Fprintf(stderr, "%s: %s failed: %v\n", cmd, p.FullName(), err)
						return 1
					}
				}
			}
		}
		// The package that carries our own binary must not drop a broken one
		// over the tool that repairs it: that file is written aside, checked
		// and moved into place last (acmesh-ieh3).
		expOpts := apkcore.ExtractOptions{Root: o.root, NoScripts: true, Old: map[string]string{},
			OnKept: func(name string) { fmt.Fprintf(stdout, "  Installing file to %s\n", name) }}
		for _, q := range installed {
			if q.Name == p.Name {
				for _, f := range q.Files {
					expOpts.Old[f.Path("")] = f.Hash
				}
			}
		}
		var deferred string
		ownTarget, ownDeferred := deferOwnBinary(o.root, &expOpts, &deferred)
		files, skippedDev, err := apkcore.Extract(data, p, expOpts)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
			return 1
		}
		if len(skippedDev) > 0 {
			fmt.Fprintf(stderr, "%s: %s: %d device node(s) not created (%s); that needs root and mknod\n",
				cmd, p.FullName(), len(skippedDev), strings.Join(skippedDev, " "))
		}
		// On record from here on: a script or a later package that fails must not
		// leave files behind that no package owns. Only the own binary waits for
		// its check.
		entry := &apkcore.Installed{Package: *p, Files: files}
		if deferred == "" {
			if installed, err = record(cmd, o.root, installed, entry, stderr); err != nil {
				fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
				return 1
			}
		}
		if !o.noScripts {
			if body, ok := scripts[doneKind]; ok {
				if !o.quiet {
					fmt.Fprintf(stdout, "  Executing %s%s\n", p.FullName(), doneKind)
				}
				if err := apkscript.Run(apkscript.Script{Kind: doneKind, Body: body, Package: p.Name, Version: p.Version}, o.root, stdout, stderr); err != nil {
					// The package is installed all the same; apk goes on, too.
					fmt.Fprintf(stderr, "%s: %s failed: %v\n", cmd, p.FullName(), err)
					failed = 1
				}
			}
			// A trigger belongs to its package and runs later, when another
			// package writes below its paths. The paths come from "triggers" in
			// .PKGINFO, the action from the control file .trigger - as in apk;
			// both are kept in our script directory because apk's installed
			// database has no key for them.
			if body, ok := scripts[".trigger"]; ok {
				if err := saveStoredScript(o.root, p.FullName(), ".trigger", body); err != nil {
					fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
					return 1
				}
			}
			if len(p.Triggers) > 0 {
				paths := strings.Join(p.Triggers, "\n") + "\n"
				if err := saveStoredScript(o.root, p.FullName(), ".trigger-paths", []byte(paths)); err != nil {
					fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
					return 1
				}
			}
		}
		// Only now, with every file and every script of this package done, the
		// checked copy replaces the running binary.
		if ownDeferred && deferred != "" {
			if err := installCheckedBinary(cmd, deferred, ownTarget, stdout, stderr); err != nil {
				return 1
			}
			if installed, err = record(cmd, o.root, installed, entry, stderr); err != nil {
				fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
				return 1
			}
		}
		newFiles = append(newFiles, files...)
		added += p.Installed
	}
	if !o.noScripts {
		if err := runTriggers(cmd, o, newFiles, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
			failed = 1
		}
	}
	if err := apkcore.WriteWorld(o.root, world); err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	if !o.quiet {
		fmt.Fprintf(stdout, "OK: %s in %s\n", human(added), plural(len(order), "package"))
	}
	return failed
}

// triggerPaths reads the paths a .trigger names, one per line, as apk writes
// them ("usr/share/icons/*" or a directory).
func triggerPaths(body []byte) []string {
	var out []string
	for line := range strings.SplitSeq(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

// saveStoredScript writes a script next to the deinstall scripts, so a later
// run can find it without the package file (apk keeps its triggers the same way).
func saveStoredScript(root, fullName, kind string, body []byte) error {
	dir := apkcore.ScriptsDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, fullName+kind), body, 0o755)
}

// runTriggers runs every stored .trigger whose paths cover a file this run
// wrote. apk behaves the same way: the trigger belongs to a package that is
// already installed, and a later install under its paths wakes it up.
func runTriggers(cmd string, o options, written []apkcore.InstalledFile, stdout, stderr io.Writer) error {
	if o.noScripts {
		return nil
	}
	dir := apkcore.ScriptsDir(o.root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".trigger-paths") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		paths := triggerPaths(raw)
		dirs := triggered(paths, written)
		if len(dirs) == 0 {
			continue
		}
		owner := strings.TrimSuffix(name, ".trigger-paths")
		body, err := os.ReadFile(filepath.Join(dir, owner+".trigger"))
		if err != nil {
			// Paths without an action: nothing to run (a package may name paths
			// and rely on its own scripts; apk would have no script either).
			continue
		}
		if !o.quiet {
			fmt.Fprintf(stdout, "  Executing %s.trigger\n", owner)
		}
		pkg := apkcore.EntryName(owner)
		if err := apkscript.Run(apkscript.Script{Kind: ".trigger", Body: body, Package: pkg, Args: dirs}, o.root, stdout, stderr); err != nil {
			return fmt.Errorf("%s.trigger failed: %v", owner, err)
		}
	}
	return nil
}

// triggered lists the directories written to that one of the patterns names; the
// trigger gets them as its arguments. As in apk a pattern stands for directories
// and "*" for one level of them.
func triggered(patterns []string, written []apkcore.InstalledFile) []string {
	var dirs []string
	for _, f := range written {
		dir := "/" + strings.Trim(f.Dir, "/")
		if slices.Contains(dirs, dir) {
			continue
		}
		for _, p := range patterns {
			if ok, _ := path.Match("/"+strings.Trim(strings.TrimPrefix(p, "+"), "/"), dir); ok {
				dirs = append(dirs, dir)
				break
			}
		}
	}
	return dirs
}

// record puts a freshly extracted package into the database. A file belongs to
// the package that wrote it last - that is what "replaces" allows in apk; the
// replaced package itself stays - and what only the previous version of this
// package had is removed.
func record(cmd, root string, installed []*apkcore.Installed, np *apkcore.Installed, stderr io.Writer) ([]*apkcore.Installed, error) {
	mine := map[string]bool{}
	for _, f := range np.Files {
		mine[f.Path("")] = f.Base != ""
	}
	var old *apkcore.Installed
	var keep []*apkcore.Installed
	for _, q := range installed {
		if q.Name == np.Name {
			old = q
			continue
		}
		allowed := slices.ContainsFunc(np.Replaces, func(rep string) bool {
			d := parseDep(rep)
			return d.name == q.Name && satisfies(q.Version, d.op, d.ver)
		})
		q.Files = slices.DeleteFunc(q.Files, func(f apkcore.InstalledFile) bool {
			taken := f.Base != "" && mine[f.Path("")]
			if taken && !allowed {
				fmt.Fprintf(stderr, "%s: WARNING: %s: overwrote %s owned by %s\n", cmd, np.FullName(), strings.TrimPrefix(f.Path(""), "/"), q.FullName())
			}
			return taken
		})
		keep = append(keep, q)
	}
	keep = append(keep, np)
	if err := apkcore.WriteInstalled(root, keep); err != nil {
		return nil, err
	}
	if old != nil {
		if _, _, err := apkcore.RemoveFiles(root, unowned(old.Files, keep)); err != nil {
			return nil, err
		}
		if old.Version != np.Version {
			removeStoredScripts(root, old)
		}
	}
	return keep, nil
}

// unowned drops the entries of files that one of pkgs has, too.
func unowned(files []apkcore.InstalledFile, pkgs []*apkcore.Installed) []apkcore.InstalledFile {
	owned := map[string]bool{}
	for _, p := range pkgs {
		for _, f := range p.Files {
			owned[f.Path("")] = true
		}
	}
	var out []apkcore.InstalledFile
	for _, f := range files {
		if !owned[f.Path("")] {
			out = append(out, f)
		}
	}
	return out
}

// removeStoredScripts forgets the scripts kept for p; a trigger left behind
// would go on running for a package that is gone.
func removeStoredScripts(root string, p *apkcore.Installed) {
	for _, kind := range []string{".pre-deinstall", ".post-deinstall", ".trigger", ".trigger-paths"} {
		_ = os.Remove(filepath.Join(apkcore.ScriptsDir(root), p.FullName()+kind))
	}
}

func del(cmd string, c *apkcore.Client, o options, names []string, stdout, stderr io.Writer) int {
	if len(names) == 0 {
		fmt.Fprintf(stderr, "%s: del: no packages given\n", cmd)
		return 1
	}
	installed, err := apkcore.ReadInstalled(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	byName := map[string]*apkcore.Installed{}
	for _, p := range installed {
		byName[p.Name] = p
	}
	// Refuse to remove something another installed package depends on. A name
	// the apk database does not have goes to winget at the end: it may be a
	// program winget installed, which apk never wrote down.
	var apkNames, wingetNames []string
	for _, name := range names {
		if _, ok := byName[name]; !ok {
			if len(configuredWinget(o)) > 0 {
				wingetNames = append(wingetNames, name)
				continue
			}
			fmt.Fprintf(stderr, "%s: %s: not installed\n", cmd, name)
			return 1
		}
		apkNames = append(apkNames, name)
	}
	if len(apkNames) == 0 {
		// Nothing apk installed under that name: the whole job is winget's.
		return wingetUninstall(configuredWinget(o), wingetNames, stdout, stderr)
	}
	names = apkNames
	// Drop from the database and from the world file.
	remove := map[string]bool{}
	for _, name := range names {
		remove[name] = true
	}
	var keep []*apkcore.Installed
	for _, p := range installed {
		if !remove[p.Name] {
			keep = append(keep, p)
		}
	}
	for _, other := range keep {
		for _, dep := range other.Depends {
			d := parseDep(dep)
			meets := func(p *apkcore.Installed) bool { return provides(&p.Package, d) }
			if d.conflict || slices.ContainsFunc(keep, meets) {
				continue
			}
			for _, name := range names {
				if meets(byName[name]) {
					fmt.Fprintf(stderr, "%s: %s is required by %s\n", cmd, name, other.Name)
					return 1
				}
			}
		}
	}
	var freed int64
	i := 0
	for _, name := range names {
		p := byName[name]
		if !o.noScripts {
			if err := runStoredScript(o.root, p, ".pre-deinstall", stdout, stderr); err != nil {
				fmt.Fprintf(stderr, "%s: %s failed: %v\n", cmd, p.FullName(), err)
				return 1
			}
		}
		if _, kept, err := apkcore.RemoveFiles(o.root, unowned(p.Files, keep)); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
			return 1
		} else if kept > 0 && o.verbose {
			fmt.Fprintf(stderr, "%s: %s: %d directories kept (not empty)\n", cmd, name, kept)
		}
		freed += p.Installed
		i++
		if !o.quiet {
			fmt.Fprintf(stdout, "(%d/%d) Purging %s (%s)\n", i, len(names), p.Name, p.Version)
		}
		if !o.noScripts {
			if err := runStoredScript(o.root, p, ".post-deinstall", stdout, stderr); err != nil {
				fmt.Fprintf(stderr, "%s: %s failed: %v\n", cmd, p.FullName(), err)
				return 1
			}
		}
		removeStoredScripts(o.root, p)
	}
	if err := apkcore.WriteInstalled(o.root, keep); err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	world, err := apkcore.ReadWorld(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	var keptWorld []string
	for _, w := range world {
		if !remove[apkcore.EntryName(w)] {
			keptWorld = append(keptWorld, w)
		}
	}
	if err := apkcore.WriteWorld(o.root, keptWorld); err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	if !o.quiet {
		fmt.Fprintf(stdout, "OK: %s freed\n", human(freed))
	}
	if len(wingetNames) > 0 {
		return wingetUninstall(configuredWinget(o), wingetNames, stdout, stderr)
	}
	return 0
}

func upgrade(cmd string, c *apkcore.Client, o options, args []string, stdout, stderr io.Writer) int {
	// "apk upgrade paket" (and a local "./paket.apk") upgrades just that: add
	// does the comparison, the wording and the channel, so it is reused. Real
	// apk refuses a file path here ("Package '/p.apk' not found", apk 3.0.9);
	// accepting it is an extension, not a contradiction.
	if len(args) > 0 {
		return add(cmd, c, o, args, stdout, stderr)
	}
	if o.all {
		// Explicitly "everything": apk's packages, then winget's. Without --all
		// a plain "apk upgrade" never touches a program apk did not install.
		code := 0
		if repos := requireRepos(cmd, o, io.Discard, c); len(repos) > 0 {
			code = upgradePackages(cmd, c, o, stdout, stderr)
		}
		if code != 0 {
			return code
		}
		for _, src := range configuredWinget(o) {
			if code := wingetUpgrade(src, stdout, stderr); code != 0 {
				return code
			}
		}
		return 0
	}
	return upgradePackages(cmd, c, o, stdout, stderr)
}

// upgradePackages is apk's own upgrade: the packages in its database, in their
// channels.
func upgradePackages(cmd string, c *apkcore.Client, o options, stdout, stderr io.Writer) int {
	repos := requireRepos(cmd, o, stderr, c)
	indexes, code := loadIndexes(cmd, c, o, repos, stderr)
	if code != 0 {
		return code
	}
	installed, err := apkcore.ReadInstalled(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	world, err := apkcore.ReadWorld(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	// An upgrade stays inside the channel the package was installed from: a pin
	// to @testing is not moved to stable (or the other way) by apk upgrade, and
	// "pkg=1.0-r0" in world holds the package where it is.
	var names []string
	for _, p := range installed {
		spec := worldSpec(world, p.Name)
		newer := pick(indexes, parseDep(spec))
		if newer != nil && newer.Name == p.Name && apkcore.CompareVersions(newer.Version, p.Version) > 0 {
			names = append(names, spec)
		}
	}
	if len(names) == 0 {
		if !o.quiet {
			fmt.Fprintf(stdout, "OK: nothing to upgrade\n")
		}
		return 0
	}
	// Reuse add: it replaces the files and rewrites the entry.
	o.keepWorld = true
	return add(cmd, c, o, names, stdout, stderr)
}

func info(cmd string, o options, names []string, stdout, stderr io.Writer) int {
	installed, err := apkcore.ReadInstalled(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	if len(names) == 0 {
		var list []string
		for _, p := range installed {
			list = append(list, p.Name)
		}
		sort.Strings(list)
		for _, n := range list {
			fmt.Fprintln(stdout, n)
		}
		return 0
	}
	code := 0
	for _, name := range names {
		var p *apkcore.Installed
		for _, ip := range installed {
			if ip.Name == name {
				p = ip
			}
		}
		if p == nil {
			if w := configuredWinget(o); len(w) > 0 {
				if c := wingetShow(w, []string{name}, stdout, stderr); c != 0 {
					code = c
				}
				continue
			}
			fmt.Fprintf(stderr, "%s: %s: not installed\n", cmd, name)
			code = 1
			continue
		}
		fmt.Fprintf(stdout, "%s-%s description:\n%s\n", p.Name, p.Version, p.Description)
		fmt.Fprintf(stdout, "%s-%s webpage:\n%s\n", p.Name, p.Version, p.URL)
		fmt.Fprintf(stdout, "%s-%s installed size:\n%d\n", p.Name, p.Version, p.Installed)
		if len(p.Depends) > 0 {
			fmt.Fprintf(stdout, "%s-%s depends on:\n%s\n", p.Name, p.Version, strings.Join(p.Depends, " "))
		}
	}
	return code
}

func list(cmd string, c *apkcore.Client, o options, patterns []string, stdout, stderr io.Writer) int {
	if o.all {
		// Both halves: apk's own database and the packages winget installed.
		if code := list(cmd, c, options{root: o.root, repos: o.repos, quiet: o.quiet, verbose: o.verbose, arch: o.arch}, patterns, stdout, stderr); code != 0 {
			return code
		}
		for _, src := range configuredWinget(o) {
			if code := wingetInstalled(src, stdout, stderr); code != 0 {
				return code
			}
		}
		return 0
	}
	installed, err := apkcore.ReadInstalled(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	var lines []string
	seen := map[string]bool{}
	for _, p := range installed {
		if matchAny(patterns, p.Name, p.Description) {
			lines = append(lines, fmt.Sprintf("%s-%s %s installed", p.Name, p.Version, p.Arch))
			seen[p.Name] = true
		}
	}
	if len(o.repos) > 0 || len(patterns) > 0 {
		var repos []Repo
		for _, u := range o.repos {
			repos = append(repos, Repo{URL: u})
		}
		if len(repos) == 0 {
			repos, _ = readRepos(o.root)
		}
		indexes, code := loadIndexes(cmd, c, o, repos, stderr)
		if code != 0 {
			return code
		}
		for _, idx := range indexes {
			for _, p := range idx.Packages {
				if seen[p.Name] || !matchAny(patterns, p.Name, p.Description) {
					continue
				}
				lines = append(lines, fmt.Sprintf("%s-%s %s %s", p.Name, p.Version, p.Arch, idx.Repo))
			}
		}
	}
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Fprintln(stdout, l)
	}
	return 0
}

func search(cmd string, c *apkcore.Client, o options, words []string, stdout, stderr io.Writer) int {
	if len(words) == 0 {
		fmt.Fprintf(stderr, "%s: search: no pattern given\n", cmd)
		return 1
	}
	repos := configuredRepos(o)
	apkRepos := apkReposOnly(repos)
	wingetRepos := wingetSourcesOf(repos)
	if len(apkRepos) == 0 && len(wingetRepos) == 0 {
		fmt.Fprintf(stderr, "%s: search needs repositories (-X or %s)\n", cmd, apkcore.RepoFilePath(o.root))
		return 1
	}
	o = options{root: o.root, allowUntr: o.allowUntr, verbose: o.verbose, noCache: o.noCache}
	if len(apkRepos) > 0 {
		indexes, code := loadIndexes(cmd, c, o, apkRepos, stderr)
		if code != 0 {
			return code
		}
		for _, idx := range indexes {
			for _, p := range idx.Packages {
				if matchAny(words, p.Name, p.Description) {
					fmt.Fprintf(stdout, "%s-%s - %s\n", p.Name, p.Version, p.Description)
				}
			}
		}
	}
	// The winget source answers with its own table, after a line that says where
	// the answer comes from.
	for _, src := range wingetRepos {
		if code := wingetSearchPrints(src, words, stdout, stderr); code != 0 {
			return code
		}
	}
	return 0
}

// matchAny is apk's list filter: a plain substring test over name and text.
func matchAny(patterns []string, name, text string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, pat := range patterns {
		for part := range strings.SplitSeq(pat, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if strings.Contains(name, part) || strings.Contains(text, part) {
				return true
			}
		}
	}
	return false
}

// human prints sizes the way apk does: bytes under 1 KiB, then KiB and MiB.
func human(n int64) string {
	switch {
	case n < 1024:
		return strconv.FormatInt(n, 10) + " B"
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}
