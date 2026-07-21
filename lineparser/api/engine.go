package api

import (
	"errors"
	"fmt"
	"io"

	"github.com/lishengyu/enc_parser/lineparser/processor"
)

// 错误定义
var (
	ErrFormatNotRegistered = fmt.Errorf("format not registered")
	ErrDecryptFuncRequired = fmt.Errorf("decrypt function required for SSL format")
)

// ParseStream 从 io.Reader 中读取数据并逐行解析。
func ParseStream(reader io.Reader, callback processor.LineCallback, cfg *config) error {
	// 1. 解析格式 -> 获取处理器链
	format := cfg.Format
	if format == processor.FormatUnknown {
		format = processor.FormatPlain
	}
	chain, ok := processor.GetProcessorChain(format)
	if !ok {
		return fmt.Errorf("format %d: %w", format, ErrFormatNotRegistered)
	}

	// 2. 校验 SSL 相关格式必须提供 decryptFn
	if needsDecrypt(format) && cfg.DecryptFn == nil {
		return ErrDecryptFuncRequired
	}

	// 3. 通过 InitState 初始化各处理器的 state
	icfg := &processor.InitConfig{
		DecryptFn:     cfg.DecryptFn,
		LineCallback:  callback,
		LineBatchSize: cfg.LineBatchSize,
	}
	chainStates := make([]interface{}, len(chain))
	for i, p := range chain {
		chainStates[i] = p.InitState(icfg)
	}

	// 4. 初始化解析上下文
	var (
		tail    []byte
		buffer  []string
		newline = []byte{'\n'}
	)

	processChunk := func(data []byte) error {
		if len(tail) > 0 {
			data = append(tail, data...)
			tail = tail[:0]
		}
		lines, lastTail := splitLines(data, newline)
		for _, line := range lines {
			if cfg.StripCR && len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			buffer = append(buffer, line)
			if len(buffer) >= cfg.LineBatchSize {
				if err := callback(buffer); err != nil {
					return fmt.Errorf("line callback: %w", err)
				}
				buffer = buffer[:0]
			}
		}
		tail = append([]byte(nil), lastTail...)
		return nil
	}

	buf := make([]byte, cfg.ChunkSize)

	for {
		n, err := readFull(reader, buf)
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("read chunk: %w", err)
		}
		if n == 0 {
			break
		}

		data := buf[:n]
		for i, proc := range chain {
			data, chainStates[i], err = proc.Process(data, chainStates[i])
			if err != nil {
				return fmt.Errorf("processor %T: %w", proc, err)
			}
			if len(data) == 0 {
				break
			}
		}
		if len(data) == 0 {
			continue
		}

		if err := processChunk(data); err != nil {
			return err
		}

		if errors.Is(err, io.EOF) {
			break
		}
	}

	if len(chain) > 0 {
		finalData, ferr := runFinish(chain, chainStates)
		if ferr != nil {
			return fmt.Errorf("processor finish: %w", ferr)
		}
		if len(finalData) > 0 {
			if err := processChunk(finalData); err != nil {
				return err
			}
		}
	}

	if len(buffer) > 0 {
		if err := callback(buffer); err != nil {
			return fmt.Errorf("line callback (final): %w", err)
		}
	}
	if len(tail) > 0 {
		if err := callback([]string{string(tail)}); err != nil {
			return fmt.Errorf("line callback (tail): %w", err)
		}
	}

	return nil
}

func runFinish(chain processor.ProcessorChain, states []interface{}) ([]byte, error) {
	var data []byte
	for i, proc := range chain {
		out, err := proc.Finish(data, states[i])
		if err != nil {
			return nil, fmt.Errorf("processor %T: %w", proc, err)
		}
		data = out
	}
	return data, nil
}

func needsDecrypt(format processor.FileFormat) bool {
	return format == processor.FormatSSL ||
		format == processor.FormatSSL_TarGz ||
		format == processor.FormatTarGz_SSL
}
