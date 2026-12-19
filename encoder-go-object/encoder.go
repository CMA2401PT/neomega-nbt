package encoder_go_object

import (
	"fmt"
	nbt "neomega-nbt"
	"reflect"
)

type Current struct {
	PtrToData any
	ValueReceiver
	aux       Aux
	sequences SequenceTranslator
}

type Aux struct {
	emptyCompound          bool
	elementType            nbt.HighLevelValueType
	listElementSlot        any
	parentListConstructor  ListConstructor
	parentArrayConstructor ArrayConstructor
}

// SequenceTranslator 选择当前目标的列表或数组构造器。
type SequenceTranslator interface {
	SequenceReceiver(target reflect.Value, tag nbt.HighLevelValueType) (ValueReceiver, error)
}

type EncodeOption struct {
	Sequences SequenceTranslator
	// TagName 默认为 nbt。
	TagName string
}

type GoObjEncoder struct {
	Stack   []Current
	Current Current
	EncodeOption
}

func NewGoObjEncoder(ptrToReceiver any, opt EncodeOption) nbt.EncoderHighLevel {
	return &GoObjEncoder{
		Current: Current{
			PtrToData: ptrToReceiver, sequences: opt.Sequences,
		},
		EncodeOption: opt,
	}
}

func (e *GoObjEncoder) WriteRootTag(tag string, valueType nbt.HighLevelValueType) (err error) {
	if e.TagName == "" {
		e.TagName = "nbt"
	}
	current, err := bindReceiver(e.Current.PtrToData, valueType, e.EncodeOption)
	if err == nil {
		e.Current = current
	}
	return err
}

func ExpandReceiver(ptrToData any, valueType nbt.HighLevelValueType, opt EncodeOption) (ValueReceiver, error) {
	current, err := bindReceiver(ptrToData, valueType, opt)
	return current.ValueReceiver, err
}

// bindReceiver 将字段地址解析到实际接收实例，普通事件和整段字节读取都交给这个实例。
func bindReceiver(ptr any, tag nbt.HighLevelValueType, opt EncodeOption) (Current, error) {
	for {
		current := Current{PtrToData: ptr, sequences: opt.Sequences}
		if receiver, ok := ptr.(EncoderOverride); ok {
			r, err := receiver.GetReceiver(tag)
			current.ValueReceiver = r
			return current, err
		}
		v := reflect.ValueOf(ptr)
		if v.Kind() != reflect.Pointer || v.IsNil() {
			return Current{}, fmt.Errorf("expected a non-nil target pointer, got %T", ptr)
		}
		elem := v.Elem()
		if elem.Kind() == reflect.Pointer {
			if elem.IsNil() {
				elem.Set(reflect.New(elem.Type().Elem()))
			}
			ptr = elem.Interface()
			continue
		}
		var err error
		switch {
		case (tag.IsList() || tag.IsArray()) && opt.Sequences != nil:
			current.ValueReceiver, err = opt.Sequences.SequenceReceiver(elem, tag)
		case elem.Kind() == reflect.Interface:
			current.ValueReceiver, err = ExpandAny(ptr, tag, elem, opt)
		default:
			current.ValueReceiver, err = ExpandPointer(ptr, tag, elem, opt, v.UnsafePointer())
		}
		return current, err
	}
}

func (e *GoObjEncoder) Pop() (err error) {
	if len(e.Stack) == 0 {
		panic("pop on empty stack")
	}
	e.Current = e.Stack[len(e.Stack)-1]
	e.Stack = e.Stack[:len(e.Stack)-1]
	return err
}

func (e *GoObjEncoder) childOptions() EncodeOption {
	opt := e.EncodeOption
	opt.Sequences = e.Current.sequences
	if rule := e.Current.ChildSequences; rule != nil {
		opt.Sequences = rule
	}
	return opt
}

func (e *GoObjEncoder) Push(ptrToData any, receiver ValueReceiver) {
	rule := e.childOptions().Sequences
	e.Stack = append(e.Stack, e.Current)
	e.Current = Current{PtrToData: ptrToData, ValueReceiver: receiver, sequences: rule}
}

// pushTarget 进入子值时继承当前映射，子值自己实现了接收接口时由它处理。
func (e *GoObjEncoder) pushTarget(ptr any, tag nbt.HighLevelValueType) error {
	child, err := bindReceiver(ptr, tag, e.childOptions())
	if err != nil {
		return err
	}
	e.Stack = append(e.Stack, e.Current)
	e.Current = child
	return nil
}

func (e *GoObjEncoder) BeginComplexCompound() error {
	e.Current.aux.emptyCompound = true
	if e.Current.CompoundConstructor == nil {
		return fmt.Errorf("%T cannot accept compound value", e.Current.PtrToData)
	}
	return e.Current.CompoundConstructor.OnResetCompound()
}

func (e *GoObjEncoder) NextCompoundElement() error {
	// 弹出最后一个元素
	if err := e.Pop(); err != nil {
		return err
	}
	return e.Current.CompoundConstructor.OnNextElement()
}

func (e *GoObjEncoder) WriteCompoundTag(tag string, valueType nbt.HighLevelValueType) error {
	e.Current.aux.emptyCompound = false
	ptr, err := e.Current.CompoundConstructor.GetTagPointer(tag, valueType)
	if err != nil {
		return err
	}
	if ptr == nil {
		ptr = &discarded
	}
	return e.pushTarget(ptr, valueType)
}

func (e *GoObjEncoder) EndComplexCompound() error {
	// 弹出最后一个元素
	if !e.Current.aux.emptyCompound {
		if err := e.Pop(); err != nil {
			return err
		}
	} else {
		e.Current.aux.emptyCompound = false
	}
	return e.Current.CompoundConstructor.OnCompoundFinish()
}

func (e *GoObjEncoder) BeginAndEndComplexEmptyList() error {
	if e.Current.ListConstructor == nil {
		return fmt.Errorf("%T cannot accept non typed empty list", e.Current.PtrToData)
	}
	return e.Current.ListConstructor.NonTypedEmptyList()
}

func (e *GoObjEncoder) BeginNonEmptyList(firstElementType nbt.HighLevelValueType, lengthIfKnown int, elementTypeMayChange bool) error {
	if e.Current.ListConstructor == nil {
		return fmt.Errorf("%T cannot accept list", e.Current.PtrToData)
	}
	c := e.Current.ListConstructor
	ptr, err := e.Current.ListConstructor.GetReusableElementPointer(firstElementType, lengthIfKnown, elementTypeMayChange)
	if err != nil {
		return err
	}
	if err := e.pushTarget(ptr, firstElementType); err != nil {
		return err
	}
	e.Current.aux.elementType = firstElementType
	e.Current.aux.parentListConstructor = c
	e.Current.aux.listElementSlot = ptr
	return nil
}

func (e *GoObjEncoder) NextListElement(valueType nbt.HighLevelValueType) error {
	c := e.Current.aux.parentListConstructor
	if err := c.OnNextElement(); err != nil {
		return err
	}
	ptr := e.Current.aux.listElementSlot
	var next any
	if slots, ok := c.(interface{ nextTarget() any }); ok {
		next = slots.nextTarget()
	}
	if next != nil {
		ptr = next
	} else if e.Current.aux.elementType == valueType {
		return nil
	}
	e.Pop()
	if err := e.pushTarget(ptr, valueType); err != nil {
		return err
	}
	e.Current.aux.elementType = valueType
	e.Current.aux.parentListConstructor = c
	e.Current.aux.listElementSlot = ptr
	return nil
}

func (e *GoObjEncoder) EndComplexList() error {
	// 弹出最后一个元素
	if err := e.Pop(); err != nil {
		return err
	}
	return e.Current.ListConstructor.OnListFinish()
}

func (e *GoObjEncoder) BeginComplexArray(valueType nbt.HighLevelValueType, len int) error {
	if e.Current.ArrayConstructor == nil {
		return fmt.Errorf("%T cannot accept array", e.Current.PtrToData)
	}
	ptr, err := e.Current.ArrayConstructor.GetReusableElementPointer(valueType, len)
	if err != nil {
		return err
	}
	c := e.Current.ArrayConstructor
	if err := e.pushTarget(ptr, valueType); err != nil {
		return err
	}
	e.Current.aux.parentArrayConstructor = c
	e.Current.aux.elementType = valueType
	return nil
}

func (e *GoObjEncoder) NextArrayElement() error {
	c := e.Current.aux.parentArrayConstructor
	if err := c.OnNextElement(); err != nil {
		return err
	}
	if slots, ok := c.(interface{ nextTarget() any }); ok {
		if ptr := slots.nextTarget(); ptr != nil {
			tag := e.Current.aux.elementType
			e.Pop()
			if err := e.pushTarget(ptr, tag); err != nil {
				return err
			}
			e.Current.aux.parentArrayConstructor = c
			e.Current.aux.elementType = tag
		}
	}
	return nil
}

func (e *GoObjEncoder) EndComplexArray() error {
	if err := e.Pop(); err != nil {
		return err
	}
	return e.Current.ArrayConstructor.OnArrayFinish()
}

func (e *GoObjEncoder) HasFlag(flag nbt.Flag) bool {
	switch flag {
	case nbt.FLAG_SUPPORT_TYPE_ERASE:
		return e.Current.ListConstructor != nil && e.Current.ListConstructor.HasFlag(flag)
	case nbt.FLAG_OMIT_LIST_LEN:
		return e.Current.ListConstructor != nil && e.Current.ListConstructor.HasFlag(flag)
	case nbt.FLAG_OMIT_ARRAY_LEN:
		return e.Current.ArrayConstructor != nil && e.Current.ArrayConstructor.HasFlag(flag)
	}
	return false
}

func (e *GoObjEncoder) BeginAndEndComplexEmptyTypedList(valueType nbt.HighLevelValueType) error {
	if e.Current.ListConstructor == nil {
		return fmt.Errorf("%T cannot accept list", e.Current.PtrToData)
	}
	return e.Current.ListConstructor.TypedEmptyList(valueType)
}
func (e *GoObjEncoder) BeginAndEndComplexEmptyArray(valueType nbt.HighLevelValueType) error {
	if e.Current.ArrayConstructor == nil {
		return fmt.Errorf("%T cannot accept array", e.Current.PtrToData)
	}
	return e.Current.ArrayConstructor.EmptyArray(valueType)
}

// ConsumeByteArray 将整段字节流交给字段的自定义接收器；普通 slice 沿用逐元素构造。
func (e *GoObjEncoder) ConsumeByteArray(length int, read func([]byte) error) (bool, error) {
	consumer, ok := e.Current.PtrToData.(nbt.ByteArrayConsumer)
	if !ok {
		return false, nil
	}
	return consumer.ConsumeByteArray(length, read)
}
