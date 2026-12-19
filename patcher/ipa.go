package patcher

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func findAppDir(root string) (string, error) {
	payload := filepath.Join(root, "Payload")
	entries, err := os.ReadDir(payload)
	if err != nil {
		return "", err
	}
	var apps []string
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), ".app") {
			apps = append(apps, filepath.Join(payload, e.Name()))
		}
	}
	if len(apps) == 0 {
		return "", errors.New("no Payload/*.app found")
	}
	sort.Strings(apps)
	return apps[0], nil
}

func findMainExecutable(appDir string) (string, error) {
	entries, err := os.ReadDir(appDir)
	if err != nil {
		return "", err
	}
	var found []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		p := filepath.Join(appDir, e.Name())
		if !isMachO64(p) {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		var h [32]byte
		_, err = f.ReadAt(h[:], 0)
		f.Close()
		if err != nil {
			continue
		}
		if le.Uint32(h[12:]) == 2 {
			found = append(found, p)
		}
	}
	if len(found) == 0 {
		return "", errors.New("no main executable found")
	}
	sort.Strings(found)
	return found[0], nil
}

func collectMachOs(appDir, mainPath, dylibPath string) []string {
	seen := map[string]bool{mainPath: true}
	var list []string
	for _, sub := range []string{"Frameworks", "PlugIns"} {
		base := filepath.Join(appDir, sub)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if p == dylibPath || seen[p] {
				return nil
			}
			info, err := os.Lstat(p)
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			if isMachO64(p) {
				seen[p] = true
				list = append(list, p)
			}
			return nil
		})
	}
	sort.Strings(list)
	list = append([]string{mainPath}, list...)
	return list
}

func extractIPA(ipaPath, dest string) error {
	zr, err := zip.OpenReader(ipaPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	buf := make([]byte, 1024*1024)
	for _, f := range zr.File {
		name := filepath.FromSlash(f.Name)
		clean := filepath.Clean(name)
		if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			continue
		}
		target := filepath.Join(dest, clean)
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			if !f.Modified.IsZero() {
				_ = os.Chtimes(target, f.Modified, f.Modified)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(string(data), target); err != nil {
				return err
			}
			continue
		}
		perm := f.Mode().Perm()
		if perm == 0 {
			perm = 0644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.CopyBuffer(out, rc, buf)
		cerr := out.Close()
		rc.Close()
		if err != nil {
			return err
		}
		if cerr != nil {
			return cerr
		}
		if !f.Modified.IsZero() {
			_ = os.Chtimes(target, f.Modified, f.Modified)
		}
	}
	return nil
}

func writeIPA(srcDir, outPath string) error {
	if err := os.Remove(outPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	var paths []string
	err = filepath.WalkDir(srcDir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != srcDir {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		zw.Close()
		out.Close()
		return err
	}
	sort.Strings(paths)
	buf := make([]byte, 1024*1024)
	for _, p := range paths {
		info, err := os.Lstat(p)
		if err != nil {
			zw.Close()
			out.Close()
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			zw.Close()
			out.Close()
			return err
		}
		name := filepath.ToSlash(rel)
		if info.IsDir() {
			hdr := &zip.FileHeader{Name: name + "/", Method: zip.Store, Modified: info.ModTime()}
			hdr.SetMode(info.Mode())
			if _, err := zw.CreateHeader(hdr); err != nil {
				zw.Close()
				out.Close()
				return err
			}
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				zw.Close()
				out.Close()
				return err
			}
			hdr := &zip.FileHeader{Name: name, Method: zip.Store, Modified: info.ModTime()}
			hdr.SetMode(info.Mode())
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				zw.Close()
				out.Close()
				return err
			}
			if _, err := io.WriteString(w, target); err != nil {
				zw.Close()
				out.Close()
				return err
			}
			continue
		}
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: info.ModTime()}
		hdr.SetMode(info.Mode())
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			zw.Close()
			out.Close()
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			zw.Close()
			out.Close()
			return err
		}
		_, err = io.CopyBuffer(w, f, buf)
		f.Close()
		if err != nil {
			zw.Close()
			out.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
