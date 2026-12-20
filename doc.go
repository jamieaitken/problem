// Package problem implements Problem Details for HTTP APIs as defined by
// RFC 9457 (https://www.rfc-editor.org/rfc/rfc9457.html), which obsoletes
// RFC 7807.
//
// A [Details] value is both a problem details object and a Go error. Servers
// build one with [New] and send it with [Write]; clients turn a response back
// into a *Details with [Read] and inspect it with [errors.As].
//
// Problems can be declared as sentinels and matched with [errors.Is], which
// compares problem types rather than pointers (see [Details.Is]).
//
// Functions that may fail should return error, not *Details: a nil *Details
// stored in an error is not equal to nil.
//
// The cause attached with [WithCause] is available through [errors.Unwrap]
// for logging, but is never serialised, so internal errors do not leak to
// clients.
//
// Keep domain code free of this package: return domain errors from business
// logic and translate them into problem details at the HTTP boundary.
package problem
