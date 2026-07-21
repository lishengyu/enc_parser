package api

import (
	"bufio"
	"fmt"
	"io"
	"os"

	"github.com/lishengyu/enc_parser/lineparser/processor"
)

// ParseFile 解析文件，根据指定的 format 执行预处理链后按行回调。
func ParseFile(filePath string, callback processor.LineCallback, opts ...Option) error {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}

	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	reader := bufio.NewReaderSize(f, cfg.ChunkSize)
	return ParseStream(reader, callback, cfg)
}

// ParseReader 从 io.Reader 中读取数据并解析。
// format 为位置参数，优先级高于 WithFormat 选项。
func ParseReader(reader io.Reader, callback processor.LineCallback, format processor.FileFormat, opts ...Option) error {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}
	cfg.Format = format
	return ParseStream(reader, callback, cfg)
}
