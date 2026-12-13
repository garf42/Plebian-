package ops

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"plebian/server/config"
	"plebian/server/loop"
)

// PulledSecrets are the keys of the feeds that no longer land (mail, calendar): a secrets
// file from v0.1.3 may hold them; nothing reads them.
var PulledSecrets = []string{"mail", "calendar"}

// Pulled settles, once the new server is serving, what a v0.1.3 root holds for parts the
// server no longer has (G306): waiting drafts no owner message can run are released, never
// run (loop.ReleasePulled); the mail and calendar keys leave the secrets file; and what
// <root>/browser holds (Chromium and its profile, with Google cookies: the server account's
// in v0.1.3) goes, so a box updated by an approved deploy, which never runs install, keeps
// none of it. The empty directory sits in the root, which only root writes: the next
// install or update removes it. Run at every start, it finds nothing to do after the first.
func Pulled(ctx context.Context, r Root, l *loop.Loop, s *config.Secrets) error {
	err := l.ReleasePulled(ctx)
	for _, k := range PulledSecrets {
		if s.Get(k) != "" {
			err = errors.Join(err, s.Set(k, ""))
		}
	}
	ents, _ := os.ReadDir(r.P("browser"))
	for _, e := range ents {
		err = errors.Join(err, os.RemoveAll(filepath.Join(r.P("browser"), e.Name())))
	}
	return err
}
