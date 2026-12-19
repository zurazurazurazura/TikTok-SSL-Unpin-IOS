package patcher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func Run(args []string) {
	if len(args) != 2 {
		fatal(errors.New("usage: go run main.go tiktok.ipa"))
	}
	tmp, err := os.MkdirTemp("", "tiktok-patch-*")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(tmp)
	if err := extractIPA(args[1], tmp); err != nil {
		fatal(err)
	}
	appDir, err := findAppDir(tmp)
	if err != nil {
		fatal(err)
	}
	mainPath, err := findMainExecutable(appDir)
	if err != nil {
		fatal(err)
	}
	frameworks := filepath.Join(appDir, "Frameworks")
	if err := os.MkdirAll(frameworks, 0755); err != nil {
		fatal(err)
	}
	dylibPath := filepath.Join(frameworks, DylibName)
	if err := os.WriteFile(dylibPath, unpinnerDylib, 0755); err != nil {
		fatal(err)
	}
	ldidFile, err := os.CreateTemp("", "tiktok-ldid-*")
	if err != nil {
		fatal(err)
	}
	ldidPath := ldidFile.Name()
	defer os.Remove(ldidPath)
	if _, err := ldidFile.Write(ldidBin); err != nil {
		fatal(err)
	}
	ldidFile.Close()
	if err := os.Chmod(ldidPath, 0755); err != nil {
		fatal(err)
	}
	if err := signBinary(ldidPath, dylibPath, nil); err != nil {
		fatal(err)
	}
	candidates := collectMachOs(appDir, mainPath, dylibPath)
	for _, p := range candidates {
		if _, err := patchImage(p, mainPath, dylibPath, ldidPath); err != nil {
			fatal(err)
		}
	}
	out := "tiktok_patched.ipa"
	if err := writeIPA(tmp, out); err != nil {
		fatal(err)
	}
	fmt.Println(out)
}
