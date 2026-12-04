package checkout

// Refusal is a checkout error that lets a batch proceed to its next operand.
// Archive corruption and failed updates are outside this category.
type Refusal struct {
	Err error
}

func (e *Refusal) Error() string { return e.Err.Error() }

func (e *Refusal) Unwrap() error { return e.Err }
