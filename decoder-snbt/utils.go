package decoder_snbt

// 跳过 SNBT 接受的六种 ASCII 空白，返回从第一个非空白字节开始的输入。
func consumeWhiteSpace(snbt []byte) []byte {
	for i, b := range snbt {
		if b != ' ' && (b < '\t' || b > '\r') {
			return snbt[i:]
		}
	}
	return snbt[len(snbt):]
}

type valuePrefix uint8

const (
	prefixBare valuePrefix = iota
	prefixByteArray
	prefixIntArray
	prefixLongArray
	prefixCompound
	prefixList
	prefixDoubleQuote
	prefixSingleQuote
)

// 只有完整的 [B;、[I; 或 [L; 才开始数值数组，其余左方括号都开始普通列表。
func readValuePrefix(s []byte) ([]byte, valuePrefix) {
	if len(s) == 0 {
		return s, prefixBare
	}
	switch s[0] {
	case '"':
		return s[1:], prefixDoubleQuote
	case '\'':
		return s[1:], prefixSingleQuote
	case '{':
		return s[1:], prefixCompound
	case '[':
		if len(s) >= 3 && s[2] == ';' {
			switch s[1] {
			case 'B':
				return s[3:], prefixByteArray
			case 'I':
				return s[3:], prefixIntArray
			case 'L':
				return s[3:], prefixLongArray
			}
		}
		return s[1:], prefixList
	}
	return s, prefixBare
}
