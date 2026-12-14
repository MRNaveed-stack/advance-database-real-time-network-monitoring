//go:build !windows

package ship

import "os"

func replaceFile(source, destination string) error { return os.Rename(source, destination) }
