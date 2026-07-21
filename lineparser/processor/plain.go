package processor

// PlainProcessor 纯文本处理器，空操作。
type PlainProcessor struct{}

func (p *PlainProcessor) FormatFlag() FileFormat { return FormatPlain }
func (p *PlainProcessor) InitState(cfg interface{}) interface{} { return nil }
func (p *PlainProcessor) Process(data []byte, state interface{}) ([]byte, interface{}, error) {
	return data, nil, nil
}
func (p *PlainProcessor) Finish(data []byte, state interface{}) ([]byte, error) {
	return data, nil
}
