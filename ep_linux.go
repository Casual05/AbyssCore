package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

const epNative = "liblinux_steam_env.so"

func init() {
	epAllowed[epNative] = true
}

func checkPlatformPackage(files map[string][]byte) error {
	// ELF64, little endian, shared object, x86-64.
	b := files[epNative]
	if len(b) < 64 || !bytes.HasPrefix(b, []byte("\x7fELF\x02\x01\x01")) ||
		binary.LittleEndian.Uint16(b[16:]) != 3 || binary.LittleEndian.Uint16(b[18:]) != 62 {
		return errors.New("补丁未包含正确的 Linux x64 原生库 " + epNative)
	}
	return nil
}

// .NET's Linux apphost is ELF, but DedicatedServer.dll is still a managed
// PE. Follow RT_VERSION -> name -> language in the resource directory. No
// assembly is loaded and a version-like string in another section is ignored.
func epVersion(path string) (string, error) {
	invalid := errors.New("无法读取 DedicatedServer.dll 的四段文件版本")
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > epMaxArchive {
		return "", invalid
	}
	f, err := pe.Open(path)
	if err != nil {
		return "", invalid
	}
	defer f.Close()
	section := f.Section(".rsrc")
	if section == nil || section.Size > 4<<20 {
		return "", invalid
	}
	data, err := section.Data()
	if err != nil {
		return "", invalid
	}
	v := versionResource(data, section.VirtualAddress)
	if len(v) < 92 || int(binary.LittleEndian.Uint16(v)) > len(v) ||
		binary.LittleEndian.Uint16(v) < 92 || binary.LittleEndian.Uint16(v[2:]) != 52 ||
		binary.LittleEndian.Uint16(v[4:]) != 0 || binary.LittleEndian.Uint32(v[40:]) != 0xFEEF04BD {
		return "", invalid
	}
	for i, ch := range "VS_VERSION_INFO\x00" {
		if binary.LittleEndian.Uint16(v[6+i*2:]) != uint16(ch) {
			return "", invalid
		}
	}
	hi, lo := binary.LittleEndian.Uint32(v[48:]), binary.LittleEndian.Uint32(v[52:])
	if hi == 0 {
		return "", invalid
	}
	return fmt.Sprintf("%d.%d.%d.%d", hi>>16, hi&65535, lo>>16, lo&65535), nil
}

func versionResource(data []byte, base uint32) []byte {
	const subdir = uint32(1 << 31)
	le := binary.LittleEndian
	offset := uint32(0)
	for depth := 0; depth < 3; depth++ {
		if uint64(offset)+16 > uint64(len(data)) {
			return nil
		}
		dir := data[offset:]
		count := int(le.Uint16(dir[12:])) + int(le.Uint16(dir[14:]))
		if count == 0 || count > (len(dir)-16)/8 {
			return nil
		}
		found := false
		for i := 0; i < count; i++ {
			entry := dir[16+8*i:]
			if depth == 0 && le.Uint32(entry) != 16 {
				continue
			} // RT_VERSION
			next := le.Uint32(entry[4:])
			if found || (next&subdir != 0) != (depth < 2) {
				return nil
			}
			offset, found = next&^subdir, true
		}
		if !found {
			return nil
		}
	}
	if uint64(offset)+16 > uint64(len(data)) {
		return nil
	}
	rva, size := le.Uint32(data[offset:]), le.Uint32(data[offset+4:])
	if rva < base || uint64(rva-base)+uint64(size) > uint64(len(data)) {
		return nil
	}
	return data[rva-base : rva-base+size]
}
