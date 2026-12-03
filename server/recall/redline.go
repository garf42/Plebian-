package recall

import "context"

// FailedReading is the reading an open or closed redline was opened on, byte for byte
// from the turn that holds it, and that turn; nil while the reading is still the inbound
// of the request being built (its turn not yet sealed).
func (r *R) FailedReading(ctx context.Context, opened, callTurn int64, callID string) (int64, []byte) {
	return r.failedReading(ctx, opened, callTurn, callID)
}
