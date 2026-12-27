package implv4

import "github.com/smallfz/libnfs-go/nfs"

func bitmap4Encode(x map[int]bool) []uint32 {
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

func bitmap4Decode(nums []uint32) map[int]bool {
	return nfs.Bitmap4Decode(nums)
}
