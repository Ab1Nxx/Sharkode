package peer

// AndroidInput preserves the ordered receipt window on the caller's single input worker.
type AndroidInput struct{ lane inputLane }

func (p *Link) AndroidInput() *AndroidInput {
	return &AndroidInput{lane: inputLane{link: p}}
}

// Empty means accepted. Only an unsent gesture may fall back to signalling.
func (a *AndroidInput) Submit(b []byte) (string, error) {
	result, err := a.lane.send(b)
	if err != nil {
		return "", err
	}
	if result == false {
		return "unsent", nil
	}
	if rejection, ok := result.(map[string]string); ok {
		return "rejected:" + rejection["reason"], nil
	}
	return "", nil
}
