package decoder_snbt_test

import (
	"errors"
	nbt "neomega-nbt"
	decoder "neomega-nbt/decoder-snbt"
	shim "neomega-nbt/encoder-shim"
	snbt "neomega-nbt/encoder-snbt"
	"slices"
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

type listLengthsByDepth struct {
	shim.VoidEncoderHighLevel
	depth   int
	omitAt  int
	lengths []int
	empty   int
}

func (e *listLengthsByDepth) HasFlag(flag nbt.Flag) bool {
	if flag == nbt.FLAG_OMIT_LIST_LEN {
		return e.depth == e.omitAt
	}
	return e.VoidEncoderHighLevel.HasFlag(flag)
}

func (e *listLengthsByDepth) BeginNonEmptyList(_ nbt.HighLevelValueType, length int, _ bool) error {
	e.lengths = append(e.lengths, length)
	e.depth++
	return nil
}

func (e *listLengthsByDepth) EndComplexList() error {
	e.depth--
	return nil
}

func (e *listLengthsByDepth) BeginAndEndComplexEmptyList() error {
	e.empty++
	return nil
}

func TestNestedListLengths(t *testing.T) {
	input := []byte(`[{a:[[1,2],[],[3]],b:[I;2,4]}, {c:["[,]",","]}] rest`)
	// 根或中间层可省略长度时，下一层仍可要求精确值。
	for _, tc := range []struct {
		omitAt  int
		lengths []int
	}{
		{-1, []int{2, 3, 2, 1, 2}}, {0, []int{0, 3, 2, 1, 2}}, {1, []int{2, 0, 2, 1, 0}},
	} {
		e := &listLengthsByDepth{omitAt: tc.omitAt}
		rest, err := decoder.DecodeSnbtTo(input, e, decoder.DecodeOption{})
		if err != nil || string(rest) != " rest" || !slices.Equal(e.lengths, tc.lengths) || e.empty != 1 {
			t.Fatalf("省略层 %d，得到长度 %v、空列表 %d、剩余 %q、错误 %v", tc.omitAt, e.lengths, e.empty, rest, err)
		}
	}
}
