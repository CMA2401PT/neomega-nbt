package decoder_snbt_test

import (
	"errors"
	nbt "neomega-nbt"
	decoder "neomega-nbt/decoder-snbt"
	shim "neomega-nbt/encoder-shim"
	snbt "neomega-nbt/encoder-snbt"
	"testing"
)

type failingReceiver struct {
	shim.VoidEncoderHighLevel
	err error
}

func (e failingReceiver) WriteInt32(int32, nbt.ValuePos) error { return e.err }

func TestReceiverErrors(t *testing.T) {
	failure := errors.New("receiver failure")
	for _, input := range []string{"{x:1}", "[I;1]", "[1]"} {
		_, err := decoder.DecodeSnbtTo([]byte(input), failingReceiver{err: failure}, decoder.DecodeOption{})
		if !errors.Is(err, failure) {
			t.Errorf("%s: lost error: %v", input, err)
		}
	}
}

func TestLeadingWhitespaceAndRest(t *testing.T) {
	rest, err := decoder.DecodeSnbtTo([]byte(" \n {x:1} suffix"), shim.VoidEncoderHighLevel{}, decoder.DecodeOption{})
	if err != nil {
		t.Fatal(err)
	}
	if string(rest) != " suffix" {
		t.Fatalf("got rest %q", rest)
	}
}

// 前缀读取要同时保留实际类型和剩余输入，尤其是只有开头看起来像数字的裸词。
func TestNumberOrStringBoundaries(t *testing.T) {
	for _, tc := range []struct {
		input      string
		kind       nbt.HighLevelValueType
		text, rest string
	}{
		{"123,", nbt.TrivialInt, "123", ","},
		{"123e,", nbt.TrivialString, `"123e"`, ","},
		{"123abc]", nbt.TrivialString, `"123abc"`, "]"},
		{"1_2s}", nbt.TrivialShort, "12s", "}"},
		{"12_,", nbt.TrivialString, `"12_"`, ","},
		{"-2.5e-1f ", nbt.TrivialFloat, "-0.25f", " "},
		{"TrUe ", nbt.TrivialByte, "1b", " "},
		{"true中文", nbt.TrivialString, `"true中文"`, ""},
		{"123'next'", nbt.TrivialString, `"123"`, "'next'"},
		{"123'open", nbt.TrivialInt, "123", "'open"},
		{"'hello world',", nbt.TrivialString, `"hello world"`, ","},
	} {
		t.Run(tc.input, func(t *testing.T) {
			encoder, output := snbt.NewEncoderToBytes(nil)
			var kind nbt.HighLevelValueType
			rest, err := decoder.DecodeNumOrString([]byte(tc.input), encoder, func(k nbt.HighLevelValueType) error {
				kind = k
				return nil
			}, nbt.ValuePosCompoundOrRoot)
			if err != nil {
				t.Fatal(err)
			}
			if kind != tc.kind || string(output()) != tc.text || string(rest) != tc.rest {
				t.Fatalf("得到类型 %v、值 %q、剩余 %q", kind, output(), rest)
			}
		})
	}
}

func TestContainerPrefixes(t *testing.T) {
	for _, tc := range []struct{ input, text string }{
		{" \t\n\v\f\r[B;1]", "[B; 1]"},
		{"[I;2]", "[I; 2]"},
		{"[L;3]", "[L; 3]"},
		{"[B, I, L]", `["B", "I", "L"]`},
	} {
		encoder, output := snbt.NewEncoderToBytes(nil)
		rest, err := decoder.DecodeSnbtTo([]byte(tc.input), encoder, decoder.DecodeOption{})
		if err != nil || len(rest) != 0 || string(output()) != tc.text {
			t.Errorf("%q 得到 %q，剩余 %q，错误 %v", tc.input, output(), rest, err)
		}
	}
}
