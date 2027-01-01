//go:build !go1.26

package federation

import "crypto/tls"

// Go 1.25 only supports the explicitly selected X25519 hybrid.
const p384Hybrid tls.CurveID = 0
