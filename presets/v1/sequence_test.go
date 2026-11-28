package v1_test

import (
	"bytes"

	"math"
	"reflect"
	"testing"

	nbt "neomega-nbt"
	source "neomega-nbt/decoder-go-object"
	target "neomega-nbt/encoder-go-object"
	seq "neomega-nbt/go-seq-trans"
	v1 "neomega-nbt/presets/v1"
)

// 测试表按同一组输入验证两个独立方向。
type bothDirections interface {
	source.SequenceTranslator
	target.SequenceTranslator
}

func readOptions(rule target.SequenceTranslator, enc v1.Encoding) v1.OptDecodeFromNBT {
	opt := v1.OptDecodeFromNBT{Encoding: enc}
	opt.Sequences = rule
	return opt
}
func writeOptions(rule source.SequenceTranslator, enc v1.Encoding) v1.OptEncodeToNBT {
	opt := v1.OptEncodeToNBT{Encoding: enc}
	opt.Sequences = rule
	return opt
}

// 固定列表头直接给出声明。即使移动到另一个文档并改名，这些信息也必须跟随值。
func TestSequenceEmptyHeaders(t *testing.T) {
	for _, enc := range encodings {
		for tag := nbt.TagEnd; tag <= nbt.TagLongArray; tag++ {
			wire := []byte{10, 0, 0, 9, 0, 1, 'x', byte(tag), 0, 0, 0, 0, 0}
			switch enc {
			case v1.EncodingLittleEndian:
				wire[4], wire[5] = 1, 0
			case v1.EncodingNetworkLittleEndian:
				wire = []byte{10, 0, 9, 1, 'x', byte(tag), 0, 0}
			}
			doc, err := v1.DecodeDocument(wire, enc)
			if err != nil {
				t.Fatal(err)
			}
			var explicit v1.Compound
			if err := v1.DecodeFromNBTBytes(wire, &explicit, readOptions(seq.Explicit{}, enc)); err != nil {
				t.Fatal(err)
			}
			for _, field := range []any{doc.Value["x"], explicit["x"]} {
				newDoc := v1.Document{Value: v1.Compound{"y": field}}
				got, err := v1.EncodeDocument(newDoc, enc)
				want := bytes.Replace(wire, []byte{'x'}, []byte{'y'}, 1)
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("编码 %d，字段 %T，声明 %s，得到 %x，期望 %x，错误 %v", enc, field, tag, got, want, err)
				}
			}
		}
	}
}

func TestSequenceProfiles(t *testing.T) {
	for _, tc := range []struct {
		p       bothDirections
		wire    []byte
		dynamic any
	}{
		{seq.GopherTunnel{}, []byte{9, 0, 0, 9, 0, 0, 0, 1, 3, 0, 0, 0, 1, 0, 0, 0, 7}, []any{[]int32{7}}},
		{seq.GoMC{}, []byte{9, 0, 0, 11, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 7}, []any{[]int32{7}}},
	} {
		got, err := v1.EncodeToNBTBytes([][]int32{{7}}, writeOptions(tc.p, v1.EncodingBigEndian))
		if err != nil || !bytes.Equal(got, tc.wire) {
			t.Fatalf("%T 得到 %x，错误 %v", tc.p, got, err)
		}
		var out any
		if err := v1.DecodeFromNBTBytes(tc.wire, &out, readOptions(tc.p, v1.EncodingBigEndian)); err != nil || !reflect.DeepEqual(out, tc.dynamic) {
			t.Fatalf("%T 得到 %#v，错误 %v", tc.p, out, err)
		}
	}
	wire := []byte{9, 0, 0, 3, 0, 0, 0, 1, 0, 0, 0, 7}
	var list any
	if err := v1.DecodeFromNBTBytes(wire, &list, readOptions(seq.GoMC{}, v1.EncodingBigEndian)); err != nil || !reflect.DeepEqual(list, []any{int32(7)}) {
		t.Fatal(list, err)
	}
	got, err := v1.EncodeToNBTBytes(list, writeOptions(seq.GoMC{}, v1.EncodingBigEndian))
	if err != nil || got[0] != byte(nbt.TagIntArray) {
		t.Fatal(got, err)
	}
	var out any
	err = v1.DecodeFromSNBT(`[[1,"x"],[],[I;7]]`, &out, v1.OptDecodeFromSNBT{Sequences: seq.Explicit{}})
	want := seq.Sequence{Tag: nbt.ComplexList, Values: []any{
		seq.Sequence{Tag: nbt.ComplexList, Values: []any{int32(1), "x"}},
		seq.Sequence{Tag: nbt.ComplexList, Values: []any{}},
		seq.Sequence{Tag: nbt.ComplexIntArray, Values: []any{int32(7)}},
	}}
	if err != nil || !reflect.DeepEqual(out, want) {
		t.Fatalf("得到 %#v，错误 %v", out, err)
	}
	s, err := v1.EncodeToSNBT(out, v1.OptEncodeToSNBT{})
	if err != nil || s != `[[1, "x"], [], [I; 7]]` {
		t.Fatal(s, err)
	}
	if _, err = v1.EncodeToNBTBytes(out, writeOptions(seq.Explicit{}, v1.EncodingBigEndian)); err == nil {
		t.Fatal("二进制接受了异型列表")
	}
	for _, v := range []seq.Sequence{
		{Tag: nbt.ComplexList, DeclaredElement: nbt.TrivialLong, Values: []any{int32(7)}},
		{Tag: nbt.ComplexIntArray, Values: []any{"x"}},
		{Tag: nbt.ComplexIntArray, DeclaredElement: nbt.TrivialInt},
	} {
		if _, err := v1.EncodeToSNBT(v, v1.OptEncodeToSNBT{}); err == nil {
			t.Fatalf("接受了错误声明 %#v", v)
		}
	}
}

func TestExplicitNestedBinary(t *testing.T) {
	wire := []byte{9, 0, 0, 9, 0, 0, 0, 3, 6, 0, 0, 0, 2, 0x80, 0, 0, 0, 0, 0, 0, 0, 0x7f, 0xf8, 0, 0, 0, 0, 0, 7, 11, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	var node seq.Sequence
	if err := v1.DecodeFromNBT(bytes.NewReader(wire), &node, readOptions(seq.Explicit{}, v1.EncodingBigEndian)); err != nil {
		t.Fatal(err)
	}
	doubles := node.Values[0].(seq.Sequence)
	if node.DeclaredElement != nbt.ComplexList || doubles.DeclaredElement != nbt.TrivialDouble || math.Float64bits(doubles.Values[1].(float64)) != 0x7ff8000000000007 || node.Values[1].(seq.Sequence).DeclaredElement != nbt.ComplexIntArray || node.Values[2].(seq.Sequence).DeclaredElement != nbt.Invalid {
		t.Fatalf("嵌套声明或数值改变 %#v", node)
	}
	got, err := v1.EncodeToNBTBytes(node, writeOptions(seq.Explicit{}, v1.EncodingBigEndian))
	if err != nil || !bytes.Equal(got, wire) {
		t.Fatalf("得到 %x，期望 %x，错误 %v", got, wire, err)
	}
}

func TestRecursiveGoSlice(t *testing.T) {
	type tree []tree
	got, err := v1.EncodeToNBTBytes(tree{tree{}}, writeOptions(seq.GoMC{}, v1.EncodingBigEndian))
	want := []byte{9, 0, 0, 9, 0, 0, 0, 1, 9, 0, 0, 0, 0}
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("递归 slice 得到 %x，期望 %x，错误 %v", got, want, err)
	}
}

func TestExplicitSiblingCompounds(t *testing.T) {
	opt := v1.OptDecodeFromSNBT{Sequences: seq.Explicit{}}
	var v any
	if err := v1.DecodeFromSNBT(`[{x:[1]},{}]`, &v, opt); err != nil {
		t.Fatal(err)
	}
	children := v.(seq.Sequence).Values
	if len(children[0].(v1.Compound)) != 1 || len(children[1].(v1.Compound)) != 0 {
		t.Fatalf("兄弟字段串入另一个 Compound：%#v", v)
	}
}

func TestFixedSequenceLength(t *testing.T) {
	wire := []byte{11, 0, 0, 0, 0, 0, 1, 0, 0, 0, 7}
	if err := v1.DecodeFromNBTBytes(wire, new([0]int32), readOptions(seq.GopherTunnel{}, v1.EncodingBigEndian)); err == nil {
		t.Fatal("接受了超过目标容量的数组")
	}
}

// SNBT 列表表示沿用本库的规则，选择数值数组优先的 Go 映射也能往返异型列表。
func TestMixedSNBTSequenceProfiles(t *testing.T) {
	for _, profile := range []bothDirections{seq.GopherTunnel{}, seq.GoMC{}, seq.Explicit{}} {
		var value any
		if err := v1.DecodeFromSNBT(`[1,"x"]`, &value, v1.OptDecodeFromSNBT{Sequences: profile}); err != nil {
			t.Fatal(err)
		}
		text, err := v1.EncodeToSNBT(value, v1.OptEncodeToSNBT{Sequences: profile})
		if err != nil || text != `[1, "x"]` {
			t.Fatalf("%T，得到 %s，错误 %v", profile, text, err)
		}
		if _, err := v1.EncodeToNBTBytes(value, writeOptions(profile, v1.EncodingBigEndian)); err == nil {
			t.Fatal("二进制接受了异型列表")
		}
	}
}

func TestTranslatorByteRepresentation(t *testing.T) {
	var v any
	opt := v1.OptDecodeFromSNBT{Sequences: seq.GopherTunnel{ArraysAsSlices: true, SignedBytes: true}}
	if err := v1.DecodeFromSNBT("[B;-1]", &v, opt); err != nil || !reflect.DeepEqual(v, []int8{-1}) {
		t.Fatal(v, err)
	}
}
