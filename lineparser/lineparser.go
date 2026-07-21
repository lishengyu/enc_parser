package lineparser

import (
	"github.com/lishengyu/enc_parser/lineparser/api"
	"github.com/lishengyu/enc_parser/lineparser/processor"
)

// --- 类型重导出 ---
type (
	FileFormat   = processor.FileFormat
	LineCallback = processor.LineCallback
	DecryptFunc  = processor.DecryptFunc
)

// --- 枚举常量重导出 ---
const (
	FormatUnknown   = processor.FormatUnknown
	FormatPlain     = processor.FormatPlain
	FormatSSL       = processor.FormatSSL
	FormatTarGz     = processor.FormatTarGz
	FormatSSL_TarGz = processor.FormatSSL_TarGz
	FormatTarGz_SSL = processor.FormatTarGz_SSL
)

const CustomFormatStart = processor.CustomFormatStart

// --- 函数重导出 ---
var (
	ParseFile   = api.ParseFile
	ParseReader = api.ParseReader
)

// --- 处理器注册重导出 ---
var (
	RegisterProcessorChain = processor.RegisterProcessorChain
	RegisteredFormats      = processor.RegisteredFormats
)

// --- Option 重导出 ---
type Option = api.Option

var (
	WithChunkSize     = api.WithChunkSize
	WithLineBatchSize = api.WithLineBatchSize
	WithFormat        = api.WithFormat
	WithDecryptFunc   = api.WithDecryptFunc
	WithStripCR       = api.WithStripCR
)

// --- Processor 相关重导出 ---
type (
	Processor      = processor.Processor
	ProcessorChain = processor.ProcessorChain
)

// GetSSLProcessor 创建一个 SSL 处理器（供自定义复合格式使用）。
func GetSSLProcessor() Processor {
	return &processor.SSLDecryptProcessor{}
}

// 错误重导出
var (
	ErrFormatNotRegistered = api.ErrFormatNotRegistered
	ErrDecryptFuncRequired = api.ErrDecryptFuncRequired
)
