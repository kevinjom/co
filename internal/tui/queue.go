package tui

// steerQueue is one session's unsent lines, oldest first.
// Dequeue returns the next line. Each line is its own turn.
type steerQueue []string

func (q *steerQueue) Enqueue(line string) {
	*q = append(*q, line)
}

func (q *steerQueue) Dequeue() (string, bool) {
	if len(*q) == 0 {
		return "", false
	}
	line := (*q)[0]
	*q = append(steerQueue{}, (*q)[1:]...)
	return line, true
}

func (q steerQueue) Front() (string, bool) {
	if len(q) == 0 {
		return "", false
	}
	return q[0], true
}

func (q *steerQueue) Recall() (string, bool) {
	if len(*q) == 0 {
		return "", false
	}
	last := len(*q) - 1
	line := (*q)[last]
	*q = (*q)[:last]
	return line, true
}

func (q *steerQueue) Clear() {
	*q = steerQueue{}
}
