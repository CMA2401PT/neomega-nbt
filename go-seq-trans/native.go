// Package seqtrans 定义 Go 序列与 NBT List、数值数组之间的映射，可按转换方向选择。
package seqtrans

import (
	"fmt"
	nbt "neomega-nbt"
	source "neomega-nbt/decoder-go-object"
	target "neomega-nbt/encoder-go-object"
	"reflect"
)

// GopherTunnel 用 slice 表示 List，用定长数组表示 NBT 数值数组。空列表保留声明。
type GopherTunnel struct {
	// NumericSlicesAsArrays 将静态元素为 Byte、Int 或 Long 的 slice 写成数值数组。
	NumericSlicesAsArrays bool
	// ArraysAsSlices 与 SignedBytes 只影响读入动态目标的 Go 类型。
	ArraysAsSlices bool
	SignedBytes    bool
}

// GoMC 优先把 Byte、Int、Long 序列写成数值数组，将动态列表读作 []any。
type GoMC struct{ SignedBytes bool }

func (p GopherTunnel) SequenceType(t reflect.Type, _ source.SequenceChildren) nbt.HighLevelValueType {
	if t.Kind() != reflect.Array && t.Kind() != reflect.Slice {
		return nbt.Invalid
	}
	if t.Kind() == reflect.Slice && !p.NumericSlicesAsArrays {
		return nbt.ComplexList
	}
	et := t.Elem()
	// 原生规则按 Go 的静态元素类型区分三种数值数组。
	switch et.Kind() {
	case reflect.Int8, reflect.Uint8, reflect.Bool:
		return nbt.ComplexByteArray
	case reflect.Int32, reflect.Uint32:
		return nbt.ComplexIntArray
	case reflect.Int64, reflect.Uint64:
		return nbt.ComplexLongArray
	}
	if t.Kind() == reflect.Slice || et.Implements(reflect.TypeFor[source.DecoderOverride]()) || reflect.PointerTo(et).Implements(reflect.TypeFor[source.DecoderOverride]()) {
		return nbt.ComplexList
	}
	return nbt.Invalid
}

// DecodeSequence 复用库的标量转换与调用方的显式数组选项。
func (GopherTunnel) DecodeSequence(v reflect.Value, staticTag nbt.HighLevelValueType, children source.SequenceChildren) (source.DecoderOverride, error) {
	return source.NewSequenceDecoder(v, staticTag, children)
}

func (GoMC) SequenceType(t reflect.Type, children source.SequenceChildren) nbt.HighLevelValueType {
	if t.Kind() != reflect.Array && t.Kind() != reflect.Slice {
		return nbt.Invalid
	}
	elem := t.Elem()
	for elem.Kind() == reflect.Pointer {
		elem = elem.Elem()
	}
	// 外层只需要知道孩子是容器。命名 slice 可以递归包含自身。
	if (elem.Kind() == reflect.Array || elem.Kind() == reflect.Slice) && !elem.Implements(reflect.TypeFor[source.DecoderOverride]()) {
		return nbt.ComplexList
	}
	return goMCContainer(children.TypeOf(elem))
}

func (GoMC) DecodeSequence(v reflect.Value, staticTag nbt.HighLevelValueType, children source.SequenceChildren) (source.DecoderOverride, error) {
	if v.Kind() != reflect.Array && v.Kind() != reflect.Slice {
		return nil, fmt.Errorf("expected Go sequence, got %s", v.Type())
	}
	elem := v.Type().Elem()
	if v.Len() > 0 && (elem.Kind() == reflect.Interface || elem.Implements(reflect.TypeFor[source.DecoderOverride]()) || reflect.PointerTo(elem).Implements(reflect.TypeFor[source.DecoderOverride]())) {
		getChild := children.DecoderFor
		first, err := getChild(v.Index(0).Interface())
		if err != nil {
			return nil, err
		}
		tag := goMCContainer(first.GetNBType())
		// []any 可能来自异型 SNBT。只有元素的标签都匹配时才能选择数值数组。
		if tag.IsArray() {
			for i := 1; i < v.Len(); i++ {
				child, err := getChild(v.Index(i).Interface())
				if err != nil {
					return nil, err
				}
				if child.GetNBType() != tag.ArrayElement() {
					tag = nbt.ComplexList
					break
				}
			}
		}
		return source.NewSequenceDecoder(v, tag, children)
	}
	return source.NewSequenceDecoder(v, staticTag, children)
}

func goMCContainer(element nbt.HighLevelValueType) nbt.HighLevelValueType {
	switch element {
	case nbt.TrivialByte:
		return nbt.ComplexByteArray
	case nbt.TrivialInt:
		return nbt.ComplexIntArray
	case nbt.TrivialLong:
		return nbt.ComplexLongArray
	default:
		return nbt.ComplexList
	}
}

func (p GopherTunnel) SequenceReceiver(v reflect.Value, tag nbt.HighLevelValueType) (target.ValueReceiver, error) {
	return nativeReceiver(v, tag, false, p.ArraysAsSlices, p.SignedBytes)
}
func (p GoMC) SequenceReceiver(v reflect.Value, tag nbt.HighLevelValueType) (target.ValueReceiver, error) {
	return nativeReceiver(v, tag, true, true, p.SignedBytes)
}

func nativeReceiver(v reflect.Value, tag nbt.HighLevelValueType, goMC, arraysAsSlices, signedBytes bool) (target.ValueReceiver, error) {
	var r target.ValueReceiver
	switch v.Kind() {
	case reflect.Interface:
		if v.Type().NumMethod() != 0 {
			return r, fmt.Errorf("sequence cannot fill %s", v.Type())
		}
		if tag.IsList() {
			if goMC {
				r.ListConstructor = target.NewMappedListConstructor(v, func(nbt.HighLevelValueType, bool, bool) reflect.Type { return reflect.TypeFor[any]() })
			} else {
				r.ListConstructor = target.NewAnyListConstructor(v, signedBytes)
			}
		} else {
			r.ArrayConstructor = target.NewAnyArrayConstructor(v, arraysAsSlices, signedBytes)
		}
	case reflect.Array, reflect.Slice:
		if tag.IsList() {
			r.ListConstructor = target.NewPtrListConstructor(v)
		} else {
			r.ArrayConstructor = target.NewPtrArrayConstructor(v)
		}
	default:
		return r, fmt.Errorf("%s cannot receive %s", v.Type(), tag)
	}
	return r, nil
}
