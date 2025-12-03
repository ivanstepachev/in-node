package collectors

import "errors"

// ErrNotReady indicates that the collector needs an additional sample
// (usually to compute a delta) before returning meaningful data.
var ErrNotReady = errors.New("collector is not ready yet")
