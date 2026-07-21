package processor

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
)

// TarGzProcessor tar.gz 解压处理器。
// 使用 io.Pipe 流式解压，解压过程中直接按行回调，不累积整个解压内容。
// 对于超大单文件场景，内存占用仅为 pipe 缓冲区大小（~64KB），不随文件大小增长。
type TarGzProcessor struct{}

func (p *TarGzProcessor) FormatFlag() FileFormat { return FormatTarGz }
func (p *TarGzProcessor) InitState(cfg interface{}) interface{} {
	icfg, _ := cfg.(*InitConfig)
	return newTarGzState(icfg)
}

// TarGzState tar.gz 处理器的流式状态。
type TarGzState struct {
	pr          *io.PipeReader
	pw          *io.PipeWriter
	callback    LineCallback
	batchSize   int
	lineBuffer  []string
	errCh       chan error
	done        bool
}

func newTarGzState(icfg *InitConfig) *TarGzState {
	pr, pw := io.Pipe()
	s := &TarGzState{
		pr:        pr,
		pw:        pw,
		errCh:     make(chan error, 1),
	}
	if icfg != nil {
		s.callback = icfg.LineCallback
		s.batchSize = icfg.LineBatchSize
		if s.batchSize <= 0 {
			s.batchSize = 4096
		}
	}
	go s.decompressLoop()
	return s
}

// flushLines 将行缓冲中的内容回调输出。
func (s *TarGzState) flushLines() error {
	if len(s.lineBuffer) == 0 {
		return nil
	}
	if s.callback != nil {
		if err := s.callback(s.lineBuffer); err != nil {
			return err
		}
	}
	s.lineBuffer = s.lineBuffer[:0]
	return nil
}

// addLine 添加一行到缓冲，达到批大小时自动回调。
func (s *TarGzState) addLine(line string) error {
	s.lineBuffer = append(s.lineBuffer, line)
	if len(s.lineBuffer) >= s.batchSize {
		return s.flushLines()
	}
	return nil
}

// decompressLoop 后台协程：从 pipe 读取 gzip 数据，流式解压并提取 tar 内容。
// 解压出的文本按 \n 切分后通过 callback 输出，不累积。
func (s *TarGzState) decompressLoop() {
	gr, err := gzip.NewReader(s.pr)
	if err != nil {
		s.errCh <- fmt.Errorf("tar.gz: gzip: %w", err)
		return
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	tail := []byte{}

	// 处理单个 tar 文件中的文本行
	processTarContent := func(r io.Reader) error {
		buf := make([]byte, 32*1024) // 32KB 读取缓冲
		for {
			n, err := r.Read(buf)
			if n > 0 {
				data := buf[:n]
				if len(tail) > 0 {
					data = append(tail, data...)
					tail = tail[:0]
				}
				// 按 \n 切分
				lastIdx := bytes.LastIndex(data, []byte{'\n'})
				if lastIdx < 0 {
					tail = append(tail, data...)
				} else {
					rawLines := bytes.Split(data[:lastIdx], []byte{'\n'})
					for _, bl := range rawLines {
						if err := s.addLine(string(bl)); err != nil {
							return err
						}
					}
					tail = append(tail, data[lastIdx+1:]...)
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
		}
		return nil
	}

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			s.errCh <- fmt.Errorf("tar.gz: tar: %w", err)
			return
		}
		if hdr.Typeflag == tar.TypeReg || hdr.Typeflag == tar.TypeRegA {
			if err := processTarContent(tr); err != nil {
				s.errCh <- err
				return
			}
		}
	}

	// flush 尾部残片
	if len(tail) > 0 {
		if err := s.addLine(string(tail)); err != nil {
			s.errCh <- err
			return
		}
	}

	// flush 剩余行缓冲
	if len(s.lineBuffer) > 0 && s.callback != nil {
		if err := s.callback(s.lineBuffer); err != nil {
			s.errCh <- err
			return
		}
		s.lineBuffer = s.lineBuffer[:0]
	}

	close(s.errCh)
}

func (p *TarGzProcessor) Process(data []byte, state interface{}) ([]byte, interface{}, error) {
	s, ok := state.(*TarGzState)
	if !ok {
		return nil, state, fmt.Errorf("tar.gz: invalid state type")
	}
	if s.done {
		return nil, s, nil
	}
	if len(data) > 0 {
		if _, err := s.pw.Write(data); err != nil {
			s.done = true
			return nil, s, nil
		}
	}
	return nil, s, nil
}

func (p *TarGzProcessor) Finish(data []byte, state interface{}) ([]byte, error) {
	s, ok := state.(*TarGzState)
	if !ok {
		return nil, fmt.Errorf("tar.gz: invalid state type")
	}

	s.pw.Close()

	// 等待解压协程完成，检查错误
	if err := <-s.errCh; err != nil {
		return nil, err
	}

	// 所有行已通过回调输出，Finish 无需返回数据
	return nil, nil
}
