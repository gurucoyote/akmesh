package sendmail

import (
	"github.com/gurucoyote/akmesh/internal/cmdrun"
)

// Commands is the table of this block, so that the collect table in
// internal/cmds knows the command whose entry point is cmd/sendmail. Without
// it the table and the entry points disagree, which
// TestCommandTableMatchesEntryPoints reports.
var Commands = map[string]cmdrun.Func{
	"sendmail": Run,
}
