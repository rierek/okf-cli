package glossary

func init() { RegisterCheck("data", checkData) }

// checkData is `validate data`: the frame entry only; the field, identity, pointer, word and
// reference checks come with OKFT-3n7b.
func checkData(e *Env) ([]Finding, error) { return nil, nil }
