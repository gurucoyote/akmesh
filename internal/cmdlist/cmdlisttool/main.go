// Command cmdlisttool answers with command names, so that scripts/build-bb.sh
// can cut a build without owning a second copy of the table in internal/cmdlist.
//
//	go run ./internal/cmdlist/cmdlisttool services          # one group
//	go run ./internal/cmdlist/cmdlisttool files shell       # a union of groups
//	go run ./internal/cmdlist/cmdlisttool cap:fetch cap:remote   # by capability
//
// One name per line, sorted. An unknown id exits 2: a typo in a profile must
// fail the build, not quietly cut nothing. Groups and capabilities can be mixed,
// the result is their union.
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/gurucoyote/akmesh/internal/cmdlist"
)

func usage() {
	fmt.Fprintln(os.Stderr, "usage: cmdlisttool ID [ID...]")
	fmt.Fprintln(os.Stderr, "groups: documents, files, system, services, network, containers, shell, scripts, other")
	fmt.Fprintln(os.Stderr, "capabilities: "+strings.Join(cmdlist.CapIDs(), ", "))
	fmt.Fprintln(os.Stderr, "a capability is written as cap:<id>; groups and capabilities are united")
	os.Exit(2)
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
	}
	seen := map[string]bool{}
	var groups, caps []string
	for _, arg := range args {
		if id, ok := strings.CutPrefix(arg, "cap:"); ok {
			if !cmdlist.KnownCapID(id) {
				fmt.Fprintf(os.Stderr, "cmdlisttool: unknown capability %q\n", id)
				os.Exit(2)
			}
			caps = append(caps, id)
			continue
		}
		if !cmdlist.KnownGroupID(arg) {
			fmt.Fprintf(os.Stderr, "cmdlisttool: unknown group %q\n", arg)
			os.Exit(2)
		}
		groups = append(groups, arg)
	}

	var names []string
	for _, id := range groups {
		n, _ := cmdlist.NamesIn(id)
		names = append(names, n...)
	}
	if len(caps) > 0 {
		n, _ := cmdlist.NamesWithCaps(caps)
		names = append(names, n...)
	}
	sort.Strings(names)
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		fmt.Println(name)
	}
}
