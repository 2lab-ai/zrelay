package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"os"
	"testing"
	"unicode/utf16"
)

// The linker adds rsrc_windows_*.syso to zRelay.exe. They give the file its
// icon and its name in Explorer, in Task Manager and above notifications.
// ZRELAY_UPDATE_RESOURCES=1 writes them again after a change of the icon.

var le = binary.LittleEndian

type resource struct {
	kind, id int
	data     []byte
}

func iconResources() []resource {
	var all []resource
	sizes := []int{16, 20, 24, 32, 48, 64}
	group := le.AppendUint16(le.AppendUint16(le.AppendUint16(nil, 0), 1), uint16(len(sizes)))
	for i, size := range sizes {
		data := appIcon(size).resource()
		all = append(all, resource{3, i + 1, data})
		group = append(group, byte(size), byte(size), 0, 0)
		group = le.AppendUint16(le.AppendUint16(group, 1), 32)
		group = le.AppendUint16(le.AppendUint32(group, uint32(len(data))), uint16(i+1))
	}
	return append(all, resource{14, 1, group}, resource{16, 1, versionInfo()})
}

// versionInfo names the file. The release tag alone carries a version.
func versionInfo() []byte {
	align := func(b []byte) []byte { return append(b, make([]byte, -len(b)&3)...) }
	block := func(key string, isText uint16, value []byte, units int, children ...[]byte) []byte {
		b := le.AppendUint16(le.AppendUint16(make([]byte, 2), uint16(units)), isText)
		for _, u := range append(utf16.Encode([]rune(key)), 0) {
			b = le.AppendUint16(b, u)
		}
		b = append(align(b), value...)
		for _, child := range children {
			b = append(align(b), child...)
		}
		le.PutUint16(b, uint16(len(b)))
		return b
	}
	words := func(key, value string) []byte {
		units := append(utf16.Encode([]rune(value)), 0)
		var b []byte
		for _, u := range units {
			b = le.AppendUint16(b, u)
		}
		return block(key, 1, b, len(units))
	}
	fixed := make([]byte, 52)
	le.PutUint32(fixed, 0xfeef04bd)
	le.PutUint32(fixed[4:], 0x10000)
	le.PutUint32(fixed[24:], 0x3f)
	le.PutUint32(fixed[32:], 0x40004) // Windows
	le.PutUint32(fixed[36:], 1)       // an application
	return block("VS_VERSION_INFO", 0, fixed, len(fixed),
		block("StringFileInfo", 1, nil, 0, block("040904b0", 1, nil, 0,
			words("FileDescription", "zRelay"), words("ProductName", "zRelay"), words("OriginalFilename", "zRelay.exe"))),
		block("VarFileInfo", 1, nil, 0, block("Translation", 0, []byte{0x09, 0x04, 0xb0, 0x04}, 4)))
}

// object is a COFF file with one section: three levels of directories by
// type, identifier and language, then the data.
func object(machine uint16, all []resource) []byte {
	kinds := map[int][]resource{}
	var order []int
	for _, r := range all {
		if kinds[r.kind] == nil {
			order = append(order, r.kind)
		}
		kinds[r.kind] = append(kinds[r.kind], r)
	}
	directory := func(b []byte, entries int) []byte {
		return le.AppendUint16(append(b, make([]byte, 14)...), uint16(entries))
	}
	types := 16 + 8*len(order)
	names := types + 16*len(order) + 8*len(all)
	entries := names + 24*len(all)
	first := entries + 16*len(all)

	section := directory(nil, len(order))
	at := types
	for _, kind := range order {
		section = le.AppendUint32(le.AppendUint32(section, uint32(kind)), 1<<31|uint32(at))
		at += 16 + 8*len(kinds[kind])
	}
	n := 0
	for _, kind := range order {
		section = directory(section, len(kinds[kind]))
		for _, r := range kinds[kind] {
			section = le.AppendUint32(le.AppendUint32(section, uint32(r.id)), 1<<31|uint32(names+24*n))
			n++
		}
	}
	for i := range all {
		section = le.AppendUint32(le.AppendUint32(directory(section, 1), 0x409), uint32(entries+16*i))
	}
	var data, moves []byte
	relative := uint16(3) // an address relative to the image, x64
	if machine == pe.IMAGE_FILE_MACHINE_ARM64 {
		relative = 2
	}
	for i, r := range all {
		moves = le.AppendUint16(le.AppendUint32(le.AppendUint32(moves, uint32(entries+16*i)), 0), relative)
		section = le.AppendUint32(le.AppendUint32(section, uint32(first+len(data))), uint32(len(r.data)))
		section = append(section, make([]byte, 8)...)
		data = append(data, r.data...)
		data = append(data, make([]byte, -len(data)&7)...)
	}
	section = append(section, data...)

	b := le.AppendUint16(le.AppendUint16(nil, machine), 1)
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(le.AppendUint32(b, uint32(60+len(section)+len(moves))), 1) // symbols
	b = append(b, 0, 0, 0, 0)
	b = append(append(b, ".rsrc\x00\x00\x00"...), make([]byte, 8)...)
	b = le.AppendUint32(le.AppendUint32(b, uint32(len(section))), 60)
	b = le.AppendUint32(le.AppendUint32(b, uint32(60+len(section))), 0)
	b = le.AppendUint32(le.AppendUint16(le.AppendUint16(b, uint16(len(all))), 0), 0x40000040)
	b = append(append(b, section...), moves...)
	b = append(append(b, ".rsrc\x00\x00\x00\x00\x00\x00\x00"...), 1, 0, 0, 0, 3, 0)
	return le.AppendUint32(b, 4)
}

func TestResources(t *testing.T) {
	for file, machine := range map[string]uint16{
		"rsrc_windows_amd64.syso": pe.IMAGE_FILE_MACHINE_AMD64, "rsrc_windows_arm64.syso": pe.IMAGE_FILE_MACHINE_ARM64,
	} {
		want := object(machine, iconResources())
		if os.Getenv("ZRELAY_UPDATE_RESOURCES") == "1" {
			if err := os.WriteFile(file, want, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		f, err := pe.NewFile(bytes.NewReader(got))
		if err != nil || f.Machine != machine || len(f.Sections) != 1 || len(f.Sections[0].Relocs) != 8 {
			t.Fatalf("%s is no resource object: %v", file, err)
		}
		// Processors may round the edge of a curve differently by one step.
		same := len(got) == len(want)
		for i := 0; same && i < len(got); i++ {
			same = int(got[i])-int(want[i]) <= 1 && int(want[i])-int(got[i]) <= 1
		}
		if !same {
			t.Errorf("%s does not match the icon. Run this test with ZRELAY_UPDATE_RESOURCES=1.", file)
		}
	}
}
