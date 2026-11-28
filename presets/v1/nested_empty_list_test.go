package v1_test

import (
	"bytes"
	"reflect"
	"testing"

	nbt "neomega-nbt/presets/v1"
)

func TestNestedUntypedEmptyListAfterTypedList(t *testing.T) {
	// 旧 Java 区块的列表会交替包含 Short 列表和 TagEnd 空列表；元素接收器会被复用。
	raw := []byte{
		10, 0, 0,
		9, 0, 1, 'x', 9, 0, 0, 0, 3,
		2, 0, 0, 0, 1, 0, 7,
		0, 0, 0, 0, 0,
		2, 0, 0, 0, 1, 0, 9,
		0,
	}
	want := nbt.Compound{"x": []any{[]int16{7}, []any{}, []int16{9}}}
	for _, encoding := range encodings {
		data, err := nbt.ConvertNBT(raw, nbt.EncodingBigEndian, encoding)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := nbt.DecodeDocument(data, encoding)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(doc.Value, want) {
			t.Fatalf("encoding %d: got %#v, want %#v", encoding, doc.Value, want)
		}
		var got any
		if err := nbt.DecodeFromNBTBytes(data, &got, nbt.OptDecodeFromNBT{Encoding: encoding}); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("encoding %d: got %#v, want %#v", encoding, got, want)
		}
	}
}

func TestNestedUntypedEmptyListFromSNBT(t *testing.T) {
	// 前一个列表也是 []any 时不会发生类型冲突，但空列表仍必须替换旧值。
	cases := []struct {
		text string
		want []any
	}{
		{"[[7s],[],[],[9s],[]]", []any{[]any{int16(7)}, []any{}, []any{}, []any{int16(9)}, []any{}}},
		{"[[[]],[],[[]]]", []any{[]any{[]any{}}, []any{}, []any{[]any{}}}},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			var got any
			if err := nbt.DecodeFromSNBT(tc.text, &got, nbt.OptDecodeFromSNBT{}); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

// 同一外层列表交替包含空列表和不同长度的非空列表，逐个比较各编码的列表头。
func TestSNBTNestedListWireLengths(t *testing.T) {
	const input = "[[1b,2b],[],[3b]]"
	for encoding, want := range map[nbt.Encoding][]byte{
		nbt.EncodingBigEndian:           {9, 0, 0, 9, 0, 0, 0, 3, 1, 0, 0, 0, 2, 1, 2, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 3},
		nbt.EncodingLittleEndian:        {9, 0, 0, 9, 3, 0, 0, 0, 1, 2, 0, 0, 0, 1, 2, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 3},
		nbt.EncodingNetworkLittleEndian: {9, 0, 9, 6, 1, 4, 1, 2, 0, 0, 1, 2, 3},
	} {
		got, err := nbt.SNBTToNBT(input, nbt.OptSNBTToNBT{Encoding: encoding})
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("编码 %d 得到 %x，期望 %x，错误 %v", encoding, got, want, err)
		}
	}
}
