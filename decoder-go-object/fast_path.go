package decoder_go_object

import (
	nbt "neomega-nbt"
	"reflect"
	"unsafe"
)

func castSliceView[T any](v reflect.Value) []T {
	if v.Kind() != reflect.Slice {
		panic("castSliceView: not slice")
	}
	if v.Len() == 0 {
		return nil
	}
	ptr := unsafe.Pointer(v.Pointer()) // &a[0]
	return unsafe.Slice((*T)(ptr), v.Len())
}
func writeTypedSliceFastPath[T any, R nbt.EncoderHighLevel](
	v reflect.Value,
	receiver R,
	et nbt.HighLevelValueType,
	write func(R, T) error,
) error {
	list := castSliceView[T](v)
	if len(list) == 0 {
		return receiver.BeginAndEndComplexEmptyTypedList(et)
	}
	if err := receiver.BeginNonEmptyList(et, len(list), false); err != nil {
		return err
	}
	for i, x := range list {
		if i != 0 {
			if err := receiver.NextListElement(et); err != nil {
				return err
			}
		}
		if err := write(receiver, x); err != nil {
			return err
		}
	}
	return receiver.EndComplexList()
}

func HighLevelDecodeListToFastPath[R nbt.EncoderHighLevel](rv reflect.Value, receiver R) (bool, error) {
	if rv.Kind() != reflect.Slice {
		return false, nil
	}
	elem := rv.Type().Elem()
	if hasDecoderOverride(elem) {
		return false, nil
	}

	switch elem.Kind() {
	default:
		return false, nil
	case reflect.Int8:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialByte,
			func(r R, x int8) error { return r.WriteInt8(x, nbt.ValuePosList) })
	case reflect.Uint8:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialByte,
			func(r R, x uint8) error { return r.WriteInt8(int8(x), nbt.ValuePosList) })
	case reflect.Int16:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialShort,
			func(r R, x int16) error { return r.WriteInt16(x, nbt.ValuePosList) })
	case reflect.Uint16:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialShort,
			func(r R, x uint16) error { return r.WriteInt16(int16(x), nbt.ValuePosList) })
	case reflect.Int32:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialInt,
			func(r R, x int32) error { return r.WriteInt32(x, nbt.ValuePosList) })
	case reflect.Uint32:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialInt,
			func(r R, x uint32) error { return r.WriteInt32(int32(x), nbt.ValuePosList) })
	case reflect.Int64:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialLong,
			func(r R, x int64) error { return r.WriteInt64(x, nbt.ValuePosList) })
	case reflect.Uint64:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialLong,
			func(r R, x uint64) error { return r.WriteInt64(int64(x), nbt.ValuePosList) })
	case reflect.Float32:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialFloat,
			func(r R, x float32) error { return r.WriteFloat32(x, nbt.ValuePosList) })
	case reflect.Float64:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialDouble,
			func(r R, x float64) error { return r.WriteFloat64(x, nbt.ValuePosList) })
	case reflect.String:
		return true, writeTypedSliceFastPath(rv, receiver, nbt.TrivialString,
			func(r R, x string) error { return r.WriteString(x, nbt.ValuePosList) })
	}
}
