package nfs

import "testing"

func TestBitmap4DecodeIsBounded(t *testing.T) {
	nums := make([]uint32, MaxBitmap4Words+16)
	for i := range nums {
		nums[i] = ^uint32(0)
	}
	decoded := Bitmap4Decode(nums)
	if len(decoded) != MaxBitmap4Words*32 {
		t.Fatalf("decoded bits = %d, expects %d", len(decoded), MaxBitmap4Words*32)
	}
	for id := range decoded {
		if id < 0 || id >= MaxBitmap4Words*32 {
			t.Fatalf("decoded id out of range: %d", id)
		}
	}
}
