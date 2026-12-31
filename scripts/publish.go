// Command publish replaces a previously built app in dist, never a system app.
package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func main() {
	const dest = "dist/DeClaude Science.app"
	if len(os.Args) != 3 || os.Args[2] != dest || filepath.Base(os.Args[1]) != filepath.Base(dest) {
		log.Fatal("unexpected build path")
	}
	stage := os.Args[1]
	if _, err := os.Lstat(dest); os.IsNotExist(err) {
		if err := unix.RenamexNp(stage, dest, unix.RENAME_EXCL); err != nil {
			log.Fatal(err)
		}
		return
	}
	id, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIdentifier", "raw", dest+"/Contents/Info.plist").Output()
	if err != nil || strings.TrimSpace(string(id)) != "local.declaude.science" {
		log.Fatal("unexpected app in dist")
	}
	err = filepath.WalkDir(dest, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dest, path)
		if err != nil {
			return err
		}
		other, err := os.Lstat(filepath.Join(stage, rel))
		if err != nil || entry.Type() != other.Mode().Type() || entry.Type()&os.ModeSymlink != 0 {
			log.Fatalf("unexpected file in build destination: %s", path)
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := unix.RenamexNp(stage, dest, unix.RENAME_SWAP); err != nil {
		log.Fatal(err)
	}
}
