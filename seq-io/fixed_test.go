package seq_io

import (
	"bytes"
	"testing"
)

type writeFunc func([]byte) (int, error)

func (f writeFunc) Write(p []byte) (int, error) { return f(p) }

type readFunc func([]byte) (int, error)

func (f readFunc) Read(p []byte) (int, error) { return f(p) }

// 底层流可以在回调中使用同一个适配器。内层读写不能覆盖外层正在使用的字节。
func TestReentrantFixedIO(t *testing.T) {
	first := [8]byte{1, 2, 3, 4}
	second := [8]byte{5, 6}
	var dst OffsetWriter
	var out bytes.Buffer
	nested := false
	dst = NewOffsetWriter(writeFunc(func(p []byte) (int, error) {
		if !nested {
			nested = true
			if err := WriteFixed(dst, second, 2); err != nil {
				return 0, err
			}
		}
		return out.Write(p)
	}))
	if err := WriteFixed(dst, first, 4); err != nil || !bytes.Equal(out.Bytes(), []byte{5, 6, 1, 2, 3, 4}) {
		t.Fatalf("重入写得到 %x，错误 %v", out.Bytes(), err)
	}
	var src OffsetReader
	nested = false
	src = NewOffsetReader(readFunc(func(p []byte) (int, error) {
		if nested {
			return copy(p, second[:]), nil
		}
		nested = true
		n := copy(p, first[:])
		value, err := ReadFixed(src, 2)
		if err != nil || !bytes.Equal(value[:2], second[:2]) {
			t.Fatalf("内层读得到 %x，错误 %v", value, err)
		}
		return n, nil
	}))
	value, err := ReadFixed(src, 4)
	if err != nil || !bytes.Equal(value[:4], first[:4]) {
		t.Fatalf("外层读得到 %x，错误 %v", value, err)
	}
}
