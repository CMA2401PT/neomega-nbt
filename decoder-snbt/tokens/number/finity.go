package number

import (
	"math"
	"neomega-nbt/decoder-snbt/tokens"
)

type NumberFinity struct {
	state uint8
	// number token specific
	DataType   int8 //0 -> int32(I) 1 -> int8(B) 2 -> int16(S) 3-> int64(L) 4->float(F) 5->double(D)
	neg        bool
	baseVal    int64
	tailVal    int64
	tailOffset int32
	negExp     bool
	exp        int32
}

// 无后缀的整数默认为 Int。编号沿用 NumberFinity.DataType 的公开取值。
const (
	intLiteral int8 = iota
	byteLiteral
	shortLiteral
	longLiteral
	floatLiteral
	doubleLiteral
)

// 编号按数字规则中 # 标记的出现顺序排列，与生成的 NumberFeed 一致。
const (
	markNegative uint8 = iota
	markIntegerDigit
	markByteSuffix
	markShortSuffix
	markLongSuffix
	markFraction
	markNegativeExponent
	markExponentDigit
	markFloatSuffix
	markDoubleSuffix
	markTrue
	markFalse
)

func (o *NumberFinity) handleMark(b, m uint8) {
	switch m {
	case markNegative:
		o.neg = true
	case markIntegerDigit:
		o.baseVal = o.baseVal * 10
		o.baseVal += int64(b - '0')
	case markByteSuffix:
		o.DataType = byteLiteral
	case markShortSuffix:
		o.DataType = shortLiteral
	case markLongSuffix:
		o.DataType = longLiteral
	case markFraction:
		o.DataType = doubleLiteral
		if b != '.' {
			o.tailOffset += 1
			o.tailVal = o.tailVal * 10
			o.tailVal += int64(b - '0')
		}
	case markNegativeExponent:
		o.negExp = true
	case markExponentDigit:
		o.DataType = doubleLiteral
		o.exp = o.exp * 10
		o.exp += int32(b - '0')
	case markFloatSuffix:
		o.DataType = floatLiteral
	case markDoubleSuffix:
		o.DataType = doubleLiteral
	case markTrue:
		o.DataType = byteLiteral
		o.baseVal = 1
	case markFalse:
		o.DataType = byteLiteral
		o.baseVal = 0
	}
}

func (o *NumberFinity) Feed(b byte) tokens.Status {
	if b == '_' {
		return tokens.RET_FEED_MORE
	}
	transition := NumberFeed(o.state, b)
	o.state = uint8(transition >> 8)
	// 低两位依次记录接受、终止标志。0x80 表示本次转移没有数值动作。
	status := [...]tokens.Status{
		tokens.RET_FEED_MORE, tokens.RET_OK, tokens.RET_TERM_FAIL, tokens.RET_TERM_OK,
	}[transition&3]
	if status != tokens.RET_TERM_FAIL && transition&0x80 == 0 {
		o.handleMark(b, uint8(transition)>>2)
	}
	return status
}
func (o *NumberFinity) AcceptZero() bool {
	return false
}

func (o *NumberFinity) IsInt32Overflow() bool {
	if o.DataType != intLiteral {
		return false
	}
	return int64(int32(o.baseVal)) != o.baseVal
}

// Val 返回当前匹配的数值，重复取值后仍可继续输入数字。
func (o *NumberFinity) Val() any {
	base, tail, exp := o.baseVal, o.tailVal, o.exp
	if o.neg {
		base = -base
		tail = -tail
	}
	if o.negExp {
		exp = -exp
	}
	switch o.DataType {
	case intLiteral:
		return int32(base)
	case byteLiteral:
		return int8(base)
	case shortLiteral:
		return int16(base)
	case longLiteral:
		return int64(base)
	case floatLiteral:
		return ((float32(base) + (float32(tail) * float32(math.Pow10(-int(o.tailOffset))))) * float32(math.Pow10(int(exp))))
	case doubleLiteral:
		return ((float64(base) + (float64(tail) * float64(math.Pow10(-int(o.tailOffset))))) * float64(math.Pow10(int(exp))))
	}
	return nil
}

func (o *NumberFinity) Reset() {
	*o = NumberFinity{}
}
