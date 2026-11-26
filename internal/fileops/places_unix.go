//go:build !windows

package fileops

// mediaFolders are the folders that commonly hold media, looked for on the
// systems that have a single tree.
var mediaFolders = []string{"/media", "/mnt", "/srv", "/data", "/storage", "/volume1", "/share"}
