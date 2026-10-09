// Package fileops is the only package allowed to move, link, copy or delete
// library files.
//
// Every operation is journaled before it runs, can be simulated without
// writing anything, and sends deleted files to a recoverable trash by default
// (NF-03, EF-33, EA-09).
package fileops
