package lib

import (
	"fmt"
	gopath "path"
	"strings"
)

// ResolvePath joins p onto root using "/" separators (for remote drivers like
// SFTP and FTP) and rejects any result that climbs out of root, e.g. "../x".
// Backslashes in either argument are treated as "/".
func ResolvePath(root, p string) (string, error) {
	root = gopath.Clean(strings.ReplaceAll(root, `\`, "/"))
	var full = gopath.Join(root, strings.ReplaceAll(p, `\`, "/"))
	var inside bool
	switch root {
	case "/":
		inside = true // Join already cleans "/.." to "/"
	case ".":
		inside = full != ".." && !strings.HasPrefix(full, "../")
	default:
		inside = full == root || strings.HasPrefix(full, root+"/")
	}
	if !inside {
		return "", fmt.Errorf("path %q escapes the storage root", p)
	}
	return full, nil
}
