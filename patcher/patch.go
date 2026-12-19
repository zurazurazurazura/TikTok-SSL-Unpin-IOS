package patcher

import (
	"bytes"
	"os"
)

func patchBoringssl(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	idx := bytes.Index(data, boringsslOrig)
	if idx < 0 {
		return false, nil
	}
	copy(data[idx:], boringsslPatched)
	if err := os.WriteFile(path, data, 0755); err != nil {
		return false, err
	}
	return true, nil
}

func patchImage(path, mainPath, dylibPath, ldidPath string) (bool, error) {
	mi, err := parseMach(path)
	if err != nil {
		return false, err
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return false, err
	}
	defer f.Close()
	chunk, imports, err := loadFixups(f, mi)
	if err != nil {
		return false, err
	}
	isMain := path == mainPath
	matched := hasSSLImport(imports)
	isBoringssl := isBoringsslImage(path)
	if !isMain && !matched && !isBoringssl {
		return false, nil
	}
	ent := getEntitlements(ldidPath, path)
	modified := false
	if isMain {
		if mi.unpinnerOrdinal == 0 {
			if !mi.hasFrameworksRpath {
				if err := appendCmd(f, mi, rpathCmd("@executable_path/Frameworks")); err != nil {
					return false, err
				}
			}
			ord := mi.dylibCount + 1
			if err := appendCmd(f, mi, dylibCmd("@rpath/"+DylibName)); err != nil {
				return false, err
			}
			mi.dylibCount++
			mi.unpinnerOrdinal = ord
			modified = true
		}
	}
	if matched {
		if mi.unpinnerOrdinal == 0 {
			name := loaderPathFor(path, dylibPath)
			need := int64(len(dylibCmd(name)))
			pos := int64(32) + int64(mi.sizeofcmds)
			if pos+need <= mi.limit {
				ord := mi.dylibCount + 1
				if err := appendCmd(f, mi, dylibCmd(name)); err == nil {
					mi.dylibCount++
					mi.unpinnerOrdinal = ord
					modified = true
				}
			}
		}
		if mi.unpinnerOrdinal > 0 {
			if applyImportRedirects(chunk, imports, mi.unpinnerOrdinal) {
				if _, err := f.WriteAt(chunk, mi.chainedOff); err != nil {
					return false, err
				}
				modified = true
			}
		}
	}
	if isBoringssl {
		ok, err := patchBoringssl(path)
		if err != nil {
			return false, err
		}
		if ok {
			modified = true
		}
	}
	if modified {
		if err := signBinary(ldidPath, path, ent); err != nil {
			return false, err
		}
	}
	return modified, nil
}
