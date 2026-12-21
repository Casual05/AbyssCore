package main

import (
	"encoding/binary"
	"testing"
)

// A minimal inert PE with just a resource directory. No vendor DLL is
// required for the offline test suite, including installation and rollback.
func sampleAssembly(t *testing.T, files map[string][]byte) string {
	t.Helper()
	b := make([]byte, 1024)
	le := binary.LittleEndian
	copy(b, "MZ")
	le.PutUint32(b[0x3c:], 128)
	copy(b[128:], "PE\x00\x00")
	le.PutUint16(b[132:], 0x8664)
	le.PutUint16(b[134:], 1)
	copy(b[152:], ".rsrc")
	le.PutUint32(b[164:], 0x2000)
	le.PutUint32(b[168:], 512)
	le.PutUint32(b[172:], 512)
	dir := b[512:]
	for i, id := range []uint32{16, 1, 0} {
		entry := dir[i*24:]
		le.PutUint16(entry[14:], 1)
		le.PutUint32(entry[16:], id)
		next := uint32((i + 1) * 24)
		if i < 2 {
			next |= 1 << 31
		}
		le.PutUint32(entry[20:], next)
	}
	le.PutUint32(dir[72:], 0x2000+88)
	le.PutUint32(dir[76:], 92)
	v := dir[88:]
	le.PutUint16(v, 92)
	le.PutUint16(v[2:], 52)
	for i, ch := range "VS_VERSION_INFO" {
		le.PutUint16(v[6+i*2:], uint16(ch))
	}
	le.PutUint32(v[40:], 0xFEEF04BD)
	le.PutUint32(v[48:], 1<<16|15)
	le.PutUint32(v[52:], 40<<16)
	files[epDLL] = b
	files[epNative] = make([]byte, 64)
	copy(files[epNative], "\x7fELF\x02\x01\x01")
	le.PutUint16(files[epNative][16:], 3)
	le.PutUint16(files[epNative][18:], 62)
	return "1.15.40.0"
}

func TestEPRejectsWrongLinuxLibraryAndBrokenDirectory(t *testing.T) {
	p, _ := epFixture(t)
	p.Files[epNative] = []byte("ordinary file")
	if _, err := readEP(epTestTar(t, p.Files)); err == nil {
		t.Fatal("accepted a non-ELF native library")
	}
	for n := 0; n <= 512; n++ {
		if versionResource(make([]byte, n), 0) != nil {
			t.Fatal("accepted empty resource directory")
		}
	}
}
