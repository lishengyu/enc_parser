package api

import "github.com/lishengyu/enc_parser/lineparser/processor"

// config 内部配置
type config struct {
	ChunkSize     int
	LineBatchSize int
	Format        processor.FileFormat
	DecryptFn     processor.DecryptFunc
	StripCR       bool // 是否剥离行尾 '\r'（CRLF 兼容），默认 true
}

func defaultConfig() *config {
	return &config{
		ChunkSize:     8 * 1024 * 1024, // 8MB
		LineBatchSize: 4096,
		Format:        processor.FormatPlain,
		StripCR:       true,
	}
}

// Option 配置选项函数
type Option func(*config)

func WithChunkSize(size int) Option {
	return func(c *config) {
		if size > 0 {
			c.ChunkSize = size
		}
	}
}

func WithLineBatchSize(size int) Option {
	return func(c *config) {
		if size > 0 {
			c.LineBatchSize = size
		}
	}
}

func WithFormat(format processor.FileFormat) Option {
	return func(c *config) {
		c.Format = format
	}
}

func WithDecryptFunc(fn processor.DecryptFunc) Option {
	return func(c *config) {
		c.DecryptFn = fn
	}
}

// WithStripCR 设置是否剥离行尾 '\r'（CRLF 兼容），默认 true。
func WithStripCR(strip bool) Option {
	return func(c *config) {
		c.StripCR = strip
	}
}
