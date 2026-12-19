package patcher

import (
	"bytes"
	"os"
	"strings"
)

type fixupImport struct {
	off  int
	fmt  uint32
	lib  uint32
	name string
}

func loadFixups(f *os.File, mi *machInfo) ([]byte, []fixupImport, error) {
	if mi.chainedOff == 0 || mi.chainedSize < 28 {
		return nil, nil, nil
	}
	chunk := make([]byte, mi.chainedSize)
	if _, err := f.ReadAt(chunk, mi.chainedOff); err != nil {
		return nil, nil, err
	}
	importsOff := int(le.Uint32(chunk[8:]))
	symbolsOff := int(le.Uint32(chunk[12:]))
	count := int(le.Uint32(chunk[16:]))
	format := le.Uint32(chunk[20:])
	es := 0
	switch format {
	case 1:
		es = 4
	case 2:
		es = 8
	case 3:
		es = 16
	default:
		return chunk, nil, nil
	}
	if importsOff < 0 || symbolsOff < 0 || importsOff > len(chunk) || symbolsOff > len(chunk) {
		return chunk, nil, nil
	}
	imports := make([]fixupImport, 0, count)
	for i := range count {
		o := importsOff + i*es
		if o+es > len(chunk) {
			break
		}
		var lib uint32
		var no uint32
		if format == 3 {
			v := le.Uint64(chunk[o:])
			lib = uint32(v & 0xffff)
			no = uint32(v >> 32)
		} else {
			v := le.Uint32(chunk[o:])
			lib = v & 0xff
			no = v >> 9
		}
		sp := symbolsOff + int(no)
		if sp >= len(chunk) {
			continue
		}
		end := bytes.IndexByte(chunk[sp:], 0)
		if end < 0 {
			continue
		}
		imports = append(imports, fixupImport{
			off:  o,
			fmt:  format,
			lib:  lib,
			name: string(chunk[sp : sp+end]),
		})
	}
	return chunk, imports, nil
}

func hasSSLImport(imports []fixupImport) bool {
	for _, imp := range imports {
		if sslSymbols[strings.TrimPrefix(imp.name, "_")] {
			return true
		}
	}
	return false
}

func applyImportRedirects(chunk []byte, imports []fixupImport, newOrd int) bool {
	changed := false
	for _, imp := range imports {
		if !sslSymbols[strings.TrimPrefix(imp.name, "_")] {
			continue
		}
		if imp.fmt == 3 {
			if newOrd > 0xffff {
				continue
			}
			v := le.Uint64(chunk[imp.off:])
			if uint32(v&0xffff) == uint32(newOrd) {
				continue
			}
			v = (v &^ 0xffff) | uint64(uint16(newOrd))
			le.PutUint64(chunk[imp.off:], v)
		} else {
			if newOrd > 0xff {
				continue
			}
			if uint32(chunk[imp.off]) == uint32(newOrd) {
				continue
			}
			chunk[imp.off] = byte(newOrd)
		}
		changed = true
	}
	return changed
}
