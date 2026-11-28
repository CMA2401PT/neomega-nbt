package seq_io

import "sync/atomic"

// 流适配器按值传递，因此由它的各个副本共享这块临时空间。
// 同时或重入的调用各用自己的缓冲，调用底层 I/O 时不持锁。
type numberBuffer struct {
	busy atomic.Bool
	data [8]byte
}

// ReadFixed 读满一个定长数值，调用方按字节序解释返回值的前 size 个字节。size 可取 2、4 或 8。
func ReadFixed[R Reader](r R, size int) ([8]byte, error) {
	switch src := any(r).(type) {
	case *ByteReader[[]byte]:
		return readBytes(src, size)
	case *ByteReader[string]:
		return readBytes(src, size)
	case OffsetReader:
		return src.readFixed(size)
	default:
		return readOther(r, size)
	}
}

func readBytes[S ~[]byte | ~string](r *ByteReader[S], size int) (value [8]byte, err error) {
	err = r.Read(value[:size])
	return
}

// 单独调用自定义读取器，让接口调用造成的逃逸只发生在这个分支。
func readOther[R Reader](r R, size int) (value [8]byte, err error) {
	err = r.Read(value[:size])
	return
}

// WriteFixed 写出数值的前 size 个字节，size 可取 2、4 或 8。
func WriteFixed[W Writer](w W, value [8]byte, size int) error {
	switch dst := any(w).(type) {
	case *SliceGrowWriter:
		return dst.Write(value[:size])
	case OffsetWriter:
		return dst.writeFixed(value, size)
	default:
		return writeOther(w, value, size)
	}
}

func writeOther[W Writer](w W, value [8]byte, size int) error {
	return w.Write(value[:size])
}

func (src OffsetReader) readFixed(size int) ([8]byte, error) {
	buf := src.numbers
	if buf == nil || !buf.busy.CompareAndSwap(false, true) {
		return readOther(src, size)
	}
	defer buf.busy.Store(false)
	err := src.Read(buf.data[:size])
	return buf.data, err
}

func (dst OffsetWriter) writeFixed(value [8]byte, size int) error {
	buf := dst.numbers
	if !buf.busy.CompareAndSwap(false, true) {
		return writeOther(dst, value, size)
	}
	defer buf.busy.Store(false)
	buf.data = value
	return dst.Write(buf.data[:size])
}
