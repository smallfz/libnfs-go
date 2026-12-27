package nfs

// MaxBitmap4Words bounds the number of 32-bit words inspected in a bitmap4
// received from the wire. Larger bitmaps are truncated to the supported range.
const MaxBitmap4Words = 8

func Bitmap4Encode(x map[int]bool) []uint32 {
	max := 0
	for v := range x {
		if v > max {
			max = v
		}
	}

	size := int(max / 32)
	if max%32 > 0 {
		size += 1
	}

	rs := make([]uint32, size)

	for v, on := range x {
		if !on {
			continue
		}
		i := v / 32
		j := v % 32
		s := uint32(1) << j
		rs[i] |= s
	}

	return rs
}

func Bitmap4Decode(nums []uint32) map[int]bool {
	x := map[int]bool{}
	for i, v := range nums {
		if i >= MaxBitmap4Words {
			break
		}
		for j := 0; j < 32; j++ {
			if v&(uint32(1)<<j) != 0 {
				x[32*i+j] = true
			}
		}
	}
	return x
}
