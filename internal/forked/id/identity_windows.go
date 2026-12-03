//go:build windows

// Local addition, no upstream source: the Windows identity comes from the
// process token, which u-root's id never looked at (acmesh-1779).

package id

// Windows has no uid and no gid: the identity is a security identifier (SID).
// Reporting -1 there (which is what the unix calls answer) is a dead end for
// every reader - the prompt and whoami name the Windows account, id did not.
//
// The number printed is the SID's last part, the relative identifier, and the
// name comes from the account database, so `id`, `id -un` and `id -Gn` name the
// same person the prompt and whoami name. The group is the token's primary
// group; the supplementary groups of the token are deliberately not listed,
// because their numbers say nothing to a reader and GNU has no counterpart.

import (
	"strconv"
	"strings"
	"syscall"
)

func platformIdentity() (uid int, gid int, user string, group string, ok bool) {
	proc, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, 0, "", "", false
	}
	var tok syscall.Token
	if err := syscall.OpenProcessToken(proc, syscall.TOKEN_QUERY, &tok); err != nil {
		return 0, 0, "", "", false
	}
	defer tok.Close()

	tu, err := tok.GetTokenUser()
	if err != nil || tu.User.Sid == nil {
		return 0, 0, "", "", false
	}
	uid, user = numberAndName(tu.User.Sid)
	if uid < 0 {
		return 0, 0, "", "", false
	}
	if pg, err := tok.GetTokenPrimaryGroup(); err == nil && pg.PrimaryGroup != nil {
		gid, group = numberAndName(pg.PrimaryGroup)
	}
	if gid < 0 {
		gid, group = uid, user
	}
	return uid, gid, user, group, true
}

// numberAndName turns a SID into the number id prints and its account name.
// The relative identifier is the last component of the string form
// ("S-1-5-21-1-2-3-1001"); the name comes from the account database.
func numberAndName(sid *syscall.SID) (int, string) {
	num := -1
	if s, err := sid.String(); err == nil {
		if at := strings.LastIndexByte(s, '-'); at >= 0 {
			if n, err := strconv.Atoi(s[at+1:]); err == nil {
				num = n
			}
		}
	}
	name := ""
	if account, _, _, err := sid.LookupAccount(""); err == nil {
		name = account
	}
	if name == "" && num >= 0 {
		name = strconv.Itoa(num)
	}
	return num, name
}
