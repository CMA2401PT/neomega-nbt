package decoder_snbt

import (
	"errors"
	"fmt"
	nbt "neomega-nbt"
	"neomega-nbt/decoder-snbt/tokens"
	"neomega-nbt/decoder-snbt/tokens/string_token"
	encoder_shim "neomega-nbt/encoder-shim"
)

func DecodeCompound(
	snbt []uint8, encoder nbt.EncoderHighLevel,
	valuePos nbt.ValuePos,
) (
	rest []uint8, // 剩余的不属于此 snbt 部分的内容
	err error,
) {
	if err := encoder.BeginComplexCompound(); err != nil {
		return snbt, err
	}
	var out []uint8
	readKey := func() (string, error) {
		out = out[:0]
		var ok bool
		snbt, ok = tokens.MatchToken(snbt, &string_token.AnyString{
			Receiver: func(b byte) {
				out = append(out, b)
			},
		})
		if !ok {
			return "", fmt.Errorf("missing compound key in: %v", string(snbt))
		}
		return string(out), nil
	}
	var key string
	isFirst := true
	for {
		snbt = consumeWhiteSpace(snbt)
		if len(snbt) == 0 {
			return snbt, errors.New("missing ending }")
		}
		if snbt[0] == '}' {
			snbt = snbt[1:]
			break
		}
		// read key
		key, err = readKey()
		if err != nil {
			return snbt, err
		}
		snbt = consumeWhiteSpace(snbt)
		if len(snbt) == 0 {
			return snbt, fmt.Errorf("missing compound : in: %v", string(snbt))
		}
		if snbt[0] != ':' {
			return snbt, fmt.Errorf("missing compound : in: %v", string(snbt))
		}
		snbt = snbt[1:]
		snbt = consumeWhiteSpace(snbt)
		snbt, err = DecodeSnbtValue(snbt, encoder, func(hlvt nbt.HighLevelValueType) error {
			if !isFirst {
				err = encoder.NextCompoundElement()
				if err != nil {
					return err
				}
			} else {
				isFirst = false
			}
			return encoder.WriteCompoundTag(key, hlvt)
		}, nbt.ValuePosCompoundOrRoot)
		if err != nil {
			return snbt, err
		}
		snbt = consumeWhiteSpace(snbt)
		if len(snbt) == 0 {
			return snbt, errors.New("missing ending }")
		}
		if snbt[0] != ',' {
			if snbt[0] == '}' {
				snbt = snbt[1:]
				break
			}
			return snbt, fmt.Errorf("expect a , or } for compound in: %v", string(snbt))
		}
		snbt = snbt[1:]
	}
	return snbt, encoder.EndComplexCompound()
}

// ElementCountEncoderHighLevel 按开始事件的顺序记录每个非空列表的直接元素数。
type ElementCountEncoderHighLevel struct {
	encoder_shim.VoidEncoderHighLevel
	lengths   []int
	openLists []int // 各层尚未结束的列表在 lengths 中的位置
}

func (e *ElementCountEncoderHighLevel) BeginNonEmptyList(nbt.HighLevelValueType, int, bool) error {
	e.openLists = append(e.openLists, len(e.lengths))
	e.lengths = append(e.lengths, 1)
	return nil
}

func (e *ElementCountEncoderHighLevel) NextListElement(nbt.HighLevelValueType) error {
	e.lengths[e.openLists[len(e.openLists)-1]]++
	return nil
}

func (e *ElementCountEncoderHighLevel) EndComplexList() error {
	e.openLists = e.openLists[:len(e.openLists)-1]
	return nil
}

func (e *ElementCountEncoderHighLevel) HasFlag(flag nbt.Flag) bool {
	return flag == nbt.FLAG_OMIT_LIST_LEN || flag == nbt.FLAG_OMIT_ARRAY_LEN || flag == nbt.FLAG_SUPPORT_TYPE_ERASE
}

// 第二遍按同样的顺序遇到非空列表。每进入一个就取走一个长度，空列表不占位置。
type countedListReceiver struct {
	nbt.EncoderHighLevel
	lengths []int
}

func DecodeList(
	snbt []uint8, encoder nbt.EncoderHighLevel,
) (
	rest []uint8, // 剩余的不属于此 snbt 部分的内容
	err error,
) {
	snbt = consumeWhiteSpace(snbt)
	if len(snbt) == 0 {
		return snbt, errors.New("missing ending ]")
	}
	// special case
	if snbt[0] == ']' {
		snbt = snbt[1:]
		return snbt, encoder.BeginAndEndComplexEmptyList()
	}

	lengthIfKnown := 0
	omitLength := encoder.HasFlag(nbt.FLAG_OMIT_LIST_LEN)
	if counted, ok := encoder.(*countedListReceiver); ok {
		if !omitLength {
			lengthIfKnown = counted.lengths[0]
		}
		counted.lengths = counted.lengths[1:]
	} else if !omitLength {
		counter := &ElementCountEncoderHighLevel{}
		if _, err := DecodeList(snbt, counter); err != nil {
			return snbt, fmt.Errorf("counting elements in list: %w", err)
		}
		lengthIfKnown = counter.lengths[0]
		if len(counter.lengths) > 1 {
			encoder = &countedListReceiver{EncoderHighLevel: encoder, lengths: counter.lengths[1:]}
		}
	}
	isFirst := true
	firstType := nbt.TrivialByte
	elementTypeMayChange := encoder.HasFlag(nbt.FLAG_SUPPORT_TYPE_ERASE)
	for {
		snbt = consumeWhiteSpace(snbt)
		if len(snbt) == 0 {
			return snbt, errors.New("missing ending ]")
		}
		if snbt[0] == ']' {
			snbt = snbt[1:]
			break
		}
		snbt, err = DecodeSnbtValue(snbt, encoder, func(hlvt nbt.HighLevelValueType) error {
			if !isFirst {
				if !elementTypeMayChange && hlvt != firstType {
					return fmt.Errorf("type changes from %v -> %v when decoding %v", firstType, hlvt, string(snbt))
				}
				err = encoder.NextListElement(hlvt)
				if err != nil {
					return err
				}
			} else {
				err = encoder.BeginNonEmptyList(hlvt, lengthIfKnown, elementTypeMayChange)
				firstType = hlvt
				if err != nil {
					return err
				}
				isFirst = false
			}
			return nil
		}, nbt.ValuePosList)
		if err != nil {
			return snbt, err
		}
		snbt = consumeWhiteSpace(snbt)
		if len(snbt) == 0 {
			return snbt, errors.New("missing ending ]")
		}
		if snbt[0] != ',' {
			if snbt[0] == ']' {
				snbt = snbt[1:]
				break
			}
			return snbt, fmt.Errorf("expect a , or ] for list in: %v", string(snbt))
		}
		snbt = snbt[1:]
	}
	return snbt, encoder.EndComplexList()
}
