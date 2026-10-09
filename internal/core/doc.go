// Package core is the domain model: media, units, versions and the rules
// that hold between them.
//
// It is pure. It imports the standard library only and performs no I/O:
// no network, no database, no file system, no global clock (time is passed
// in). Everything else in the service depends on core; core depends on
// nothing.
package core
