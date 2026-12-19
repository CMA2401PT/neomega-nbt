# neomega-nbt

`neomega-nbt` 是一个 Go 数据转换库，用于在 Minecraft 二进制 NBT、文本 SNBT 与 Go 对象之间传递带类型的树形数据。核心设计是把转换拆分为“读取端发出操作”和“生成端消费操作”两层：例如把 NBT 转成 SNBT 时，二进制读取器可以直接驱动文本生成器，不必先构造完整的中间 `map[string]any` 数据树。

日常业务调用直接从 `presets/v1` 进入；需要自定义格式、编码或接收器时，再进入根包及对应的 `decoder-*` / `encoder-*` 子包。

## 模块入口地图

| 包路径 | 角色与职责 | 推荐入口 | 数据流方向与扩展位置 |
|---|---|---|---|
| `neomega-nbt`（根包） | 公共操作协议、标签类型、能力标志与流式字节数组接口（见 `doc.go`） | `Encoder`、`EncoderHighLevel`、`TagType`、`HighLevelValueType`、`ValuePos`、`Flag`、`ByteArrayConsumer` | 位于最底层，被所有编解码器与适配层引用；不依赖任何子包 |
| `presets/v1` | 面向业务调用者的现成转换与文档编辑门面 | `EncodeToNBTBytes`、`DecodeFromNBTBytes`、`EncodeToNBT`、`DecodeFromNBT`、`EncodeToSNBT`、`DecodeFromSNBT`、`NBTToSNBT`、`SNBTToNBT`、`ConvertNBT`、`DecodeDocument`、`ReadDocument`、`EncodeDocument`、`DecodeDocuments`、`EncodeDocuments` | 负责组合读取端、必要的 shim 适配器和生成端，默认使用 `seqtrans.GopherTunnel{}` |
| `decoder-nbt` | 二进制 NBT 读取端 | `Decode`、`DecodeFromIOReader`、`DecodeFromBytes`、`LittleEndian`、`BigEndian`、`NetworkLittleEndian` | 读取字节流并向 `nbt.Encoder` 发出低层顺序操作 |
| `encoder-nbt` | 二进制 NBT 生成端 | `NewEncoder`、`NewEncoderFromIOWriter`、`NewEncoderToBytes`、`LittleEndian`、`BigEndian`、`NetworkLittleEndian` | 实现 `nbt.Encoder` 与 `nbt.ByteArrayConsumer`，按指定编码写出字节 |
| `decoder-snbt` | 文本 SNBT 读取端 | `DecodeSnbtTo`、`DecodeSnbtValue`、`DecodeOption` | 解析 SNBT 并向 `nbt.EncoderHighLevel` 发出高层容器事件，返回未消费的后缀字节 |
| `encoder-snbt` | 文本 SNBT 生成端 | `NewEncoder`、`NewEncoderFromIOWriter`、`NewEncoderToBytes`、`SnbtEncoderHighLevel` | 实现 `nbt.EncoderHighLevel`，将高层事件直接格式化为 SNBT |
| `decoder-go-object` | Go 对象读取端（写出 NBT/SNBT 的源端） | `HighLevelDecodeTo`、`DecodeOption`、`DecoderOverride`、`SequenceTranslator` | 通过反射或自定义 `DecoderOverride` 遍历 Go 值，发出高层事件 |
| `encoder-go-object` | Go 对象生成端（读入 Go 的目标端） | `NewGoObjEncoder`、`EncodeOption`、`EncoderOverride`、`ValueReceiver`、`CompoundConstructor`、`ListConstructor`、`ArrayConstructor` | 实现 `nbt.EncoderHighLevel`，把高层事件写入结构体、map、切片或自定义接收器 |
| `decoder-shim` | 高层转低层适配器 | `NewDecoderShim`、`DecoderShim` | 把 `nbt.EncoderHighLevel` 事件展开为 `nbt.Encoder` 低层顺序操作 |
| `encoder-shim` | 低层转高层适配器 | `NewEncoderShim`、`EncoderShim`、`VoidEncoderHighLevel` | 用状态机栈补出容器边界，把 `nbt.Encoder` 顺序操作提升为高层事件 |
| `go-seq-trans` | Go 序列与 NBT List/数值数组双向映射 | `GopherTunnel`、`GoMC`、`Explicit`、`Sequence` | 通过选项字段 `Sequences` 注入 `decoder-go-object` 与 `encoder-go-object` |
| `seq-io` | 字节流读写抽象与定长数值缓冲 | `Reader`、`Writer`、`NewOffsetReader`、`NewOffsetWriter`、`NewByteReaderFromBytes`、`NewSliceGrowWriter`、`ReadFixed`、`WriteFixed` | 为二进制编码层提供完整读写原语，不依赖业务或协议层 |

命名约定：包名中的 `decoder-*` 和 `encoder-*` 始终按数据流方向命名。`decoder-go-object` 读取 Go 对象并向外发射操作，`encoder-go-object` 消费操作并构造 Go 对象。因此“将 NBT 解码进 Go 对象”的数据路径是 `decoder-nbt` 经 `encoder-shim` 进入 `encoder-go-object`。

## 快速运行示例

模块路径为 `neomega-nbt`，要求 Go 1.25.5。在本模块目录下运行：

```sh
go run ./examples/roundtrip
```

[`examples/roundtrip/main.go`](examples/roundtrip/main.go) 将带 `nbt` 标签的结构体编码为小端 NBT，再读回结构体并输出 SNBT：

```text
{"name": "stone", "level": 3}
```

编辑带根名称的未知字段文档时，运行第二个示例：

```sh
go run ./examples/document
```

[`examples/document/main.go`](examples/document/main.go) 创建大端 `Document`，修改后写回，同时演示 Int List 与 IntArray 的区别：

```text
根名称：Level
{"array": [I; 1, 2, 3], "level": 4, "list": [1, 2, 3]}
```

## 常用转换入口

下表中的二进制 NBT 数据均为未压缩的单个根值；文件压缩层和文件头由调用者自行处理。

| 需求 | `presets/v1` 入口 |
|---|---|
| Go 转 NBT 字节 | `EncodeToNBTBytes(data, OptEncodeToNBT)` |
| NBT 字节转 Go | `DecodeFromNBTBytes(data, ptr, OptDecodeFromNBT)` |
| Go 转 NBT 流 | `EncodeToNBT(data, writer, OptEncodeToNBT)` |
| NBT 流转 Go | `DecodeFromNBT(reader, ptr, OptDecodeFromNBT)` |
| Go 转 SNBT 文本 | `EncodeToSNBT(data, OptEncodeToSNBT)` |
| SNBT 文本转 Go | `DecodeFromSNBT(text, ptr, OptDecodeFromSNBT)` |
| NBT 字节转 SNBT 文本 | `NBTToSNBT(data, encoding)` |
| SNBT 文本转 NBT 字节 | `SNBTToNBT(text, OptSNBTToNBT)` |
| 更换 NBT 二进制编码 | `ConvertNBT(data, from, to)` |

NBT 二进制编码必须显式指定，零值会返回错误：

- `EncodingLittleEndian`：定长整数使用小端序。
- `EncodingBigEndian`：定长整数使用大端序。
- `EncodingNetworkLittleEndian`：Int、Long 与容器长度使用 ZigZag 变长整数，字符串长度使用无符号变长整数，Short 与浮点数使用小端序。

`DecodeFromSNBT` 要求输入恰好包含一个值（允许前后空白）。若只需解析一段文本的前缀并保留剩余内容，可直接调用 `decoder-snbt.DecodeSnbtTo`。

## 类型映射与文档编辑

### Go 标量与序列规则

NBT 整数位宽固定，建议业务结构体优先使用 `int8`、`int16`、`int32`、`int64`。`int` 与 `uint` 默认写为 Int；设置源端 `IntAsInt64` 后写为 Long。无符号整数保留同位宽二进制位模式，`bool` 映射为 Byte 的 `0`/`1`。

没有预定义结构体、读入 `any` 时，可通过转换选项的 `Sequences` 字段选择 `go-seq-trans` 中的映射规则：

| translator | NBT 到 Go 的动态表示 | Go 到 NBT 的默认规则 |
|---|---|---|
| `GopherTunnel`（默认） | 按声明保留具体元素类型（如 `[]string`）；数值数组读为定长数组 | slice 写为 List，支持的定长数值数组写为对应 Array |
| `GoMC` | List 读为 `[]any`，数值数组读为数值 slice | 优先将 Byte/Int/Long 序列写为数值数组 |
| `Explicit` | 动态序列读为 `seqtrans.Sequence` 节点 | 严格按节点的 `Tag` 与 `DeclaredElement` 写回 |

`GopherTunnel` 支持通过字段 `NumericSlicesAsArrays`、`ArraysAsSlices`、`SignedBytes` 细调行为。空列表在默认规则下通过切片的静态元素类型保存声明（例如 `[][]any{}`、`[][0]int32{}`）。

### 带根名称的文档

`presets/v1.Document` 同时保存根名称 `Name` 与 Compound 映射 `Value`：

- `DecodeDocument(data, encoding)`：要求字节切片恰好包含一个 Compound 根，拒绝尾随字节。
- `ReadDocument(reader, encoding)`：只消费一个 Compound 根，适合连续记录流。
- `EncodeDocument(doc, encoding)`：保留根名称并编码为指定二进制格式。
- `DecodeDocuments` / `EncodeDocuments`：批量读写连续的多个 Compound 根记录。
- `Array` / `ArrayValues` / `Compounds`：辅助在 `Compound` 中构造或读取数值数组与 Compound 列表。

`ConvertNBT` 直接在 `decoder-nbt` 与 `encoder-nbt` 之间转发低层事件，不经过 Go map 或 SNBT，因此可完整保留根名称、标签类型和 Compound 字段顺序。

## 自定义类型与流式大数组

- 写出扩展：业务类型实现 `decoder-go-object.DecoderOverride`，控制如何发出高层事件。
- 读入扩展：目标指针实现 `encoder-go-object.EncoderOverride`，通过 `ValueReceiver` 提供 `CompoundConstructor`、`ListConstructor` 或 `ArrayConstructor`。
- 跳过未知字段：结构体解码时直接消费并跳过未知字段；自定义 `CompoundConstructor.GetTagPointer` 返回 `(nil, nil)` 时同样会安全跳过该字段。
- 大型 `ByteArray` 零切片消费：接收器可额外实现根包的 `ByteArrayConsumer`（`ConsumeByteArray(length, read) (handled, err)`）。返回 `handled=true` 时必须恰好消费 `length` 字节；返回 `false` 时不得读取数据或修改状态。

可运行的自定义类型示例见 [`presets/v1/example_test.go`](presets/v1/example_test.go)：

```sh
GOWORK=off go test ./presets/v1 -run Example_customValue -v
```

## 测试与校验命令

在本模块目录下运行：

```sh
GOWORK=off go test -count=1 -race ./...
GOWORK=off go vet ./...
```

更多架构约定、依赖方向不变量与维护规范见 [AGENTS.md](AGENTS.md)。
