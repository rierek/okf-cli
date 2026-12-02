package glossary

func init() { RegisterCheck("docs", checkDocs) }

// checkDocs is `validate docs`: the frame entry only; the block checks come with OKFT-5tc2.
func checkDocs(e *Env) ([]Finding, error) { return nil, nil }
