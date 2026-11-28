package v1_test

import (
	"strconv"
	"strings"
	"testing"

	nbt "neomega-nbt/presets/v1"
)

// 两组输入分别测量连续数字，以及混有字段名、字符串、浮点数与数组的记录。
func BenchmarkSNBTToNBT(b *testing.B) {
	integers := make([]string, 256)
	for i := range integers {
		integers[i] = strconv.Itoa(i - 128)
	}
	record := `{name:"stone", powered:true, value:-2.75e-6f, pos:[I;1,2,3]}`
	for _, tc := range []struct{ name, input string }{
		{"Integers", "[" + strings.Join(integers, ",") + "]"},
		{"Compounds", "[ " + strings.TrimSuffix(strings.Repeat(record+", ", 64), ", ") + " ]"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(tc.input)))
			for b.Loop() {
				if _, err := nbt.SNBTToNBT(tc.input, nbt.OptSNBTToNBT{Encoding: nbt.EncodingBigEndian}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
