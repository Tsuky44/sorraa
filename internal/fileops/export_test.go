package fileops

// ParseMountInfo lets the tests read a mount table of their own.
var ParseMountInfo = parseMountInfo

// WithRename makes the trash rename through rename, for the tests to stand
// for a disk that has no room left.
func (f *Files) WithRename(rename func(from, to string) error) *Files {
	f.rename = rename

	return f
}
