package decoder_snbt

import (
	"fmt"

	nbt "neomega-nbt"
	"neomega-nbt/decoder-snbt/tokens"
	"neomega-nbt/decoder-snbt/tokens/number"
	"neomega-nbt/decoder-snbt/tokens/string_token"
)

// DecodeNumOrString 读出一个数字或字符串，将其类型和值依次交付，并保留后续输入。
func DecodeNumOrString(
	snbt []byte, encoder nbt.EncoderHighLevel,
	onKnownValuetype func(nbt.HighLevelValueType) error,
	valuePos nbt.ValuePos,
) ([]byte, error) {
	end := 0
	for end < len(snbt) && string_token.AcceptUnwrapStringFeed(snbt[end]) {
		end++
	}
	literal, rest := snbt[:end], snbt[end:]
	if value := parseNumberLiteral(literal); value != nil && !startsQuotedString(rest) {
		switch v := value.(type) {
		case int32:
			return rest, writeNumber(nbt.TrivialInt, v, valuePos, onKnownValuetype, encoder.WriteInt32)
		case int8:
			return rest, writeNumber(nbt.TrivialByte, v, valuePos, onKnownValuetype, encoder.WriteInt8)
		case int16:
			return rest, writeNumber(nbt.TrivialShort, v, valuePos, onKnownValuetype, encoder.WriteInt16)
		case int64:
			return rest, writeNumber(nbt.TrivialLong, v, valuePos, onKnownValuetype, encoder.WriteInt64)
		case float32:
			return rest, writeNumber(nbt.TrivialFloat, v, valuePos, onKnownValuetype, encoder.WriteFloat32)
		case float64:
			return rest, writeNumber(nbt.TrivialDouble, v, valuePos, onKnownValuetype, encoder.WriteFloat64)
		}
	}

	if err := onKnownValuetype(nbt.TrivialString); err != nil {
		return snbt, err
	}
	if end != 0 {
		return rest, encoder.WriteString(string(literal), valuePos)
	}
	// 直接调用本入口时也可以传入带引号的字符串。
	var out []byte
	rest, ok := tokens.MatchToken(snbt, &string_token.AnyString{Receiver: func(b byte) { out = append(out, b) }})
	if !ok {
		return rest, fmt.Errorf("not a valid string or number: %v", string(rest))
	}
	return rest, encoder.WriteString(string(out), valuePos)
}

// 先报告类型，让接收端准备目标位置，成功后才交付对应位宽的值。
func writeNumber[T int8 | int16 | int32 | int64 | float32 | float64](
	kind nbt.HighLevelValueType, value T, pos nbt.ValuePos,
	announce func(nbt.HighLevelValueType) error, write func(T, nbt.ValuePos) error,
) error {
	if err := announce(kind); err != nil {
		return err
	}
	return write(value, pos)
}

// 整个裸词匹配数字时返回其值，否则返回 nil。123e 和 123abc 都作为字符串交付。
func parseNumberLiteral(literal []byte) any {
	var parsed number.NumberFinity
	for i, b := range literal {
		status := parsed.Feed(b)
		switch status {
		case tokens.RET_TERM_FAIL:
			return nil
		case tokens.RET_TERM_OK:
			if i+1 != len(literal) {
				return nil
			}
			return parsed.Val()
		case tokens.RET_OK:
			if i+1 == len(literal) {
				return parsed.Val()
			}
		}
	}
	return nil
}

// 前缀解析保留原有分词约定：数字紧接完整的引号字符串时，前一个裸词也按字符串交付。
func startsQuotedString(rest []byte) bool {
	if len(rest) == 0 || (rest[0] != '"' && rest[0] != '\'') {
		return false
	}
	_, ok := tokens.MatchToken(rest, &string_token.AnyString{Receiver: func(byte) {}})
	return ok
}
