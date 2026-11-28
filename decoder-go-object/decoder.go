package decoder_go_object

import (
	"fmt"
	nbt "neomega-nbt"
	"reflect"
)

// SequenceTranslator 决定当前 Go 值的容器标签和写出方式。children 提供子节点的类型推断和解码。
type SequenceTranslator interface {
	SequenceType(t reflect.Type, children SequenceChildren) nbt.HighLevelValueType
	DecodeSequence(value reflect.Value, staticTag nbt.HighLevelValueType, children SequenceChildren) (DecoderOverride, error)
}

// SequenceChildren 让序列复用当前转换的标量规则和子值自己的扩展。
type SequenceChildren struct{ opt DecodeOption }

func (c SequenceChildren) TypeOf(t reflect.Type) nbt.HighLevelValueType {
	return StaticValueType(t, c.opt)
}
func (c SequenceChildren) DecoderFor(value any) (DecoderOverride, error) {
	return WrapGetDecoder(c.opt)(value)
}

type DecodeOption struct {
	Sequences SequenceTranslator
	// 根标签，但是其实大多数情况下这个会被忽略或者留空
	RootTag string
	// SortMapKey=false 时，map 的键值是随机访问的，否则会按字母序先排序
	SortMapKey bool
	// 一般为 "nbt" 即当存在这个标签时，使用标签指定的名字
	TagName string
	// 当遇到 int 类型时，是否应该作为 int64
	IntAsInt64 bool
}

func HighLevelDecodeTo(
	orig any, encoder nbt.EncoderHighLevel, opt DecodeOption,
) error {
	if opt.TagName == "" {
		opt.TagName = "nbt"
	}

	getChildDecoder := WrapGetDecoder(opt)
	decoder, err := getChildDecoder(orig)
	if err != nil {
		return err
	}
	if err := encoder.WriteRootTag(opt.RootTag, decoder.GetNBType()); err != nil {
		return err
	}
	return decoder.DecodeTo(nbt.ValuePosCompoundOrRoot, encoder, getChildDecoder)
}

func WrapGetDecoder(opt DecodeOption) GetDecoderFunc {
	return func(orig any) (o DecoderOverride, err error) {
		v := reflect.ValueOf(orig)
		for v.Kind() == reflect.Pointer && !v.IsNil() && (v.Elem().Kind() == reflect.Pointer || v.Elem().Kind() == reflect.Interface) {
			orig = v.Elem().Interface()
			v = reflect.ValueOf(orig)
		}
		if v.Kind() == reflect.Pointer && v.IsNil() {
			return nil, fmt.Errorf("nil NBT source %T", orig)
		}
		if override, ok := orig.(DecoderOverride); ok {
			return override, nil
		}
		// map 元素和按值传入的根没有地址，指针方法使用该值的可寻址副本。
		if v.IsValid() && v.Kind() != reflect.Pointer && reflect.PointerTo(v.Type()).Implements(reflect.TypeFor[DecoderOverride]()) {
			ptr := reflect.New(v.Type())
			ptr.Elem().Set(v)
			return ptr.Interface().(DecoderOverride), nil
		}
		return GetDefaultDecoder(orig, opt)
	}
}
