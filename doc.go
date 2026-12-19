// Package neomega_nbt 定义 Minecraft NBT、SNBT 与 Go 对象转换共享的底层协议与类型。
//
// 本包处于依赖最底层，不包含任何格式实现，仅提供：
//   - 低层顺序操作接口 Encoder 与高层容器事件接口 EncoderHighLevel（见 nbt.go）；
//   - 可选的流式 ByteArray 接收接口 ByteArrayConsumer（见 nbt.go）；
//   - 标签类型 TagType、HighLevelValueType、值位置 ValuePos 与能力标志 Flag（见 consts.go）。
//
// 面向业务的开箱即用转换入口位于子包 presets/v1。
package neomega_nbt
