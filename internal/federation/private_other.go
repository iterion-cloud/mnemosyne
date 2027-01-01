//go:build !unix

package federation

import "os"

// Offline citation handling works even without Unix ownership semantics.
func private(os.FileInfo) bool { return false }
