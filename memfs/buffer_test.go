package memfs

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"testing"
	"time"
)

func TestBufferReadingCopyN(t *testing.T) {
	src := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	buff := NewBuffer(src)

	input := bytes.NewBuffer([]byte{200, 201, 202})

	if size, err := io.CopyN(buff, input, 3); err != nil {
		t.Fatalf("io.CopyN: %v", err)
	} else if size != 3 {
		t.Fatalf("unexpected copied size %d.", size)
	}
}

func TestBufferReading(t *testing.T) {
	src := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	buff := NewBuffer(src)

	if _, err := buff.Seek(2, io.SeekStart); err != nil {
		t.Fatalf("buff.Seek: %v", err)
		return
	}

	dat := make([]byte, 3)

	if size, err := buff.Read(dat); err != nil {
		t.Fatalf("buff.Read: %v", err)
	} else if size != len(dat) {
		t.Fatalf(
			"unexpected size %d returned from Read. expects %d.",
			size, len(dat),
		)
	} else if !bytes.Equal(dat, src[2:5]) {
		t.Fatalf("unexpected reading result: %v", dat)
	}
}

func TestBufferSeekingHole(t *testing.T) {
	buff := NewBuffer([]byte{})
	buff.Write([]byte("0123456789"))

	buff.Seek(4, io.SeekStart)
	buff.Write([]byte("____"))

	rs := string(buff.Bytes())
	want := "0123____89"
	if rs != want {
		t.Fatalf("expects '%s' but gets '%s'.", want, rs)
		return
	}

	buff.Seek(20, io.SeekStart)
	buff.Write([]byte("AaAa"))

	fmt.Printf("%v", buff.Bytes())

	buff.Seek(10, io.SeekStart)
	buff.Write([]byte("-+-+-+****"))

	rs = string(buff.Bytes())
	want = "0123____89-+-+-+****AaAa"
	if rs != want {
		t.Fatalf("expects '%s' but gets '%s'.", want, rs)
		return
	}
}

type writingBlock struct {
	offset int64
	data   []byte
}

func TestBufferSeekingMultipleTimes(t *testing.T) {
	blocks := []*writingBlock{
		{offset: 0, data: []byte("0123")},
		{offset: 4, data: []byte("4567")},
		{offset: 8, data: []byte("89ab")},
		{offset: 12, data: []byte("cdef")},
		{offset: 16, data: []byte("____")},
		{offset: 20, data: []byte("AAA")},
	}

	index := make([]int, len(blocks))
	for i := range index {
		index[i] = i
	}

	rand.Seed(time.Now().UnixNano())

	for i := 0; i < 20; i++ {
		buff := NewBuffer([]byte{})

		rand.Shuffle(len(index), func(x, y int) {
			index[x], index[y] = index[y], index[x]
		})

		fmt.Println(index)

		for _, v := range index {
			block := blocks[v]

			buff.Seek(block.offset, io.SeekStart)
			buff.Write(block.data)
		}

		rs := string(buff.Bytes())
		want := "0123456789abcdef____AAA"
		if rs != want {
			t.Fatalf("expects '%s' but gets '%s'.", want, rs)
			return
		}
	}
}

func TestBufferTruncate(t *testing.T) {
	buff := NewBuffer([]byte("hello world"))
	if _, err := buff.Seek(5, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	buff.Truncate()
	if got := string(buff.Bytes()); got != "hello" {
		t.Fatalf("shrink: got %q, expects %q", got, "hello")
	}

	buff = NewBuffer(nil)
	if _, err := buff.Seek(100, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	buff.Truncate()
	if got := len(buff.Bytes()); got != 100 {
		t.Fatalf("grow from empty: got size %d, expects 100", got)
	}
	for i, b := range buff.Bytes() {
		if b != 0 {
			t.Fatalf("grow: byte %d = %d, expects 0", i, b)
		}
	}

	buff = NewBuffer([]byte("hello world"))
	if _, err := buff.Seek(20, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	buff.Truncate()
	if got := len(buff.Bytes()); got != 20 {
		t.Fatalf("grow: got size %d, expects 20", got)
	}
	if got := string(buff.Bytes()[:11]); got != "hello world" {
		t.Fatalf("grow: prefix changed to %q", got)
	}
}

func TestBufferRejectsHugeFile(t *testing.T) {
	buff := NewBuffer(nil)
	if _, err := buff.Seek(MaxFileSize+1, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if _, err := buff.Write([]byte("x")); err == nil {
		t.Fatalf("Write: expects error when file exceeds MaxFileSize")
	}
	if err := buff.Truncate(); err == nil {
		t.Fatalf("Truncate: expects error when file exceeds MaxFileSize")
	}
}
