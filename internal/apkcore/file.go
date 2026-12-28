package apkcore

import (
	"cmp"
	"crypto/sha1"
	"fmt"
	"strconv"
	"strings"
)

// ParsePackageFile reads a .apk that lies on disk ("apk add ./pkg.apk") into a
// Package. trusted reports whether the package signature verified against one of
// the keys; an unsigned or foreign-signed file is left to the caller, which
// requires --allow-untrusted, exactly as for an index.
func ParsePackageFile(data []byte, src string, trusted []*Key) (*Package, bool, error) {
	signature, control, payload, err := layout(data)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %v", src, err)
	}
	if err := checkData(control, payload); err != nil {
		return nil, false, fmt.Errorf("%s: %v", src, err)
	}
	pkginfo := string(control.entries[".PKGINFO"])
	ok := false
	if signature != nil && len(trusted) > 0 {
		verified, _, err := verifySignature(signature.entries, control.raw, trusted)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %v", src, err)
		}
		ok = len(verified) > 0
	}
	sum := sha1.Sum(control.raw)
	p := &Package{
		Hash:        q1(sum[:]),
		Name:        field(pkginfo, "pkgname"),
		Version:     field(pkginfo, "pkgver"),
		Arch:        field(pkginfo, "arch"),
		Description: field(pkginfo, "pkgdesc"),
		URL:         field(pkginfo, "url"),
		License:     field(pkginfo, "license"),
		Origin:      field(pkginfo, "origin"),
		Maintainer:  cmp.Or(field(pkginfo, "maintainer"), field(pkginfo, "packager")),
		Commit:      field(pkginfo, "commit"),
		RepoName:    src,
	}
	if p.Name == "" || p.Version == "" {
		return nil, false, fmt.Errorf("%s: .PKGINFO has no pkgname/pkginfo version", src)
	}
	if v := field(pkginfo, "size"); v != "" {
		p.Size, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := field(pkginfo, "builddate"); v != "" {
		p.BuildTime, _ = strconv.ParseInt(v, 10, 64)
	}
	for line := range strings.SplitSeq(pkginfo, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "depend = "):
			p.Depends = append(p.Depends, strings.Fields(strings.TrimPrefix(line, "depend = "))...)
		case strings.HasPrefix(line, "provides = "):
			p.Provides = append(p.Provides, strings.Fields(strings.TrimPrefix(line, "provides = "))...)
		case strings.HasPrefix(line, "replaces = "):
			p.Replaces = append(p.Replaces, strings.Fields(strings.TrimPrefix(line, "replaces = "))...)
		case strings.HasPrefix(line, "triggers = "):
			p.Triggers = append(p.Triggers, strings.Fields(strings.TrimPrefix(line, "triggers = "))...)
		}
	}
	return p, ok, nil
}
