package api

import "bytes"

// splitLines 按 sep 切分 data，返回完整行列表和尾部残片。
func splitLines(data, sep []byte) (lines []string, lastTail []byte) {
	if len(data) == 0 {
		return nil, nil
	}
	lastIdx := bytes.LastIndex(data, sep)
	if lastIdx < 0 {
		return nil, data
	}
	rawLines := bytes.Split(data[:lastIdx], sep)
	lines = make([]string, len(rawLines))
	for i, bl := range rawLines {
		lines[i] = string(bl)
	}
	lastTail = data[lastIdx+len(sep):]
	return lines, lastTail
}
