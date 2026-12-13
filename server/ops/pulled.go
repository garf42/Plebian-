package ops

import (
	"context"
	"errors"

	"plebian/server/config"
	"plebian/server/loop"
)

// PulledSecrets are the keys of the feeds that no longer land (mail, calendar): a secrets
// file from v0.1.3 may hold them; nothing reads them.
var PulledSecrets = []string{"mail", "calendar"}

// Pulled settles, once the new server is serving, what a v0.1.3 store and secrets file hold
// for parts the server no longer has (G306): waiting drafts of tools in no band are
// released, never run (loop.ReleasePulled), and the mail and calendar keys leave the
// secrets file. Run at every start, it finds nothing to do after the first.
func Pulled(ctx context.Context, l *loop.Loop, s *config.Secrets) error {
	err := l.ReleasePulled(ctx)
	for _, k := range PulledSecrets {
		if s.Get(k) != "" {
			err = errors.Join(err, s.Set(k, ""))
		}
	}
	return err
}
