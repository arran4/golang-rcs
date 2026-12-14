package cli

import (
	"fmt"
	"strings"
)

// CheckinCommand is a subcommand `gorcs ci` -- Check in a working-file revision
// Aliases: checkin
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: -r Explicit revision number
//	lockRevision: (optional value) -l Lock the new revision and keep the working file writable
//	unlockRev: (optional value) -u Keep the working file read-only
//	forceRev: (optional value) -f Check in even if the content is unchanged
//	initial: -i Accept for compatibility with initial check-in
//	user: -w Override the author
//	quiet: -q Suppress status output
//	message: -m Log message
//	state: -s Revision state
//	date: -d Check-in date
//	zone: -z Time zone for the date
//	files: ... Working files or archives
func CheckinCommand(rt *Runtime, revision string, lockRevision, unlockRev, forceRev *string, initial bool, user string, quiet bool, message, state, date, zone string, files ...string) error {
	if lockRevision != nil && unlockRev != nil {
		return fmt.Errorf("cannot specify both -l and -u")
	}

	var sources []string
	if revision != "" {
		sources = append(sources, "-r")
	}
	for _, option := range []struct {
		flag  string
		value *string
	}{
		{"-l", lockRevision},
		{"-u", unlockRev},
		{"-f", forceRev},
	} {
		if option.value != nil && *option.value != "" {
			sources = append(sources, option.flag)
			revision = *option.value
		}
	}
	if len(sources) > 1 {
		return fmt.Errorf("cannot specify revision in multiple flags: %s", strings.Join(sources, ", "))
	}

	disposition := CiRemove
	switch {
	case lockRevision != nil:
		disposition = CiLock
	case unlockRev != nil:
		disposition = CiUnlock
	}
	return ciWithRuntime(rt, revision, disposition, user, quiet, message, forceRev != nil, state, date, zone, files...)
}
