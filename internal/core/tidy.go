package core

import "time"

// TidyIgnore is a finding of the tidy scan the user set aside: scans leave
// out what is at its path in its root folder (ADR 0052).
type TidyIgnore struct {
	ID           int64
	RootFolderID int64
	// RootPath is the path of the root folder, when read with it.
	RootPath string
	// Path is where the file or folder is, from its root folder, with
	// slashes.
	Path  string
	IsDir bool
	// Category, MediaTitle and KeptPath are what the finding was when it was
	// ignored, for the list.
	Category   string
	MediaTitle string
	KeptPath   string
	IgnoredAt  time.Time
}
