package processor

// FileFormat 文件格式枚举。
type FileFormat int

const (
	FormatUnknown  FileFormat = iota // 0 - 未知/未指定，视为纯文本
	FormatPlain                      // 1 - 纯文本
	FormatSSL                        // 2 - SSL 对称加密
	FormatTarGz                      // 3 - tar.gz 压缩
	FormatSSL_TarGz                  // 4 - SSL 加密 → tar.gz 压缩
	FormatTarGz_SSL                  // 5 - tar.gz 压缩 → SSL 加密
)

// CustomFormatStart 自定义格式起始枚举值。
const CustomFormatStart FileFormat = 100

// LineCallback 行回调函数。
type LineCallback func(lines []string) error

// DecryptFunc 对称解密函数。
type DecryptFunc func(encrypted []byte) ([]byte, error)
