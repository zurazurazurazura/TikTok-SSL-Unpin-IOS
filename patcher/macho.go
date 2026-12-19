package patcher

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type cmdInfo struct {
	cmd  uint32
	off  int64
	size uint32
}

type machInfo struct {
	path               string
	ncmds              uint32
	sizeofcmds         uint32
	cmds               []cmdInfo
	limit              int64
	dylibCount         int
	unpinnerOrdinal    int
	hasFrameworksRpath bool
	chainedOff         int64
	chainedSize        uint32
}

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

func isMachO64(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var h [4]byte
	if _, err := f.ReadAt(h[:], 0); err != nil {
		return false
	}
	return h[0] == 0xcf && h[1] == 0xfa && h[2] == 0xed && h[3] == 0xfe
}

func parseMach(path string) (*machInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var h [32]byte
	if _, err := f.ReadAt(h[:], 0); err != nil {
		return nil, err
	}
	if le.Uint32(h[0:]) != 0xfeedfacf {
		return nil, errors.New("not 64-bit mach-o")
	}
	mi := &machInfo{
		path:       path,
		ncmds:      le.Uint32(h[16:]),
		sizeofcmds: le.Uint32(h[20:]),
		limit:      st.Size(),
	}
	if int64(32)+int64(mi.sizeofcmds) > st.Size() {
		return nil, errors.New("bad load commands size")
	}
	buf := make([]byte, mi.sizeofcmds)
	if _, err := f.ReadAt(buf, 32); err != nil {
		return nil, err
	}
	off := 0
	for range mi.ncmds {
		if off+8 > len(buf) {
			return nil, errors.New("truncated load commands")
		}
		cmd := le.Uint32(buf[off:])
		sz := le.Uint32(buf[off+4:])
		if sz < 8 || off+int(sz) > len(buf) {
			return nil, errors.New("invalid load command size")
		}
		mi.cmds = append(mi.cmds, cmdInfo{cmd: cmd, off: 32 + int64(off), size: sz})
		switch cmd {
		case 0x19:
			if off+72 <= len(buf) {
				nsects := le.Uint32(buf[off+64:])
				need := 72 + int(nsects)*80
				if off+need <= len(buf) {
					for s := range int(nsects) {
						sec := buf[off+72+s*80 : off+72+(s+1)*80]
						soff := le.Uint32(sec[48:])
						if soff > 0 && int64(soff) < mi.limit {
							mi.limit = int64(soff)
						}
					}
				}
			}
		case 0xc, 0x80000018, 0x8000001f, 0x80000023, 0x20:
			if off+12 <= len(buf) {
				nameOff := le.Uint32(buf[off+8:])
				if int(nameOff) < int(sz) {
					name := cstr(buf[off+int(nameOff) : off+int(sz)])
					mi.dylibCount++
					if strings.Contains(name, DylibName) && mi.unpinnerOrdinal == 0 {
						mi.unpinnerOrdinal = mi.dylibCount
					}
				}
			}
		case 0x8000001c:
			if off+12 <= len(buf) {
				pOff := le.Uint32(buf[off+8:])
				if int(pOff) < int(sz) {
					p := cstr(buf[off+int(pOff) : off+int(sz)])
					if p == "@executable_path/Frameworks" {
						mi.hasFrameworksRpath = true
					}
				}
			}
		case 0x80000034:
			if off+16 <= len(buf) {
				mi.chainedOff = int64(le.Uint32(buf[off+8:]))
				mi.chainedSize = le.Uint32(buf[off+12:])
			}
		}
		off += int(sz)
	}
	return mi, nil
}

func dylibCmd(name string) []byte {
	n := append([]byte(name), 0)
	size := (24 + len(n) + 7) &^ 7
	b := make([]byte, size)
	le.PutUint32(b[0:], 0xc)
	le.PutUint32(b[4:], uint32(size))
	le.PutUint32(b[8:], 24)
	le.PutUint32(b[12:], 2)
	le.PutUint32(b[16:], 0x10000)
	le.PutUint32(b[20:], 0x10000)
	copy(b[24:], n)
	return b
}

func rpathCmd(path string) []byte {
	p := append([]byte(path), 0)
	size := (12 + len(p) + 7) &^ 7
	b := make([]byte, size)
	le.PutUint32(b[0:], 0x8000001c)
	le.PutUint32(b[4:], uint32(size))
	le.PutUint32(b[8:], 12)
	copy(b[12:], p)
	return b
}

func appendCmd(f *os.File, mi *machInfo, cmd []byte) error {
	pos := int64(32) + int64(mi.sizeofcmds)
	if pos+int64(len(cmd)) > mi.limit {
		return errors.New("not enough header padding")
	}
	old := make([]byte, len(cmd))
	if _, err := f.ReadAt(old, pos); err != nil {
		return err
	}
	for _, b := range old {
		if b != 0 {
			return errors.New("header padding not empty")
		}
	}
	if _, err := f.WriteAt(cmd, pos); err != nil {
		return err
	}
	var h [32]byte
	if _, err := f.ReadAt(h[:], 0); err != nil {
		return err
	}
	le.PutUint32(h[16:], mi.ncmds+1)
	le.PutUint32(h[20:], mi.sizeofcmds+uint32(len(cmd)))
	if _, err := f.WriteAt(h[:], 0); err != nil {
		return err
	}
	mi.ncmds++
	mi.sizeofcmds += uint32(len(cmd))
	return nil
}

func loaderPathFor(binPath, dylibPath string) string {
	rel, err := filepath.Rel(filepath.Dir(binPath), filepath.Dir(dylibPath))
	if err != nil {
		return "@loader_path/../" + DylibName
	}
	if rel == "." {
		return "@loader_path/" + DylibName
	}
	return "@loader_path/" + filepath.ToSlash(filepath.Join(rel, DylibName))
}
