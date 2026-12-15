package checksum

import "testing"

func TestHex(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want string
	}{
		{"empty", []byte(""), "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"abc", []byte("abc"), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
	}
	for _, tt := range tests {
		if got := Hex(tt.in); got != tt.want {
			t.Errorf("%s: Hex = %s, want %s", tt.name, got, tt.want)
		}
	}
}

func TestIsWasm(t *testing.T) {
	valid := []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}
	tests := []struct {
		name string
		in   []byte
		want bool
	}{
		{"valid header", valid, true},
		{"valid header with body", append(append([]byte{}, valid...), 0xde, 0xad), true},
		{"truncated", valid[:4], false},
		{"html error page", []byte("<!DOCTYPE html>"), false},
		{"empty", nil, false},
		{"wrong version", []byte{0x00, 0x61, 0x73, 0x6d, 0x02, 0x00, 0x00, 0x00}, false},
	}
	for _, tt := range tests {
		if got := IsWasm(tt.in); got != tt.want {
			t.Errorf("%s: IsWasm = %v, want %v", tt.name, got, tt.want)
		}
	}
}
