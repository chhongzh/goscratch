package runtime

func (thread *Thread) NumericBatch(remaining float64) int {
	if thread.warpDepth == 0 {
		return 1
	}
	limit := warpCheckInterval - thread.warpChecks%warpCheckInterval
	return int(min(remaining, float64(limit)))
}

func (thread *Thread) EndBatch(count int) {
	thread.warpChecks += count - 1
	thread.Loop()
}
