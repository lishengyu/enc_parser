package processor

import (
	"sync"
)

// 全局注册表
var (
	registryMu sync.RWMutex
	registry   = map[FileFormat]ProcessorChain{}
)

// RegisterProcessorChain 注册一个自定义文件格式的完整处理器链。
// format 必须 >= CustomFormatStart。
func RegisterProcessorChain(format FileFormat, chain ProcessorChain) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[format] = chain
}

// RegisteredFormats 返回所有已注册的格式枚举值列表。
func RegisteredFormats() []FileFormat {
	registryMu.RLock()
	defer registryMu.RUnlock()
	formats := make([]FileFormat, 0, len(registry))
	for f := range registry {
		formats = append(formats, f)
	}
	return formats
}

// GetProcessorChain 根据格式枚举值查找处理器链。
func GetProcessorChain(format FileFormat) (ProcessorChain, bool) {
	// 内置格式
	switch format {
	case FormatPlain:
		return ProcessorChain{}, true
	case FormatSSL:
		return ProcessorChain{&SSLDecryptProcessor{}}, true
	case FormatTarGz:
		return ProcessorChain{&TarGzProcessor{}}, true
	case FormatSSL_TarGz:
		return ProcessorChain{&SSLDecryptProcessor{}, &TarGzProcessor{}}, true
	case FormatTarGz_SSL:
		return ProcessorChain{&TarGzProcessor{}, &SSLDecryptProcessor{}}, true
	}

	// 自定义格式
	registryMu.RLock()
	defer registryMu.RUnlock()
	chain, ok := registry[format]
	return chain, ok
}
