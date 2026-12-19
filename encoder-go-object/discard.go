package encoder_go_object

import nbt "neomega-nbt"

// discardValue 消费没有目标的字段。各层只处理解码事件，所需空间取决于嵌套深度。
type discardValue struct{}

var discarded discardValue

func (d *discardValue) GetReceiver(nbt.HighLevelValueType) (ValueReceiver, error) {
	return ValueReceiver{
		TrivialValReceiver:   func(any, int64) error { return nil },
		CompoundConstructor: d,
		ListConstructor:     discardList{},
		ArrayConstructor:    discardArray{},
	}, nil
}
func (d *discardValue) OnResetCompound() error                                    { return nil }
func (d *discardValue) OnNextElement() error                                      { return nil }
func (d *discardValue) OnCompoundFinish() error                                   { return nil }
func (d *discardValue) GetTagPointer(string, nbt.HighLevelValueType) (any, error) { return nil, nil }
func (d *discardValue) ConsumeByteArray(length int, read func([]byte) error) (bool, error) {
	data := make([]byte, min(length, 64*1024))
	for length > 0 {
		n := min(length, len(data))
		if err := read(data[:n]); err != nil {
			return true, err
		}
		length -= n
	}
	return true, nil
}

type discardList struct{}

func (discardList) HasFlag(flag nbt.Flag) bool {
	return flag == nbt.FLAG_OMIT_LIST_LEN || flag == nbt.FLAG_SUPPORT_TYPE_ERASE
}
func (discardList) NonTypedEmptyList() error                    { return nil }
func (discardList) TypedEmptyList(nbt.HighLevelValueType) error { return nil }
func (discardList) GetReusableElementPointer(nbt.HighLevelValueType, int, bool) (any, error) {
	return &discarded, nil
}
func (discardList) OnNextElement() error { return nil }
func (discardList) OnListFinish() error  { return nil }

type discardArray struct{}

func (discardArray) HasFlag(flag nbt.Flag) bool              { return flag == nbt.FLAG_OMIT_ARRAY_LEN }
func (discardArray) EmptyArray(nbt.HighLevelValueType) error { return nil }
func (discardArray) GetReusableElementPointer(nbt.HighLevelValueType, int) (any, error) {
	return &discarded, nil
}
func (discardArray) OnNextElement() error { return nil }
func (discardArray) OnArrayFinish() error { return nil }
