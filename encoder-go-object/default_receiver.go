package encoder_go_object

import (
	"fmt"
	nbt "neomega-nbt"
	"reflect"
	"strings"
	"unsafe"
)

func ExpandPointer(ptrToData any, valueType nbt.HighLevelValueType, val reflect.Value, opt EncodeOption, ptr unsafe.Pointer) (vr ValueReceiver, err error) {
	if valueType.IsTrivial() {
		vr.TrivialValReceiver, err = GetTrivialReceiver(ptrToData, valueType, val, ptr)
		return
	}
	switch valueType {
	case nbt.ComplexCompound:
		switch vk := val.Kind(); vk {
		case reflect.Struct:
			vr.CompoundConstructor = NewPtrStructCompoundConstructor(val, opt)
			return
		case reflect.Map:
			vr.CompoundConstructor = NewPtrMapCompoundConstructor(val, opt)
			return
		}
		return
	case nbt.ComplexList:
		vr.ListConstructor = NewPtrListConstructor(val)
		return
	case nbt.ComplexByteArray, nbt.ComplexLongArray, nbt.ComplexIntArray:
		vr.ArrayConstructor = NewPtrArrayConstructor(val)
		return
	}
	return vr, fmt.Errorf("cannot encode %v to %T", valueType, ptrToData)
}

func ExpandAny(ptrToData any, valueType nbt.HighLevelValueType, val reflect.Value, opt EncodeOption) (vr ValueReceiver, err error) {
	if valueType.IsTrivial() {
		vr.TrivialValReceiver = func(v any, i64 int64) error {
			val.Set(reflect.ValueOf(v))
			return nil
		}
		return
	}
	switch valueType {
	case nbt.ComplexCompound:
		vr.CompoundConstructor = NewAnyCompoundConstructor(val, opt)
		return
	case nbt.ComplexList:
		vr.ListConstructor = NewAnyListConstructor(val, false)
		return
	case nbt.ComplexByteArray, nbt.ComplexLongArray, nbt.ComplexIntArray:
		vr.ArrayConstructor = NewAnyArrayConstructor(val, false, false)
		return
	}
	return vr, fmt.Errorf("cannot encode %v to %T", valueType, ptrToData)
}

type PtrMapCompoundConstructor struct {
	value       reflect.Value
	lastTag     string
	keyType     reflect.Type
	elementType reflect.Type
	lastValue   reflect.Value
	opt         EncodeOption
}

func NewPtrMapCompoundConstructor(val reflect.Value, opt EncodeOption) CompoundConstructor {
	return &PtrMapCompoundConstructor{value: val, opt: opt}
}

type AnyCompoundConstructor struct {
	PtrMapCompoundConstructor
	anyRV reflect.Value
}

func NewAnyCompoundConstructor(rv reflect.Value, opt EncodeOption) CompoundConstructor {
	return &AnyCompoundConstructor{
		PtrMapCompoundConstructor: PtrMapCompoundConstructor{opt: opt},
		anyRV:                     rv,
	}
}
func (c *PtrMapCompoundConstructor) OnResetCompound() error {
	valType := c.value.Type()
	m := reflect.MakeMap(valType)
	c.value.Set(m)
	c.elementType = valType.Elem()
	c.keyType = valType.Key()
	c.lastValue = reflect.Value{}
	return nil
}

func (c *AnyCompoundConstructor) OnResetCompound() error {
	value := new(map[string]any)
	rm := reflect.ValueOf(value).Elem()
	c.PtrMapCompoundConstructor.value = rm
	return c.PtrMapCompoundConstructor.OnResetCompound()
}
func (c *AnyCompoundConstructor) OnCompoundFinish() error {
	if err := c.PtrMapCompoundConstructor.OnCompoundFinish(); err != nil {
		return err
	}
	c.anyRV.Set(c.PtrMapCompoundConstructor.value)
	return nil
}

func (c *PtrMapCompoundConstructor) GetTagPointer(tag string, valueType nbt.HighLevelValueType) (any, error) {
	c.lastTag = tag
	c.lastValue = reflect.New(c.elementType)
	return c.lastValue.Interface(), nil
}

func (c *PtrMapCompoundConstructor) OnNextElement() error {
	key := reflect.New(c.keyType).Elem()
	key.SetString(c.lastTag)
	c.value.SetMapIndex(key, c.lastValue.Elem())
	return nil
}

func (c *PtrMapCompoundConstructor) OnCompoundFinish() error {
	if !c.lastValue.IsValid() {
		return nil
	}
	key := reflect.New(c.keyType).Elem()
	key.SetString(c.lastTag)
	c.value.SetMapIndex(key, c.lastValue.Elem())
	return nil
}

type PtrStructCompoundConstructor struct {
	value        reflect.Value
	previous     reflect.Value
	taggedFields map[string]reflect.StructField
	opt          EncodeOption
}

func NewPtrStructCompoundConstructor(val reflect.Value, opt EncodeOption) CompoundConstructor {
	// val 必须是 struct
	return &PtrStructCompoundConstructor{
		value: val,
		opt:   opt,
	}
}
func (c *PtrStructCompoundConstructor) OnResetCompound() error {
	// 先保留原字段的实例配置。只把输入中出现的字段交给原接收器，缺失字段仍取零值。
	c.previous = reflect.Value{}
	if !c.value.IsZero() {
		c.previous = reflect.New(c.value.Type()).Elem()
		c.previous.Set(c.value)
		c.value.SetZero()
	}
	return nil
}
func (c *PtrStructCompoundConstructor) GetTagPointer(
	tag string,
	valueType nbt.HighLevelValueType,
) (any, error) {

	t := c.value.Type()
	f, found := t.FieldByName(tag)
	if !found || f.Tag.Get(c.opt.TagName) != "" {
		if c.taggedFields == nil {
			c.taggedFields = make(map[string]reflect.StructField)
			// 只为按标签查找的结构体建立索引；提升字段的路径也保留在 StructField 中。
			for _, candidate := range reflect.VisibleFields(t) {
				if candidate.PkgPath != "" {
					continue
				}
				name, _, _ := strings.Cut(candidate.Tag.Get(c.opt.TagName), ",")
				if name == "-" {
					continue
				}
				if name == "" {
					name = candidate.Name
				}
				if _, exists := c.taggedFields[name]; !exists {
					c.taggedFields[name] = candidate
				}
			}
		}
		f, found = c.taggedFields[tag]
	}
	if !found {
		return nil, nil
	}
	v := c.value
	for _, index := range f.Index {
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				if !v.CanSet() {
					return nil, fmt.Errorf("field %s cannot be set", tag)
				}
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(index)
	}
	if !v.CanSet() {
		return nil, fmt.Errorf("field %s cannot be set", tag)
	}
	if c.previous.IsValid() {
		if old, err := c.previous.FieldByIndexErr(f.Index); err == nil {
			v.Set(old)
		}
	}
	return v.Addr().Interface(), nil
}

func (c *PtrStructCompoundConstructor) OnNextElement() error    { return nil }
func (c *PtrStructCompoundConstructor) OnCompoundFinish() error { return nil }

// sequenceTarget 保存当前元素，等到 Next 或 Finish 才提交。List 和数值数组共享这一生命周期。
type sequenceTarget struct {
	dst     reflect.Value
	items   reflect.Value
	element reflect.Value
	index   int
	indexed bool
}

func (s *sequenceTarget) begin(length int) (any, error) {
	s.index = 0
	switch s.dst.Kind() {
	case reflect.Array:
		if s.dst.Len() < length {
			return nil, fmt.Errorf("sequence length %d exceeds %s", length, s.dst.Type())
		}
		s.items = s.dst
	case reflect.Slice:
		s.items = reflect.MakeSlice(s.dst.Type(), length, length)
	default:
		return nil, fmt.Errorf("%s cannot receive a sequence", s.dst.Type())
	}
	et := s.dst.Type().Elem()
	s.indexed = needsElementSlot(et)
	if s.indexed && (s.items.Kind() == reflect.Slice || s.items.Len() > 0) {
		return s.nextTarget(), nil
	}
	s.element = reflect.New(et).Elem()
	return s.element.Addr().Interface(), nil
}

func (s *sequenceTarget) OnNextElement() error {
	if !s.indexed {
		if s.index < s.items.Len() {
			s.items.Index(s.index).Set(s.element)
		} else {
			s.items = reflect.Append(s.items, s.element)
		}
	}
	s.index++
	return nil
}

// 这些元素可以自带接收器或嵌套接收器，必须把实际槽位交给构造器。
func needsElementSlot(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.Struct, reflect.Slice, reflect.Array:
		return true
	default:
		return reflect.PointerTo(t).Implements(reflect.TypeFor[EncoderOverride]())
	}
}

// 普通标量返回 nil，允许复用接收器。自定义元素按下标取得各自的接收实例。
func (s *sequenceTarget) nextTarget() any {
	if !s.indexed {
		return nil
	}
	if s.index == s.items.Len() {
		s.items = reflect.Append(s.items, reflect.Zero(s.items.Type().Elem()))
	}
	slot := s.items.Index(s.index)
	if s.dst.Kind() == reflect.Slice && s.index < s.dst.Len() {
		slot.Set(s.dst.Index(s.index))
	}
	return slot.Addr().Interface()
}

func (s *sequenceTarget) finish() error {
	if s.dst.Kind() == reflect.Slice {
		s.dst.Set(s.items.Slice(0, s.index))
	}
	return nil
}

func (s *sequenceTarget) end() error {
	if err := s.OnNextElement(); err != nil {
		return err
	}
	return s.finish()
}

type PtrListConstructor struct{ sequenceTarget }

func NewPtrListConstructor(rv reflect.Value) ListConstructor {
	return &PtrListConstructor{sequenceTarget{dst: rv}}
}
func (c *PtrListConstructor) NonTypedEmptyList() error {
	if _, err := c.begin(0); err != nil {
		return err
	}
	return c.finish()
}
func (c *PtrListConstructor) HasFlag(f nbt.Flag) bool {
	switch f {
	case nbt.FLAG_OMIT_LIST_LEN:
		return c.dst.Kind() == reflect.Slice
	case nbt.FLAG_SUPPORT_TYPE_ERASE:
		return (c.dst.Kind() == reflect.Slice || c.dst.Kind() == reflect.Array) && c.dst.Type().Elem().Kind() == reflect.Interface
	}
	return false
}
func (c *PtrListConstructor) GetReusableElementPointer(_ nbt.HighLevelValueType, length int, mixed bool) (any, error) {
	if mixed && !c.HasFlag(nbt.FLAG_SUPPORT_TYPE_ERASE) {
		return nil, fmt.Errorf("%s cannot receive mixed list elements", c.dst.Type())
	}
	return c.begin(length)
}
func (c *PtrListConstructor) OnListFinish() error { return c.end() }

type AnyListConstructor struct {
	elementType func(nbt.HighLevelValueType, bool, bool) reflect.Type
	PtrListConstructor
	anyRV reflect.Value
}

func NewAnyListConstructor(rv reflect.Value, signedByte bool) ListConstructor {
	return NewMappedListConstructor(rv, func(tag nbt.HighLevelValueType, empty, mixed bool) reflect.Type {
		return nativeListElement(tag, empty, mixed, signedByte)
	})
}

// NewMappedListConstructor 用选定的 Go 元素类型构造动态列表。empty 表示已知为空，mixed 表示允许后续变型。
func NewMappedListConstructor(rv reflect.Value, choose func(nbt.HighLevelValueType, bool, bool) reflect.Type) ListConstructor {
	return &AnyListConstructor{
		PtrListConstructor: PtrListConstructor{sequenceTarget{dst: rv}},
		anyRV:              rv, elementType: choose,
	}
}

func (c *AnyListConstructor) NonTypedEmptyList() error {
	// 接收器会被列表元素复用；暂存切片可能仍是上一项的具体类型，空值应直接交给调用方。
	c.anyRV.Set(reflect.ValueOf([]any{}))
	return nil
}

func (c *AnyListConstructor) HasFlag(flag nbt.Flag) bool {
	switch flag {
	case nbt.FLAG_OMIT_LIST_LEN:
		return true // 这个实现支持动态扩容，所以不必准确报告 list 长度
	case nbt.FLAG_SUPPORT_TYPE_ERASE:
		return true
	default:
		return false
	}
}

func (c *AnyListConstructor) GetReusableElementPointer(valueType nbt.HighLevelValueType, len int, elementTypeMayChange bool) (any, error) {
	return c.start(valueType, len, elementTypeMayChange, false)
}

func (c *AnyListConstructor) start(tag nbt.HighLevelValueType, length int, mixed, empty bool) (any, error) {
	et := c.elementType(tag, empty, mixed)
	c.dst = reflect.New(reflect.SliceOf(et)).Elem()
	return c.PtrListConstructor.GetReusableElementPointer(tag, length, mixed)
}

// nativeListElement 为普通列表选 Go 元素类型。空列表须用静态类型保存列表头，内层数组以零长数组代表其标签。
func nativeListElement(tag nbt.HighLevelValueType, empty, mixed, signedByte bool) reflect.Type {
	if mixed {
		return reflect.TypeFor[any]()
	}
	switch tag {
	case nbt.TrivialByte:
		if signedByte {
			return reflect.TypeFor[int8]()
		}
		return reflect.TypeFor[byte]()
	case nbt.TrivialInt:
		return reflect.TypeFor[int32]()
	case nbt.TrivialLong:
		return reflect.TypeFor[int64]()
	case nbt.TrivialShort:
		return reflect.TypeFor[int16]()
	case nbt.TrivialFloat:
		return reflect.TypeFor[float32]()
	case nbt.TrivialDouble:
		return reflect.TypeFor[float64]()
	case nbt.TrivialString:
		return reflect.TypeFor[string]()
	case nbt.ComplexCompound:
		return reflect.TypeFor[map[string]any]()
	}
	if empty {
		switch tag {
		case nbt.ComplexList:
			return reflect.TypeFor[[]any]()
		case nbt.ComplexByteArray:
			if signedByte {
				return reflect.TypeFor[[0]int8]()
			}
			return reflect.TypeFor[[0]byte]()
		case nbt.ComplexIntArray:
			return reflect.TypeFor[[0]int32]()
		case nbt.ComplexLongArray:
			return reflect.TypeFor[[0]int64]()
		}
	}
	return reflect.TypeFor[any]()
}

func (c *AnyListConstructor) OnListFinish() error {
	if err := c.PtrListConstructor.OnListFinish(); err != nil {
		return err
	}
	c.anyRV.Set(c.dst)
	return nil
}

type PtrArrayConstructor struct{ sequenceTarget }

func NewPtrArrayConstructor(rv reflect.Value) ArrayConstructor {
	return &PtrArrayConstructor{sequenceTarget{dst: rv}}
}
func (c *PtrArrayConstructor) HasFlag(f nbt.Flag) bool {
	return f == nbt.FLAG_OMIT_ARRAY_LEN && c.dst.Kind() == reflect.Slice
}
func (c *PtrArrayConstructor) GetReusableElementPointer(_ nbt.HighLevelValueType, length int) (any, error) {
	return c.begin(length)
}
func (c *PtrArrayConstructor) OnArrayFinish() error { return c.end() }

type AnyArrayConstructor struct {
	PtrArrayConstructor
	anyRV      reflect.Value
	isSlice    bool
	signedByte bool
}

func NewAnyArrayConstructor(rv reflect.Value, asSlice, signedByte bool) ArrayConstructor {
	return &AnyArrayConstructor{anyRV: rv, isSlice: asSlice, signedByte: signedByte}
}
func (c *AnyArrayConstructor) GetReusableElementPointer(tag nbt.HighLevelValueType, length int) (any, error) {
	et := nativeListElement(tag, false, false, c.signedByte)
	var t reflect.Type
	if c.isSlice {
		t = reflect.SliceOf(et)
	} else {
		t = reflect.ArrayOf(length, et)
	}
	c.dst = reflect.New(t).Elem()
	return c.begin(length)
}

func (c *AnyArrayConstructor) HasFlag(flag nbt.Flag) bool {
	switch flag {
	case nbt.FLAG_OMIT_ARRAY_LEN:
		return c.isSlice // 这个实现支持动态扩容，所以不必准确报告 array 长度
	default:
		return false
	}
}

func (c *AnyArrayConstructor) OnArrayFinish() error {
	if err := c.PtrArrayConstructor.OnArrayFinish(); err != nil {
		return err
	}
	c.anyRV.Set(c.dst)
	return nil
}

// Empty sequences bypass the pending-element commit in OnListFinish/OnArrayFinish.
func (c *PtrListConstructor) TypedEmptyList(valueType nbt.HighLevelValueType) error {
	if _, err := c.GetReusableElementPointer(valueType, 0, false); err != nil {
		return err
	}
	return c.finish()
}
func (c *AnyListConstructor) TypedEmptyList(valueType nbt.HighLevelValueType) error {
	if _, err := c.start(valueType, 0, false, true); err != nil {
		return err
	}
	if err := c.finish(); err != nil {
		return err
	}
	c.anyRV.Set(c.dst)
	return nil
}
func (c *PtrArrayConstructor) EmptyArray(valueType nbt.HighLevelValueType) error {
	if _, err := c.GetReusableElementPointer(valueType, 0); err != nil {
		return err
	}
	return c.finish()
}
func (c *AnyArrayConstructor) EmptyArray(valueType nbt.HighLevelValueType) error {
	if _, err := c.GetReusableElementPointer(valueType, 0); err != nil {
		return err
	}
	if err := c.finish(); err != nil {
		return err
	}
	c.anyRV.Set(c.dst)
	return nil
}
