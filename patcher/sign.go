package patcher

import (
	"fmt"
	"os"
	"os/exec"
)

func getEntitlements(ldidPath, path string) []byte {
	out, err := exec.Command(ldidPath, "-e", path).Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	return out
}

func signBinary(ldidPath, path string, ent []byte) error {
	var cmd *exec.Cmd
	if len(ent) > 0 {
		f, err := os.CreateTemp("", "tiktok-ent-*")
		if err != nil {
			return err
		}
		entPath := f.Name()
		if _, err := f.Write(ent); err != nil {
			f.Close()
			os.Remove(entPath)
			return err
		}
		f.Close()
		defer os.Remove(entPath)
		cmd = exec.Command(ldidPath, "-S"+entPath, path)
	} else {
		cmd = exec.Command(ldidPath, "-S", path)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ldid %s: %v: %s", path, err, string(out))
	}
	return nil
}
