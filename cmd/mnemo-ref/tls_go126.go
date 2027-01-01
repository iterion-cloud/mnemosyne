//go:build go1.26

// Enable the P-384 hybrid in this executable despite the module's Go 1.25 defaults.
//go:debug tlssecpmlkem=1

package main
