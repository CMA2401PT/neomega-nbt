package seqtrans

import (
	"fmt"
	nbt "neomega-nbt"
	source "neomega-nbt/decoder-go-object"
	target "neomega-nbt/encoder-go-object"
	"reflect"
)

// Sequence 是一个可编辑的序列节点。Tag 为 List 或三种数值数组。
// DeclaredElement 仅用于 List；Invalid 表示源没有给出声明。子序列直接放在 Values 中。
type Sequence struct {
	Tag             nbt.HighLevelValueType
	DeclaredElement nbt.HighLevelValueType
	Values          []any
}

// Explicit 把动态目标中的每个序列读成 Sequence。已有具体类型的字段继续按其目标接收。
type Explicit struct{ GopherTunnel }

func (p Explicit) SequenceReceiver(v reflect.Value, tag nbt.HighLevelValueType) (target.ValueReceiver, error) {
	if (v.Kind() == reflect.Interface && v.Type().NumMethod() == 0) || v.Type() == reflect.TypeFor[Sequence]() {
		return sequenceReceiver(v, tag)
	}
	return p.GopherTunnel.SequenceReceiver(v, tag)
}

func (s Sequence) GetNBType() nbt.HighLevelValueType { return s.Tag }

// DecodeTo 使用节点自己的标签，写出前核对数组类型和列表的显式元素声明。
func (s Sequence) DecodeTo(_ nbt.ValuePos, dst nbt.EncoderHighLevel, child source.GetDecoderFunc) error {
	if s.Tag.IsArray() && s.DeclaredElement != nbt.Invalid {
		return fmt.Errorf("array %s cannot have a list declaration", s.Tag)
	}
	return source.WriteSequence(reflect.ValueOf(s.Values), s.Tag, s.DeclaredElement, dst, child)
}

// GetReceiver 让 Sequence 字段直接接收本层，嵌套序列沿用显式表示。
func (s *Sequence) GetReceiver(tag nbt.HighLevelValueType) (target.ValueReceiver, error) {
	r, err := sequenceReceiver(reflect.ValueOf(s).Elem(), tag)
	r.ChildSequences = Explicit{}
	return r, err
}

type listBuilder struct {
	dst  reflect.Value
	node Sequence
	elem any
}

func sequenceReceiver(v reflect.Value, tag nbt.HighLevelValueType) (target.ValueReceiver, error) {
	b := &listBuilder{dst: v, node: Sequence{Tag: tag}}
	if tag.IsList() {
		return target.ValueReceiver{ListConstructor: b}, nil
	}
	if tag.IsArray() {
		return target.ValueReceiver{ArrayConstructor: arrayBuilder{b}}, nil
	}
	return target.ValueReceiver{}, fmt.Errorf("Sequence cannot receive %s", tag)
}

// 构造器可由父列表反复使用，每个开始事件都建立独立的子序列。
func (b *listBuilder) start(tag nbt.HighLevelValueType, n int) {
	b.node.DeclaredElement = tag
	b.node.Values = make([]any, 0, n)
	b.elem = nil
}
func (b *listBuilder) finish() error {
	b.dst.Set(reflect.ValueOf(b.node))
	return nil
}
func (b *listBuilder) TypedEmptyList(tag nbt.HighLevelValueType) error {
	b.start(tag, 0)
	return b.finish()
}
func (b *listBuilder) NonTypedEmptyList() error { return b.TypedEmptyList(nbt.Invalid) }
func (b *listBuilder) GetReusableElementPointer(tag nbt.HighLevelValueType, n int, mixed bool) (any, error) {
	if mixed {
		tag = nbt.Invalid
	}
	b.start(tag, n)
	return &b.elem, nil
}
func (b *listBuilder) OnNextElement() error {
	b.node.Values = append(b.node.Values, b.elem)
	return nil
}
func (b *listBuilder) OnListFinish() error {
	b.node.Values = append(b.node.Values, b.elem)
	return b.finish()
}
func (b *listBuilder) HasFlag(f nbt.Flag) bool {
	return f == nbt.FLAG_SUPPORT_TYPE_ERASE || f == nbt.FLAG_OMIT_LIST_LEN || f == nbt.FLAG_OMIT_ARRAY_LEN
}

type arrayBuilder struct{ *listBuilder }

func (b arrayBuilder) GetReusableElementPointer(_ nbt.HighLevelValueType, n int) (any, error) {
	b.start(nbt.Invalid, n)
	return &b.elem, nil
}
func (b arrayBuilder) EmptyArray(nbt.HighLevelValueType) error { return b.NonTypedEmptyList() }
func (b arrayBuilder) OnArrayFinish() error                    { return b.OnListFinish() }
