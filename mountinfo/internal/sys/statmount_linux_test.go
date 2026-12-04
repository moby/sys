package sys

import (
	"testing"
	"unsafe"
)

func TestSizes(t *testing.T) {
	if s := unsafe.Sizeof(MntIdReq{}); s != SizeofMntIdReq {
		t.Errorf("sizeof(MntIdReq): got %d, want %d", s, SizeofMntIdReq)
	}
	if s := unsafe.Sizeof(rawStatmount{}); s != sizeofRawStatmount {
		t.Errorf("sizeof(rawStatmount): got %d, want %d", s, sizeofRawStatmount)
	}
}
