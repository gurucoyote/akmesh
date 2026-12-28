package apkcore

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
)

// VerifyPackage checks a .apk against the index. The two hashes were measured
// on a real abuild package (24.11.2026, acmesh-xwcm):
//
//	C:Q1... in the index   sha1 over the RAW control gzip member, base64
//	datahash in .PKGINFO   sha256 over the RAW data gzip member, hex
//
// The whole file is NOT what apk hashes, which is why a naive sha1 of the file
// looked like a mismatch on a package that was perfectly fine.
func VerifyPackage(data []byte, p *Package, keys ...*Key) error {
	signature, control, payload, err := layout(data)
	if err != nil {
		return fmt.Errorf("%s: %v", p.FullName(), err)
	}
	// The index is what vouches for the package, so a record without a checksum
	// vouches for nothing.
	sum := sha1.Sum(control.raw)
	if got := "Q1" + base64.StdEncoding.EncodeToString(sum[:]); got != p.Hash {
		return fmt.Errorf("%s: checksum mismatch: index says %q, control segment is %s", p.FullName(), p.Hash, got)
	}
	if signature != nil && len(keys) > 0 {
		// Package signature: RSA over sha1 of the raw control member.
		verified, named, err := verifySignature(signature.entries, control.raw, keys)
		if err != nil {
			return fmt.Errorf("%s: %v", p.FullName(), err)
		}
		if len(verified) == 0 {
			if len(named) == 0 {
				return fmt.Errorf("%s: signature block without a key name", p.FullName())
			}
			return fmt.Errorf("%s: UNTRUSTED signature by %s", p.FullName(), strings.Join(named, ", "))
		}
	}
	if err := checkData(control, payload); err != nil {
		return fmt.Errorf("%s: %v", p.FullName(), err)
	}
	return nil
}

// layout splits a .apk into its members and insists on the one order apk
// defines: signature (optional), control, data. Checking and installing both go
// through here, so a file with extra members cannot have one part verified and
// another one installed.
func layout(data []byte) (signature, control, payload *stream, err error) {
	streams, err := splitStreams(data)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(streams) > 0 && streams[0].isSignature() {
		signature = &streams[0]
		streams = streams[1:]
	}
	if len(streams) == 0 || streams[0].entries[".PKGINFO"] == nil {
		return nil, nil, nil, fmt.Errorf("no .PKGINFO inside the file, not an apk package")
	}
	if len(streams) > 2 {
		return nil, nil, nil, fmt.Errorf("unexpected data after the package")
	}
	control = &streams[0]
	if len(streams) == 2 {
		payload = &streams[1]
	}
	return signature, control, payload, nil
}

// checkData ties the data segment to the control segment. The signature covers
// the control segment only, so without this check the files are unsigned.
func checkData(control, payload *stream) error {
	if payload == nil {
		return nil
	}
	want := field(string(control.entries[".PKGINFO"]), "datahash")
	if got := fmt.Sprintf("%x", sha256.Sum256(payload.raw)); got != want {
		return fmt.Errorf("data mismatch: package says %q, data segment is %s", want, got)
	}
	return nil
}

// field reads one "key = value" line out of .PKGINFO.
func field(pkginfo, key string) string {
	for line := range strings.SplitSeq(pkginfo, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		if strings.TrimSpace(parts[0]) == key {
			return strings.TrimSpace(parts[1])
		}
	}
	return ""
}
