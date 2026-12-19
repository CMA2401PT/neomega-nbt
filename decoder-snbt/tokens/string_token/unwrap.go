package string_token

import "neomega-nbt/decoder-snbt/tokens"

type UnwrapString struct {
	Receiver func(byte)
}

func (o *UnwrapString) Feed(b byte) tokens.Status {
	if AcceptUnwrapStringFeed(b) {
		o.Receiver(b)
		return tokens.RET_OK
	} else {
		return tokens.RET_TERM_FAIL
	}
}

func AcceptUnwrapStringFeed(b byte) bool {
	// 非 ASCII 字节直接属于裸字符串，UTF-8 文本按原字节保留。
	return b >= 0x80 || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' ||
		b >= '0' && b <= '9' || b == '+' || b == '-' || b == '.' || b == '_'
}
func (o *UnwrapString) AcceptZero() bool {
	return false
}
