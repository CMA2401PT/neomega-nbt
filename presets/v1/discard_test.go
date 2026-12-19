package v1_test

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	nbt "neomega-nbt"
	target "neomega-nbt/encoder-go-object"
	v1 "neomega-nbt/presets/v1"
)

// 已知字段只有一个标量。如果库试图为未知序列构造 Go 值，测试会收到这个错误。
type rejectSequence struct{}

func (rejectSequence) SequenceReceiver(reflect.Value, nbt.HighLevelValueType) (target.ValueReceiver, error) {
	return target.ValueReceiver{}, errors.New("调用了未知字段的序列映射")
}

func TestSkipUnknownFields(t *testing.T) {
	var record struct{ Keep int32 }
	text := "{Extra:[{a:[I;1,2],b:[B;3,4],c:[L;5],d:[],e:{}},{}],Keep:9}"
	for _, enc := range encodings {
		wire, err := v1.SNBTToNBT(text, v1.OptSNBTToNBT{Encoding: enc})
		if err != nil {
			t.Fatal(err)
		}
		record.Keep = 0
		err = v1.DecodeFromNBT(bytes.NewReader(wire), &record, readOptions(rejectSequence{}, enc))
		if err != nil || record.Keep != 9 {
			t.Fatalf("跳过嵌套字段后得到 %v，错误 %v", record, err)
		}
	}
	opt := v1.OptDecodeFromSNBT{Sequences: rejectSequence{}}
	record.Keep = 0
	if err := v1.DecodeFromSNBT(`{Extra:[1,"x",{a:[B;1]}],Keep:9}`, &record, opt); err != nil || record.Keep != 9 {
		t.Fatal(record, err)
	}
	if err := v1.DecodeFromSNBT("{Extra:[{a:1}", &record, opt); err == nil {
		t.Fatal("应当报告跳过字段中的语法错误")
	}
	// 大端 Compound 中未知的 ByteArray 声明了三个字节，实际只有一个。
	truncated := []byte{10, 0, 0, 7, 0, 1, 'x', 0, 0, 0, 3, 1}
	if err := v1.DecodeFromNBTBytes(truncated, &record, readOptions(rejectSequence{}, v1.EncodingBigEndian)); err == nil {
		t.Fatal("应当报告跳过字段中的截断")
	}
	var dynamic map[string]any
	if err := v1.DecodeFromSNBT("{Extra:[1]}", &dynamic, v1.OptDecodeFromSNBT{}); err != nil || dynamic["Extra"] == nil {
		t.Fatal(dynamic, err)
	}
}
