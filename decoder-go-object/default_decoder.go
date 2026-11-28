package decoder_go_object

import (
	"fmt"
	nbt "neomega-nbt"
	"reflect"
	"sort"
	"strings"
)

func GetDefaultDecoder(orig any, opt DecodeOption) (o DecoderOverride, err error) {
	orig, val, kind, valueType := UnpackAny(orig, opt.IntAsInt64)
	if (kind == reflect.Slice || kind == reflect.Array) && opt.Sequences != nil {
		children := SequenceChildren{opt}
		tag := opt.Sequences.SequenceType(val.Type(), children)
		return opt.Sequences.DecodeSequence(val, tag, children)
	}
	if !valueType.IsValid() {
		err = fmt.Errorf("unaccapt value %v to nbt value type", orig)
		return
	}
	if valueType.IsTrivial() {
		return TrivialValueDecoder{orig, val, kind, valueType, opt.IntAsInt64}, nil
	}
	if valueType.IsArray() {
		return ArrayValueDecoder{val: val, arrayValueType: valueType}, nil
	}
	if valueType.IsList() {
		return ListValueDecoder{val, SequenceChildren{opt}}, nil
	}
	if valueType.IsCompound() {
		if kind == reflect.Map {
			return MapValueDecoder{val: val, opt: opt}, nil
		}
		return StructValueDecoder{val: val, opt: opt, root: true}, nil
	}
	return nil, fmt.Errorf("unaccapt value %v to nbt value type", orig)
}

// 将一个 any 类型去除指针化，并获得 go 的反射值，类型和 nbt 类型
func UnpackAny(orig any, intAsInt64 bool) (any, reflect.Value, reflect.Kind, nbt.HighLevelValueType) {
	val := reflect.ValueOf(orig)
	kind := val.Kind()
	for val.Kind() == reflect.Pointer {
		if val.IsNil() {
			return nil, reflect.Value{}, reflect.Invalid, nbt.Invalid
		}
		val = val.Elem()
		orig = val.Interface()
		if val.Kind() == reflect.Interface {
			val = reflect.ValueOf(orig)
		}
		kind = val.Kind()
	}
	vt := ReflectKindToHighLevelValueType(kind, func() reflect.Type { return val.Type() }, intAsInt64)
	return orig, val, kind, vt
}

type TrivialValueDecoder struct {
	orig       any
	val        reflect.Value
	kind       reflect.Kind
	valueType  nbt.HighLevelValueType
	intAsInt64 bool
}

func (d TrivialValueDecoder) GetNBType() nbt.HighLevelValueType {
	return d.valueType
}

func (d TrivialValueDecoder) DecodeTo(valuePos nbt.ValuePos, encoder nbt.EncoderHighLevel, _ GetDecoderFunc) error {
	return WriteTrivialReflectValue(d.kind, d.val, encoder, valuePos, d.intAsInt64)
}

type ListValueDecoder struct {
	val      reflect.Value
	children SequenceChildren
}

func (ListValueDecoder) GetNBType() nbt.HighLevelValueType {
	return nbt.ComplexList
}

func (d ListValueDecoder) DecodeTo(_ nbt.ValuePos, encoder nbt.EncoderHighLevel, decodeChild GetDecoderFunc) error {
	if ok, err := HighLevelDecodeListToFastPath(d.val, encoder); ok {
		return err
	}
	var declared nbt.HighLevelValueType
	if d.val.Len() == 0 {
		declared = d.children.TypeOf(d.val.Type().Elem())
	}
	return WriteSequence(d.val, nbt.ComplexList, declared, encoder, decodeChild)
}

// StaticValueType 推断空列表的元素声明，不为嵌套数组构造假数据。接口元素没有静态声明。
func StaticValueType(t reflect.Type, opt DecodeOption) nbt.HighLevelValueType {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	// 接管值的标签由实例给出，空列表里没有可供询问的元素。
	if t.Kind() == reflect.Interface || hasDecoderOverride(t) {
		return nbt.Invalid
	}
	if (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) && opt.Sequences != nil {
		return opt.Sequences.SequenceType(t, SequenceChildren{opt})
	}
	return ReflectKindToHighLevelValueType(t.Kind(), func() reflect.Type { return t }, opt.IntAsInt64)
}

// NewSequenceDecoder 将已选定的容器标签与当前 Go 序列绑定，子值继续由调用方提供的规则读取。
func NewSequenceDecoder(v reflect.Value, tag nbt.HighLevelValueType, children SequenceChildren) (DecoderOverride, error) {
	if tag.IsList() {
		return ListValueDecoder{v, children}, nil
	}
	if tag.IsArray() {
		return ArrayValueDecoder{val: v, arrayValueType: tag}, nil
	}
	return nil, fmt.Errorf("unsupported sequence %s for %s", tag, v.Type())
}

// WriteSequence 把各元素交给子解码器。声明为空时由首元素决定二进制列表头，支持异型的接收端可继续接受不同类型。
func WriteSequence(values reflect.Value, tag, declared nbt.HighLevelValueType, dst nbt.EncoderHighLevel, child GetDecoderFunc) error {
	array := tag.IsArray()
	if array {
		declared = tag.ArrayElement()
	} else if !tag.IsList() {
		return fmt.Errorf("invalid sequence tag %v", tag)
	}
	if declared != nbt.Invalid && declared.LowLevelType() == nbt.TagEnd {
		return fmt.Errorf("invalid list element tag %v", declared)
	}
	n := values.Len()
	if n == 0 {
		if array {
			return dst.BeginAndEndComplexEmptyArray(declared)
		}
		if declared == nbt.Invalid {
			return dst.BeginAndEndComplexEmptyList()
		}
		return dst.BeginAndEndComplexEmptyTypedList(declared)
	}
	element := values.Type().Elem()
	dynamic := element.Kind() == reflect.Interface || hasDecoderOverride(element)
	mixed := !array && declared == nbt.Invalid && dynamic && dst.HasFlag(nbt.FLAG_SUPPORT_TYPE_ERASE)
	pos := nbt.ValuePosList
	if array {
		pos = nbt.ValuePosArray
	}
	for i := range n {
		d, err := child(valueSource(values.Index(i)))
		if err != nil {
			return err
		}
		t := d.GetNBType()
		if t.LowLevelType() == nbt.TagEnd {
			return fmt.Errorf("invalid sequence element %d", i)
		}
		if i == 0 && declared == nbt.Invalid {
			declared = t
		}
		if !mixed && t != declared {
			return fmt.Errorf("sequence element %d is %s, expected %s", i, t, declared)
		}
		switch {
		case i == 0 && array:
			err = dst.BeginComplexArray(declared, n)
		case i == 0:
			err = dst.BeginNonEmptyList(declared, n, mixed)
		case array:
			err = dst.NextArrayElement()
		default:
			err = dst.NextListElement(t)
		}
		if err != nil {
			return err
		}
		if err = d.DecodeTo(pos, dst, child); err != nil {
			return err
		}
	}
	if array {
		return dst.EndComplexArray()
	}
	return dst.EndComplexList()
}

type ArrayValueDecoder struct {
	val            reflect.Value
	arrayValueType nbt.HighLevelValueType
}

func (d ArrayValueDecoder) GetNBType() nbt.HighLevelValueType {
	return d.arrayValueType
}

func (d ArrayValueDecoder) DecodeTo(_ nbt.ValuePos, encoder nbt.EncoderHighLevel, child GetDecoderFunc) error {
	val := d.val
	if hasDecoderOverride(val.Type().Elem()) || val.Type().Elem().Kind() == reflect.Interface {
		return WriteSequence(val, d.arrayValueType, nbt.Invalid, encoder, child)
	}
	n := val.Len()
	et, write := GetArrayElementWritor(val, encoder)
	if et != d.arrayValueType.ArrayElement() {
		return WriteSequence(val, d.arrayValueType, nbt.Invalid, encoder, child)
	}
	if n == 0 {
		return encoder.BeginAndEndComplexEmptyArray(et)
	}
	if err := encoder.BeginComplexArray(et, n); err != nil {
		return err
	}
	for i := range n {
		if i != 0 {
			if err := encoder.NextArrayElement(); err != nil {
				return err
			}
		}
		if err := write(i); err != nil {
			return err
		}
	}
	return encoder.EndComplexArray()
}

type StructValueDecoder struct {
	val    reflect.Value
	opt    DecodeOption
	root   bool
	shared *StructValueDecoderShared
}

type StructValueDecoderShared struct {
	isFirst bool
}

func (StructValueDecoder) GetNBType() nbt.HighLevelValueType {
	return nbt.ComplexCompound
}

func (d StructValueDecoder) DecodeTo(_ nbt.ValuePos, encoder nbt.EncoderHighLevel, getDecoder GetDecoderFunc) error {
	if d.shared == nil {
		d.shared = &StructValueDecoderShared{
			isFirst: true,
		}
	}
	root := d.root
	val := d.val
	if root {
		if err := encoder.BeginComplexCompound(); err != nil {
			return err
		}
	}

	for i := 0; i < val.NumField(); i++ {
		fieldType := val.Type().Field(i)
		if fieldType.PkgPath != "" {
			continue
		}
		fieldValue := val.Field(i)

		rawTag := fieldType.Tag.Get(d.opt.TagName)
		if rawTag == "-" {
			continue
		}
		if fieldType.Anonymous && !hasDecoderOverride(fieldType.Type) {
			embedded := fieldValue
			if embedded.Kind() == reflect.Pointer && embedded.Type().Elem().Kind() == reflect.Struct {
				if embedded.IsNil() {
					continue
				}
				embedded = embedded.Elem()
			}
			if embedded.Kind() == reflect.Struct {
				group := StructValueDecoder{val: embedded, opt: d.opt, shared: d.shared}
				if err := group.DecodeTo(nbt.ValuePosCompoundOrRoot, encoder, getDecoder); err != nil {
					return err
				}
				continue
			}
		}
		// 2. 解析主名和选项
		name := rawTag
		opts := ""

		if i := strings.IndexByte(rawTag, ','); i >= 0 {
			name = rawTag[:i]
			opts = rawTag[i+1:]
		}

		// 3. omitempty 处理
		if strings.Contains(opts, "omitempty") {
			if reflect.DeepEqual(
				fieldValue.Interface(),
				reflect.Zero(fieldValue.Type()).Interface(),
			) {
				continue
			}
		}

		// 4. 确定最终 tag 名
		tagName := name
		if tagName == "" {
			tagName = fieldType.Name
		}
		if d.shared.isFirst {
			d.shared.isFirst = false
		} else {
			if err := encoder.NextCompoundElement(); err != nil {
				return err
			}
		}
		decodedElem, err := getDecoder(valueSource(fieldValue))
		if err != nil {
			return err
		}
		if err := encoder.WriteCompoundTag(tagName, decodedElem.GetNBType()); err != nil {
			return err
		}
		if err := decodedElem.DecodeTo(nbt.ValuePosCompoundOrRoot, encoder, getDecoder); err != nil {
			return err
		}
	}
	if root {
		if err := encoder.EndComplexCompound(); err != nil {
			return err
		}
	}
	return nil
}

type MapValueDecoder struct {
	val reflect.Value
	opt DecodeOption
}

func (MapValueDecoder) GetNBType() nbt.HighLevelValueType {
	return nbt.ComplexCompound
}

func (d MapValueDecoder) DecodeTo(_ nbt.ValuePos, encoder nbt.EncoderHighLevel, getDecoder GetDecoderFunc) error {
	if d.opt.SortMapKey {
		return d.DecodeToSort(encoder, getDecoder)
	}
	return d.DecodeToUnsort(encoder, getDecoder)
}

func (d MapValueDecoder) WriteElem(key string, elem any, encoder nbt.EncoderHighLevel, getDecoder GetDecoderFunc) error {
	decodedElem, err := getDecoder(elem)
	if err != nil {
		return err
	}
	if err := encoder.WriteCompoundTag(key, decodedElem.GetNBType()); err != nil {
		return err
	}
	if err := decodedElem.DecodeTo(nbt.ValuePosCompoundOrRoot, encoder, getDecoder); err != nil {
		return err
	}
	return nil
}

func (d MapValueDecoder) DecodeToUnsort(encoder nbt.EncoderHighLevel, getDecoder GetDecoderFunc) error {
	if err := encoder.BeginComplexCompound(); err != nil {
		return err
	}
	stringK := true
	if d.val.Type().Key().Kind() != reflect.String {
		stringK = false
	}
	iter := d.val.MapRange()
	// take data
	first := true
	for iter.Next() {
		if first {
			first = false
		} else {
			if err := encoder.NextCompoundElement(); err != nil {
				return err
			}
		}
		key := ""
		if stringK {
			key = iter.Key().String()
		} else {
			key = fmt.Sprintf("%v", iter.Key().Interface())
		}
		ev := iter.Value().Interface()
		if err := d.WriteElem(key, ev, encoder, getDecoder); err != nil {
			return err
		}
	}
	if err := encoder.EndComplexCompound(); err != nil {
		return err
	}
	return nil
}

func (d MapValueDecoder) DecodeToSort(encoder nbt.EncoderHighLevel, getDecoder GetDecoderFunc) error {
	if err := encoder.BeginComplexCompound(); err != nil {
		return err
	}
	stringK := true
	if d.val.Type().Key().Kind() != reflect.String {
		stringK = false
	}

	// 1. 收集所有 key（以字符串形式作为排序依据）
	keys := make([]string, 0, d.val.Len())
	keyMap := make(map[string]reflect.Value, d.val.Len())

	iter := d.val.MapRange()
	for iter.Next() {
		var k string
		if stringK {
			k = iter.Key().String()
		} else {
			k = fmt.Sprintf("%v", iter.Key().Interface())
		}
		keys = append(keys, k)
		keyMap[k] = iter.Key()
	}

	// 2. 按字母序排序
	sort.Strings(keys)

	// 3. 按排序后的顺序访问
	for i, k := range keys {
		if i > 0 {
			if err := encoder.NextCompoundElement(); err != nil {
				return err
			}
		}

		origKey := keyMap[k]
		ev := d.val.MapIndex(origKey).Interface()
		if err := d.WriteElem(k, ev, encoder, getDecoder); err != nil {
			return err
		}
	}
	if err := encoder.EndComplexCompound(); err != nil {
		return err
	}
	return nil
}

// 可寻址的字段和切片元素直接使用实际地址，让写出规则能读取实例自身的配置。
func valueSource(v reflect.Value) any {
	if v.CanAddr() && v.Addr().Type().Implements(reflect.TypeFor[DecoderOverride]()) {
		return v.Addr().Interface()
	}
	return v.Interface()
}
func hasDecoderOverride(t reflect.Type) bool {
	return t.Implements(reflect.TypeFor[DecoderOverride]()) || reflect.PointerTo(t).Implements(reflect.TypeFor[DecoderOverride]())
}
