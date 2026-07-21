package api

import "io"

// readFull 填满 buf，返回实际读取字节数。
func readFull(r io.Reader, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
		// 防御：io.Reader 契约虽不鼓励，但 Read 可能返回 (0, nil)。
		// 若不处理会陷入死循环，这里跳出内层循环，交由调用方按 n==0 正常结束。
		if n == 0 {
			break
		}
	}
	return total, nil
}
