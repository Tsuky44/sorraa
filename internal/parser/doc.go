// Package parser turns release names into structured facts (title, season,
// episode, quality, source, codec, release group).
//
// It is the most fragile part of the project and is tested against a corpus
// of real release names in testdata. It imports the standard library only
// and performs no I/O.
package parser
