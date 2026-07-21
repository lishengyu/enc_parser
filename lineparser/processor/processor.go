package processor

// ProcessorChain 处理器链，按顺序执行。
type ProcessorChain []Processor

// InitConfig 是引擎传递给处理器 InitState 的配置。
// 各处理器可根据需要从中提取所需字段。
type InitConfig struct {
	DecryptFn     DecryptFunc
	LineCallback  LineCallback
	LineBatchSize int
}

// Processor 处理器接口。
// 实现必须是流式安全的：Process 可能被多次调用，每次处理一块数据。
type Processor interface {
	// FormatFlag 返回此处理器对应的 FileFormat 枚举值。
	FormatFlag() FileFormat

	// InitState 初始化处理器状态。
	// 首次调用 Process 前由引擎调用，cfg 为 *InitConfig。
	// 返回的 state 将作为 Process 和 Finish 的 state 参数传入。
	InitState(cfg interface{}) interface{}

	// Process 对输入数据块执行一次预处理。
	// data:  输入数据块
	// state: 跨块上下文状态，首次调用为 InitState 的返回值
	// 返回:
	//   out:      处理后的数据
	//   newState: 更新后的状态，传给下一次调用
	//   err:      处理错误
	Process(data []byte, state interface{}) (out []byte, newState interface{}, err error)

	// Finish 在整个输入流结束后调用一次，用于输出累积结果（如 tar.gz 解压）。
	// data: 上游处理器 Finish 的输出（链首为 nil），用于需要级联处理的复合格式。
	// state: 最后一次 Process 返回的 newState。
	// 返回:
	//   out: 最终输出字节
	//   err: 处理错误
	Finish(data []byte, state interface{}) (out []byte, err error)
}
