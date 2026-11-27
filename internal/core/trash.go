package core

// TrashContents is what the trash of the root folders holds, or what
// emptying it freed (ADR 0031).
type TrashContents struct {
	Files int
	Bytes int64
}

// Add sums two contents.
func (t TrashContents) Add(other TrashContents) TrashContents {
	return TrashContents{Files: t.Files + other.Files, Bytes: t.Bytes + other.Bytes}
}

// TrashedFile is a file the trash of a root folder holds until midnight
// (ADR 0056).
type TrashedFile struct {
	RootFolderID int64
	RootFolder   string
	// Path is where the file is, from its root folder.
	Path string
	// Day is the day it was trashed, as its folder of the trash is named.
	Day  string
	Size int64
}
