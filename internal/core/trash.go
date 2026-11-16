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
