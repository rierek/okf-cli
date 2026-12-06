package glossarycmd

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/glossary"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

func impactVerb() cli.Verb {
	return cli.Verb{
		Name: "impact", Help: "list who uses a term or collection on this host",
		Description: "list every use of the entry that TARGET names, in all registers available on the host: " +
			"parents, collection members, term and collection references, extension fields that hold it " +
			"(pointer fields, enumeration values, the origin of an enumeration field), the collections that " +
			"show a term without holding it (inherited membership, with its route: a member of the origin " +
			"collection, or an own child of a term it reaches) and the document blocks of this root that show " +
			"it. A register that only reaches a term through a subtree reference is no use. The last line " +
			"names what was not checked: registers the host does not give, unreadable or faulty extensions, and the documents of other roots. " +
			"At a KC root every published register is covered. TARGET is a handle, `handle#id`, name or ID of a term, collection or reference (the uses of a term reference are those that run through it); " +
			"an ID or name that several entries hold exits 2 and lists every hit; no hit exits 3. --json " +
			"prints the target, the uses and the not-checked list. Nothing is written.",
		Args: []cli.Arg{
			{Dest: "target", Metavar: []string{"TARGET"}, Help: "handle, `handle#id`, name or ID of the term or collection"},
			cli.JSON(),
		},
	}
}

// runImpact is `glossary impact`: the core finds the uses, this prints them. The not-checked list is
// part of the answer, so only the notes of the core go out as notes.
func runImpact(root string, a *cli.Args) (any, error) {
	rep, err := glossary.Impact(root, a.String("target"))
	if err != nil {
		return nil, err
	}
	for _, note := range rep.Notes {
		envelope.Note(note)
	}
	if a.JSON {
		return rep.Obj(), nil
	}
	rows := make([][]string, len(rep.Uses))
	for i, u := range rep.Uses {
		rows[i] = []string{string(u.Kind), u.Register, u.Entry, u.Field, u.Route}
	}
	var text strings.Builder
	text.WriteString(textout.Table([]string{"Kind", "Register", "Entry", "Field", "Route"}, rows))
	text.WriteString("not checked: " + strings.Join(rep.NotChecked, "; ") + "\n")
	fmt.Fprintf(&text, "impact: %s of %s#%s\n", textout.Plural(len(rep.Uses), "use", "uses"), cmp.Or(rep.Target.Handle, rep.Target.Scope), rep.Target.Record.ID)
	stdio.Print(text.String())
	return nil, nil
}
