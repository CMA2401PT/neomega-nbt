# 维护 neomega-nbt

本文件面向维护者与协作代理，说明 `neomega-nbt` 的包职责、依赖边界、公共接口约定与验证命令。面向使用者的入门说明与示例见 [README.md](README.md)。

## 包职责与分层

| 包或文件 | 职责 |
|---|---|
| `nbt.go`、`consts.go` | 定义公共协议接口（`Encoder`、`EncoderHighLevel`、`WriteTrivial`、`WriteTrivialWithPos`、`ByteArrayConsumer`）、标签类型（`TagType`、`HighLevelValueType`）、值位置（`ValuePos`）与能力标志（`Flag`）。 |
| `seq-io` | 提供底层完整读写接口（`Reader`、`Writer`）、`io.Reader`/`io.Writer` 适配器、字节切片读写器以及定长数值缓冲工具（`ReadFixed`、`WriteFixed`）。 |
| `decoder-nbt`、`encoder-nbt` | 二进制 NBT 的编解码与三种编码实现（`LittleEndian`、`BigEndian`、`NetworkLittleEndian`）。只操作低层 `nbt.Encoder` 协议与 `seq-io` 原语。 |
| `decoder-snbt`、`encoder-snbt` | 文本 SNBT 的解析与生成，直接面向高层 `nbt.EncoderHighLevel` 协议。`decoder-snbt/tokens` 及其子包只负责词法匹配原语。 |
| `decoder-go-object`、`encoder-go-object` | Go 对象与高层 `nbt.EncoderHighLevel` 协议之间的双向映射、结构体标签（默认 `nbt`）解析以及自定义 override 钩子。 |
| `decoder-shim` | 语义下降适配器：将 `nbt.EncoderHighLevel` 高层容器事件展开为 `nbt.Encoder` 低层顺序操作。 |
| `encoder-shim` | 语义提升适配器：用状态机与栈将 `nbt.Encoder` 低层顺序操作转换为 `nbt.EncoderHighLevel` 高层容器事件；内置 `VoidEncoderHighLevel` 用于仅校验操作序列。 |
| `go-seq-trans` | 实现 Go 序列与 NBT List/数值数组的双向策略（`GopherTunnel`、`GoMC`、`Explicit`）及显式节点 `Sequence`。 |
| `presets/v1` | 对外推荐的高层门面，组合读取端、必要的 shim 适配器和生成端，提供端到端转换与 `Document` 编辑能力。 |
| `examples` | 可直接运行的使用示例，输出须与 `README.md` 保持一致。 |

## 依赖方向与边界不变量

维护时必须严守以下单向依赖原则，禁止职责倒置：

- 根包 `neomega-nbt` 与底层原语包 `seq-io`、`decoder-snbt/tokens` 只能依赖标准库，不得反向依赖任何编解码器、`go-seq-trans`、`shim` 或 `presets/v1`。
- `decoder-nbt` 与 `encoder-nbt` 只依赖根包与 `seq-io`，不得依赖高层 SNBT、Go 对象映射或 `presets/v1`。
- `decoder-shim` 与 `encoder-shim` 只依赖根包，不绑定任何具体格式实现。
- `decoder-go-object` 与 `encoder-go-object` 通过自身定义的 `SequenceTranslator` 接口消费序列策略，不反向导入 `go-seq-trans`。
- `go-seq-trans` 依赖根包以及两个 Go 对象包，实现它们所需的 `SequenceTranslator` 接口。
- 只有 `presets/v1` 负责把所有层组装为端到端入口；不要在低层包里塞入高层便利包装。
- 本模块是基础数据库，不得依赖方块、世界转换、渲染或业务逻辑仓库。

## 核心数据流路径

所有转换均共享低层或高层操作流，不在中间构造完整对象树：

- Go 对象转 SNBT：`decoder-go-object` 直接写入 `encoder-snbt`（全程高层事件）。
- NBT 转 Go 对象或 SNBT：`decoder-nbt` 经 `encoder-shim` 写入 `encoder-go-object` 或 `encoder-snbt`。
- Go 对象或 SNBT 转 NBT：`decoder-go-object` 或 `decoder-snbt` 经 `decoder-shim` 写入 `encoder-nbt`。
- NBT 编码互转：`decoder-nbt` 直接写入 `encoder-nbt`（全程低层操作，保留根名、标签类型与 Compound 字段顺序）。

## 公共协议与空容器约定

### 命名方向

代码中的 `decoder-*` 始终是读取端（源端），`encoder-*` 始终是生成端（目标端）。因此“把 NBT 读入 Go 对象”会经过 `encoder-go-object`；新增格式时应延续这一命名方向。

### 两套操作接口与能力标志

- `Encoder` 贴近二进制布局，按顺序调用 `WriteType`、`WriteTag`、`WriteLen`、值写入和 `WriteEnd`。
- `EncoderHighLevel` 面向容器与节点，按 `Begin`、`Next`、`End` 组织，`ValuePos` 标记当前值位于根/Compound、List 还是数值数组。
- 接收端通过 `HasFlag` 声明能力：`FLAG_OMIT_LIST_LEN` 与 `FLAG_OMIT_ARRAY_LEN` 表示允许长度占位值，`FLAG_SUPPORT_TYPE_ERASE` 表示允许同一 List 中元素类型变化。
- 当接收端不支持省略长度时，`decoder-snbt` 会先做一遍计数扫描记录各层非空列表长度，再正式发射元素事件。

### 空容器专用算子

`BeginNonEmptyList` 与 `BeginComplexArray` 只用于非空容器；已知为空时必须调用专用算子并立即完成容器，不再追加 Begin/Next/End：

| 高层算子 | 语义 | Go 容器构造器回调 |
|---|---|---|
| `BeginAndEndComplexEmptyList()` | 元素类型未知的空 List | `NonTypedEmptyList()` |
| `BeginAndEndComplexEmptyTypedList(type)` | 元素类型已知的空 List | `TypedEmptyList(type)` |
| `BeginAndEndComplexEmptyArray(type)` | 空数值数组（Byte/Int/Long） | `EmptyArray(type)` |

### 可选流式大数组

`ByteArrayConsumer` 是可选接口，不扩大 `Encoder` 或 `EncoderHighLevel` 的必实现方法集合。`decoder-nbt` 在写入长度前探测接收端是否实现该接口；`encoder-shim` 与 `encoder-go-object` 将请求转发给当前目标。

- 返回 `handled=true` 时，接收端必须恰好消费 `length` 字节并自行完成该数组，`encoder-shim` 负责恢复父容器状态。
- 返回 `handled=false` 时，接收端不得读取数据或改变内部状态，随后自动回退到普通逐字节事件路径。

### 公共 API 与兼容性

- 导出面应保持窄小：状态机内部辅助函数、仅包内使用的校验或格式化函数一律保持未导出。
- 所有导出编码常量、选项与接收器接口均使用标准拼写（`EncodingLittleEndian`、`EncodingBigEndian`、`EncodingNetworkLittleEndian`、`OptEncodeToNBT`、`NetworkLittleEndian`、`GetReceiver`、`ValueReceiver`、`TrivialValReceiver`），不再保留历史拼写别名。
- `DecodeDocument` 必须拒绝尾随字节，流式 `ReadDocument` 只消费单个根记录；修改时不要混淆两者边界。

## 变更验证与验收

每次修改后，在本模块目录执行：

```sh
GOWORK=off go test -count=1 -race ./...
GOWORK=off go vet ./...
```

同时验证两个示例可正常编译运行：

```sh
GOWORK=off go run ./examples/roundtrip
GOWORK=off go run ./examples/document
```

涉及二进制编码、空容器事件、序列规则或 `ByteArrayConsumer` 转发逻辑时，必须同时覆盖三种二进制编码与固定字节样例，不能仅依赖往返测试。
